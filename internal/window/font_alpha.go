//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc/caption"
	"bonasusx5/internal/xmlhost"
	"bytes"
	"errors"
	"math"
	"runtime"
	"unsafe"
)

func (w *Window) bindDeviceFont(face *screenFont, data []byte, index int, metrics caption.FontMetrics, device caption.AlphaDevice) error {
	if !face.info.Face.Alpha || !device.Enabled {
		return nil
	}
	units := make(map[uint16]int32)
	bank, err := w.alphaFont(face.resource, data, index, face.info.Face.Size, metrics, device, face.synthesis, units)
	if err != nil {
		return err
	}
	if bank != nil {
		C.x5_font_drop(face.resource)
		face.resource = bank
		face.metricUnits = units
	}
	return nil
}

func (w *Window) alphaFont(base *C.x5_font, data []byte, index, px int, metrics caption.FontMetrics, device caption.AlphaDevice, synthetic fontSynthesis, units map[uint16]int32) (*C.x5_font, error) {
	charset := [...]xmlhost.CodePage{xmlhost.Windows1250, xmlhost.Windows1252}
	var orders [len(charset)][]rune
	codes := make([]C.uint32_t, 0)
	ids := make(map[rune]int)
	var encoded [256]byte
	for i := range encoded {
		encoded[i] = byte(i)
	}
	for i, cp := range charset {
		text, e := cp.Decode(encoded[:])
		if e != nil {
			return nil, e
		}
		orders[i] = []rune(text)
		for _, ch := range orders[i] {
			if _, ok := ids[ch]; !ok {
				ids[ch] = len(codes)
				codes = append(codes, C.uint32_t(ch))
			}
		}
	}
	var fail C.x5_win_error
	var rows *C.x5_outline_glyph
	var limit C.int
	flags := synthetic.flags()
	if device.Monochrome {
		flags |= C.X5_FONT_MONO
	}
	height := int(metrics.Height())
	batch := C.x5_font_outlines(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(data))), C.size_t(len(data)), C.int(index), C.int(px), C.int(height), C.int(metrics.Descent), flags, unsafe.SliceData(codes), C.size_t(len(codes)), &rows, &limit, &fail)
	if batch == nil {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	defer C.x5_outlines_drop(batch)
	if rows == nil {
		return nil, nil
	}
	native := unsafe.Slice(rows, len(codes))
	var candidates map[rune]caption.Mask
	var masks []caption.Mask
	for i, order := range orders {
		var outlines []caption.Outline
		for _, ch := range order[device.First : device.Last+1] {
			g := native[ids[ch]]
			outlines = append(outlines, caption.Outline{Code: ch, Mapped: g.mapped != 0, Left: int(g.left), Width: int(g.width), Advance: int(g.advance), GrayLeft: int(g.gray_left), GrayWidth: int(g.gray_width), Gray: unsafe.Slice((*byte)(unsafe.Pointer(g.gray)), height*int(g.gray_width))})
		}
		projected, e := caption.AlphaStrip(outlines, height)
		if e != nil {
			return nil, e
		}
		if i == 0 {
			candidates = make(map[rune]caption.Mask, len(projected))
			for _, g := range projected {
				candidates[g.Code] = g
			}
		} else {
			for _, g := range projected {
				if other, ok := candidates[g.Code]; ok && other.Left == g.Left && other.Width == g.Width && other.Advance == g.Advance && bytes.Equal(g.Alpha, other.Alpha) {
					masks = append(masks, g)
				}
			}
		}
	}
	if len(masks) == 0 {
		return nil, nil
	}
	pages, placements, e := caption.PackMasks(masks, height, int(limit))
	if e != nil {
		return nil, e
	}
	cells := make([]C.x5_font_cell, len(placements))
	for i, p := range placements {

		g := native[ids[p.Code]]
		if p.Code >= 0 && p.Code <= math.MaxUint16 && (p.Code < 0xD800 || p.Code > 0xDFFF) && g.advance_integer != 0 && p.Advance >= math.MinInt16 && p.Advance <= math.MaxInt16 {
			units[uint16(p.Code)] = int32(p.Advance)
		}
		r := p.Region
		cells[i] = C.x5_font_cell{code: C.int32_t(p.Code), x: C.int32_t(r.Min.X), y: C.int32_t(r.Min.Y), width: C.int32_t(r.Dx()), height: C.int32_t(r.Dy()), advance: C.int32_t(p.Advance), page: C.int32_t(p.Page), left: C.float(p.Left), top: C.float(-metrics.Ascent)}
	}
	var pin runtime.Pinner
	defer pin.Unpin()
	nativePages := make([]C.x5_bitmap_page, len(pages))
	for i, page := range pages {
		data := unsafe.SliceData(page.Pix)
		pin.Pin(data)
		nativePages[i] = C.x5_bitmap_page{pixels: (*C.uint8_t)(unsafe.Pointer(data)), width: C.int(page.Bounds().Dx()), height: C.int(page.Bounds().Dy())}
	}
	font := C.x5_bitmap_font(w.native, base, C.X5_CAPTION_BITMAP, C.int(px), C.int(metrics.Ascent), C.int(metrics.Descent), unsafe.SliceData(nativePages), C.size_t(len(nativePages)), unsafe.SliceData(cells), C.size_t(len(cells)), nil, &fail)
	if font == nil {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	return font, nil
}
