// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
)

var errCurrentSourceNoPixels = errors.New("CURRENT source image reader returns no pixels")

type currentSourceTGA struct {
	mapped, palettized, packed, topDown bool
	first, entries, width, height       int
	entryBits, bits                     byte
}

func parseCurrentSourceTGA(h [18]byte) (t currentSourceTGA, ok bool) {
	word := func(at int) int { return int(binary.LittleEndian.Uint16(h[at:])) }
	t = currentSourceTGA{mapped: h[1] != 0, first: word(3), entries: word(5), entryBits: h[7],
		width: word(12), height: word(14), bits: h[16], topDown: h[17]&0x20 != 0}
	switch h[2] {
	case 1, 9:
		t.palettized = true
	case 2, 3, 10, 11:
	default:
		return t, false
	}
	t.packed = h[2] >= 9
	return t, true
}

func bgr555(p []byte) [4]byte {
	return [4]byte{(p[1] & 0xfc) << 1, (p[0]>>2)&0x38 | p[1]<<6, p[0] << 3, 255}
}

func (t *currentSourceTGA) readPalette(r io.Reader) ([][4]byte, error) {
	size := 0
	switch t.entryBits {
	case 8:
		size = 1
	case 15, 16:
		size = 2
	case 24:
		size = 3
	case 32:
		size = 4
	}
	if size == 0 && t.palettized {
		return nil, unsupportedCurrent("CURRENT TGA palette has entries of %d bits", t.entryBits)
	}
	wire := make([]byte, t.entries*size)
	if _, err := io.ReadFull(r, wire); err != nil {
		return nil, err
	}
	palette := make([][4]byte, t.entries)
	for i := range palette {
		switch p := wire[i*size:]; size {
		case 1:
			palette[i] = [4]byte{p[0], p[0], p[0], 255}
		case 2:
			palette[i] = bgr555(p)
		case 3:
			palette[i] = [4]byte{p[2], p[1], p[0], 255}
		case 4:
			palette[i] = [4]byte{p[2], p[1], p[0], p[3]}
		}
	}
	return palette, nil
}

func readCurrentSourceTGA(r io.Reader, size int64) (NIFPixelData, [][4]byte, error) {
	fail := func(err error) (NIFPixelData, [][4]byte, error) { return NIFPixelData{}, nil, err }
	var header [18]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return fail(err)
	}
	t, ok := parseCurrentSourceTGA(header)
	if !ok {
		return fail(errCurrentSourceNoPixels)
	}
	stored := 0
	switch t.bits {
	case 8:
		stored = 1
	case 15, 16:
		stored = 2
	case 24:
		stored = 3
	case 32:
		stored = 4
	}
	switch {
	case stored == 0 && (t.bits != 4 || !t.palettized),
		t.mapped && t.first+t.entries+1 >= 0x4000,
		t.palettized && !t.mapped:
		return fail(errCurrentSourceNoPixels)
	case t.palettized && (stored != 1 || t.entries == 16):

		return fail(unsupportedCurrent("CURRENT TGA palette with %d entries and %d-bit indices", t.entries, t.bits))
	}
	if t.width == 0 || t.height == 0 {
		return fail(fmt.Errorf("CURRENT TGA has zero pixel dimensions"))
	}
	value := NIFPixelData{
		Format: 0, Flags: 1, BitsPerPixel: 24, RendererHint: math.MaxUint32,
		Channels: [4]NIFPixelChannel{
			{Type: 0, Convention: 0, Bits: 8, Signed: true},
			{Type: 1, Convention: 0, Bits: 8, Signed: true},
			{Type: 2, Convention: 0, Bits: 8, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
		},
		Palette: -1, BytesPerPixel: 3, Faces: 1,
		MipMaps: []NIFMipMap{{Width: uint32(t.width), Height: uint32(t.height)}},
	}
	switch {
	case t.palettized:
		value.Format, value.BitsPerPixel, value.BytesPerPixel = 2, 8, 1
		if t.entryBits == 32 {
			value.Format = 3
		}
		value.Channels = [4]NIFPixelChannel{
			{Type: 16, Convention: 3, Bits: 8, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
		}
	case stored == 4:
		value.Format, value.BitsPerPixel, value.BytesPerPixel = 1, 32, 4
		value.Channels[3] = NIFPixelChannel{Type: 3, Convention: 0, Bits: 8, Signed: true}
	}
	stride := t.width * int(value.BytesPerPixel)
	decoded := uint64(stride) * uint64(t.height)
	if decoded > math.MaxUint32 {
		return fail(unsupportedCurrent("CURRENT TGA exceeds its physical DWORD pixel extent"))
	}
	begin := int64(len(header)) + int64(header[0])
	if t.mapped {
		begin += int64(t.entries) * int64((int(t.entryBits)+7)/8)
	}
	if size < begin || !t.packed && size-begin < int64(t.width)*int64(t.height)*int64(stored) {
		return fail(fmt.Errorf("CURRENT TGA pixel rows are truncated or its image ID exceeds the FILE extent"))
	}
	r = io.LimitReader(r, size-int64(len(header)))
	if _, err := io.CopyN(io.Discard, r, int64(header[0])); err != nil {
		return fail(err)
	}
	var palette [][4]byte
	if t.mapped {
		var err error
		if palette, err = t.readPalette(r); err != nil {
			return fail(err)
		}
	}

	rows := currentSourceTGARows{r: r, stored: stored, packed: t.packed}
	var pixels []byte
	row := make([]byte, t.width*stored)
	for y := range t.height {
		if err := rows.read(row); err != nil {
			return fail(err)
		}
		if pixels == nil {
			pixels = make([]byte, int(decoded))
		}
		if !t.topDown {
			y = t.height - 1 - y
		}
		t.convert(pixels[y*stride:(y+1)*stride], row, stored)
	}
	if !t.palettized {
		palette = nil
	}

	value.BytesPerFace, value.Pixels = uint32(decoded), pixels
	return value, palette, nil
}

func (t *currentSourceTGA) convert(out, row []byte, stored int) {
	for x := range t.width {
		p := row[x*stored:]
		switch {
		case t.palettized:
			out[x] = p[0] - byte(t.first)
		case stored == 1:
			out[x*3], out[x*3+1], out[x*3+2] = p[0], p[0], p[0]
		case stored == 2:
			rgb := bgr555(p)
			copy(out[x*3:], rgb[:3])
		case stored == 3:
			out[x*3], out[x*3+1], out[x*3+2] = p[2], p[1], p[0]
		default:
			out[x*4], out[x*4+1], out[x*4+2], out[x*4+3] = p[2], p[1], p[0], p[3]
		}
	}
}

type currentSourceTGARows struct {
	r              io.Reader
	stored, left   int
	packed, repeat bool
	pixel          [4]byte
}

func (s *currentSourceTGARows) read(row []byte) error {
	full := func(dst []byte) error {
		_, err := io.ReadFull(s.r, dst)
		if err == io.EOF {
			return io.ErrUnexpectedEOF
		}
		return err
	}
	if !s.packed {
		return full(row)
	}
	for len(row) != 0 {
		if s.left == 0 {
			var head [1]byte
			if err := full(head[:]); err != nil {
				return err
			}
			s.left, s.repeat = int(head[0]&127)+1, head[0]&128 != 0
			if s.repeat {
				if err := full(s.pixel[:s.stored]); err != nil {
					return err
				}
			}
		}
		n := min(s.left, len(row)/s.stored)
		if s.repeat {
			for i := range n {
				copy(row[i*s.stored:], s.pixel[:s.stored])
			}
		} else if err := full(row[:n*s.stored]); err != nil {
			return err
		}
		s.left -= n
		row = row[n*s.stored:]
	}
	return nil
}
