//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "font.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (w *Window) hintedAdvances(raw []byte, index, pixels int, codes []uint32) ([]int32, error) {
	out := make([]int32, len(codes))
	var fail C.x5_win_error
	if C.x5_font_advances(w.native, (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(raw))), C.size_t(len(raw)), C.int(index), C.int(pixels), (*C.uint32_t)(unsafe.Pointer(unsafe.SliceData(codes))), C.size_t(len(codes)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(out))), &fail) == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	return out, nil
}

type fileFieldMeasure struct {
	gfc.ChooserFieldFont
	path, filter int32
}

func (w *Window) fileFieldMetrics(st theme.FileControlStyles, text gfc.FileChooserText) (m gfc.ChooserFieldMetrics, err error) {
	m.EditBox, err = st.Edit.EditGeometry()
	if err != nil {
		return m, err
	}
	label, err := st.Label.TitleCaption("Default")
	if err != nil {
		return m, err
	}
	btn, _, err := st.Button.FormButtonSize()
	if err != nil {
		return m, err
	}
	measured := make(map[theme.FontFace]fileFieldMeasure)
	path, _, _ := text.FieldCaptions()
	for _, face := range []theme.FontFace{label.Face, st.EditFace, btn, st.ComboFace} {
		if _, ok := measured[face]; ok {
			continue
		}
		value, e := w.measureFileField(face, path, text.Filter)
		if e != nil {
			return m, e
		}
		measured[face] = value
	}
	m.Label = measured[label.Face].ChooserFieldFont
	m.Edit = measured[st.EditFace].ChooserFieldFont
	m.Button = measured[btn].ChooserFieldFont
	m.Combo = measured[st.ComboFace].ChooserFieldFont
	m.PathCaptionWidth = measured[label.Face].path
	m.WidestFilterWidth = measured[st.ComboFace].filter
	return m, nil
}

func (w *Window) measureFileField(face theme.FontFace, path, filter string) (m fileFieldMeasure, err error) {

	font, err := w.titleFont(face)
	if err != nil {
		return m, err
	}
	codes := []uint32{'X'}
	for _, r := range path {
		codes = append(codes, uint32(r))
	}
	firstFilter := len(codes)
	for _, r := range filter {
		codes = append(codes, uint32(r))
	}
	widths, err := w.hintedAdvances(font.sourceData, font.sourceIndex, face.Size, codes)
	if err != nil {
		return m, err
	}
	m.ChooserFieldFont = gfc.ChooserFieldFont{Height: font.metrics.Height(), MaxWidth: font.metrics.MaxWidth, XAdvance: widths[0]}
	width := func(v []int32, fallback string) (int32, error) {
		var sum int64
		for _, n := range v {
			if n < 0 {

				s := scene{w: w}
				err := s.withFontProbe(font, true, func(probe fontProbe) error {
					probe.set(&s, "set_use_bbcode", false)
					probe.set(&s, "set_autowrap_mode", 0)
					probe.set(&s, "set_horizontal_alignment", 0)
					probe.set(&s, "set_text", fallback)
					sum = int64(s.integer(probe.node(&s), "get_content_width"))
					return s.err
				})
				if err != nil {
					return 0, err
				}
				break
			}
			sum += int64(n)
		}
		if sum < 0 || sum > math.MaxInt32 {
			return 0, fmt.Errorf("chooser label exceeds signed GFC width")
		}
		return int32(sum), nil
	}
	m.path, err = width(widths[1:firstFilter], path)
	if err != nil {
		return m, err
	}
	m.filter, err = width(widths[firstFilter:], filter)
	return m, err
}
