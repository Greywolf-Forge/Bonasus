// SPDX-License-Identifier: MIT
// Copyright (c) 2026 Bonasus contributors.
package nap

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
)

type CursorFrame struct {
	Pixels  *image.NRGBA
	Hotspot image.Point
}
type CursorStep struct {
	Frame   int
	Jiffies uint32
}
type CursorAnimation struct {
	Frames       []CursorFrame
	Steps        []CursorStep
	CycleJiffies uint64
}

func cursorFrame(raw []byte) (CursorFrame, error) {
	var out CursorFrame
	u16, u32 := binary.LittleEndian.Uint16, binary.LittleEndian.Uint32
	if len(raw) < 22 || u16(raw) != 0 || u16(raw[2:]) != 2 || u16(raw[4:]) != 1 {
		return out, errors.New("cursor requires a one-image Windows CUR directory")
	}
	w, h := int(raw[6]), int(raw[7])
	if w == 0 {
		w = 256
	}
	if h == 0 {
		h = 256
	}
	out.Hotspot = image.Pt(int(u16(raw[10:])), int(u16(raw[12:])))
	if !out.Hotspot.In(image.Rect(0, 0, w, h)) {
		return out, errors.New("cursor hotspot outside image")
	}
	offset, n := uint64(u32(raw[18:])), uint64(u32(raw[14:]))
	if offset < 22 || n < 40 || offset+n > uint64(len(raw)) {
		return out, errors.New("cursor image outside file")
	}
	b := raw[offset : offset+n]
	if u32(b) != 40 || int32(u32(b[4:])) != int32(w) || int32(u32(b[8:])) != int32(2*h) || u16(b[12:]) != 1 || u32(b[16:]) != 0 {
		return out, errors.New("unsupported cursor DIB geometry or compression")
	}
	depth := int(u16(b[14:]))
	palette := int(u32(b[32:]))
	switch depth {
	case 1, 4, 8:
		if palette == 0 {
			palette = 1 << depth
		}
		if palette > 1<<depth {
			return out, errors.New("cursor palette exceeds pixel depth")
		}
	case 24, 32:
		if palette != 0 {
			return out, errors.New("unexpected palette in true-color cursor")
		}
	default:
		return out, fmt.Errorf("unsupported cursor depth %d", depth)
	}
	pitch, maskPitch := ((w*depth+31)/32)*4, ((w+31)/32)*4
	start := 40 + palette*4
	mask := start + pitch*h
	if mask+maskPitch*h != len(b) {
		return out, errors.New("cursor XOR/AND planes do not match the declared extent")
	}
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	nativeAlpha := false
	if depth == 32 {
		for y := range h {
			row := b[start+y*pitch:]
			for x := range w {
				if row[4*x+3] != 0 {
					nativeAlpha = true
					break
				}
			}
			if nativeAlpha {
				break
			}
		}
	}
	for y := range h {
		row := b[start+(h-y-1)*pitch:]
		maskRow := b[mask+(h-y-1)*maskPitch:]
		for x := range w {
			p := img.Pix[img.PixOffset(x, y):][:4]
			p[3] = 255
			var src []byte
			switch depth {
			case 1, 4, 8:
				index := (int(row[x*depth/8]) >> (8 - depth - (x * depth % 8))) & ((1 << depth) - 1)
				if index >= palette {
					return out, errors.New("cursor index outside its palette")
				}
				src = b[40+4*index:]
			default:
				src = row[x*(depth/8):]
				if nativeAlpha {
					p[3] = src[3]
				}
			}
			p[0], p[1], p[2] = src[2], src[1], src[0]
			if maskRow[x/8]&(0x80>>uint(x%8)) != 0 {
				if nativeAlpha {
					if p[3] != 0 {
						return out, errors.New("cursor AND mask conflicts with alpha")
					}
				} else {
					if p[0]|p[1]|p[2] != 0 {
						return out, errors.New("cursor requires destination-dependent XOR")
					}
					p[3] = 0
				}
			}
		}
	}
	out.Pixels = img
	return out, nil
}

func riffChildren(raw []byte, visit func(string, []byte) error) error {
	for len(raw) > 0 {
		if len(raw) < 8 {
			return errors.New("truncated cursor RIFF chunk")
		}
		n := uint64(binary.LittleEndian.Uint32(raw[4:]))
		next := 8 + n + n%2
		if next > uint64(len(raw)) {
			return errors.New("cursor RIFF chunk extends beyond parent")
		}
		if e := visit(string(raw[:4]), raw[8:8+n]); e != nil {
			return e
		}
		raw = raw[next:]
	}
	return nil
}

func DecodeCursor(raw []byte) (*CursorAnimation, error) {
	if !bytes.HasPrefix(raw, []byte("RIFF")) {
		f, e := cursorFrame(raw)
		if e != nil {
			return nil, e
		}
		return &CursorAnimation{Frames: []CursorFrame{f}, Steps: []CursorStep{{0, 0}}}, nil
	}
	u32 := binary.LittleEndian.Uint32
	if len(raw) < 12 || string(raw[8:12]) != "ACON" {
		return nil, errors.New("missing ANI RIFF/ACON header")
	}
	extent := uint64(u32(raw[4:]))

	legacy := extent == uint64(len(raw))
	if !legacy && extent+8 != uint64(len(raw)) {
		return nil, errors.New("invalid ANI extent")
	}
	var h, rate, seq []byte
	var gotFrames bool
	a := new(CursorAnimation)
	e := riffChildren(raw[12:], func(kind string, b []byte) error {
		switch kind {
		case "anih":
			if h != nil || len(b) != 36 || u32(b) != 36 {
				return errors.New("invalid ANI header")
			}
			h = b
		case "rate", "seq ":
			dest := &rate
			if kind == "seq " {
				dest = &seq
			}
			if *dest != nil || len(b)%4 != 0 {
				return errors.New("duplicate or misaligned ANI step list")
			}
			*dest = b
		case "LIST":
			if len(b) < 4 {
				return errors.New("truncated ANI list type")
			}
			if string(b[:4]) != "fram" {
				return nil
			}
			if gotFrames {
				return errors.New("duplicate ANI frame list")
			}
			gotFrames = true
			return riffChildren(b[4:], func(k string, p []byte) error {
				if k != "icon" {
					return nil
				}
				f, e := cursorFrame(p)
				if e != nil {
					return e
				}
				a.Frames = append(a.Frames, f)
				return nil
			})
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	if h == nil || !gotFrames || len(a.Frames) == 0 || uint64(u32(h[4:])) != uint64(len(a.Frames)) {
		return nil, errors.New("ANI frame list differs from declaration")
	}
	flags, steps := u32(h[32:]), int(u32(h[8:]))
	if steps == 0 || (flags != 1 && flags != 3) || (seq != nil) != (flags&2 != 0) || (seq != nil && len(seq)/4 != steps) || (seq == nil && len(a.Frames) != steps) || (rate != nil && len(rate)/4 != steps) {
		return nil, errors.New("ANI steps or sequence disagree with header")
	}
	if legacy && (len(a.Frames) != 1 || steps != 1 || rate != nil || seq != nil) {
		return nil, errors.New("invalid legacy ANI layout")
	}
	for _, f := range a.Frames {
		sz := f.Pixels.Bounds().Size()
		if w := u32(h[12:]); w != 0 && uint64(w) != uint64(sz.X) {
			return nil, errors.New("ANI width differs from frame")
		}
		if y := u32(h[16:]); y != 0 && uint64(y) != uint64(sz.Y) {
			return nil, errors.New("ANI height differs from frame")
		}
	}
	for i := range steps {
		frame, j := i, u32(h[28:])
		if seq != nil {
			frame = int(u32(seq[4*i:]))
		}
		if rate != nil {
			j = u32(rate[4*i:])
		}
		if frame >= len(a.Frames) || j == 0 || math.MaxUint64-a.CycleJiffies < uint64(j) {
			return nil, errors.New("invalid ANI step index or duration")
		}
		a.Steps = append(a.Steps, CursorStep{frame, j})
		a.CycleJiffies += uint64(j)
	}
	return a, nil
}

type NativeCursorStep struct {
	Frame        int
	Milliseconds uint32
}

func (a *CursorAnimation) MillisecondSteps() []NativeCursorStep {
	repeats := 1
	if len(a.Steps) > 1 && a.CycleJiffies%3 != 0 {
		repeats = 3
	}
	var out []NativeCursorStep
	var carry uint64
	for range repeats {
		for _, s := range a.Steps {
			scaled := uint64(s.Jiffies)*50 + carry
			ms := scaled / 3
			carry = scaled % 3
			for ms > math.MaxUint32 {
				out = append(out, NativeCursorStep{s.Frame, math.MaxUint32})
				ms -= math.MaxUint32
			}
			out = append(out, NativeCursorStep{s.Frame, uint32(ms)})
		}
	}
	return out
}
