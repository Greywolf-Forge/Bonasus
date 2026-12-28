//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "rich_geometry.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unicode/utf16"
)

var errPlainCaretInterior = errors.New("plain document interior caret geometry is not bound")

type plainCaretGeometry struct {
	SourceOffset, NativeOffset   int32
	Line, LineStart, LineEnd     int32
	X, Y, Height, DocumentHeight int32
}

func plainTextLength(text string) (int32, error) {
	var n int64
	for _, r := range text {
		n += int64(utf16.RuneLen(r))
	}
	if n > math.MaxInt32 {
		return 0, errors.New("plain document exceeds source signed text count")
	}
	return int32(n), nil
}
func richSourcePixel(v float64) (int32, error) {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < math.MinInt32 || v > math.MaxInt32 || v != math.Trunc(v) {
		return 0, fmt.Errorf("native line metric is outside source integer geometry: %g", v)
	}
	return int32(v), nil
}
func (c *staticEdit) plainEndpoint(position int32) (plainCaretGeometry, error) {
	s := c.liveScene()
	return c.plainEndpointAt(&s, c.label, position)
}
func (c *staticEdit) prepareEndpoint(position int32) (g plainCaretGeometry, err error) {
	margins := c.metrics.Margins()
	width := int64(c.state.Client[0]) - int64(margins[0]) - int64(margins[2])
	if width <= 0 || width > math.MaxInt32 {
		return g, errors.New("plain caret needs positive formatter width")
	}
	s := c.candidateScene()
	err = c.withProbe(&s, int32(width), func(probe nodeRef) error {
		var e error
		g, e = c.plainEndpointAt(&s, probe, position)
		return e
	})
	return g, err
}
func (c *staticEdit) plainEndpointAt(s *scene, label nodeRef, position int32) (plainCaretGeometry, error) {
	var g plainCaretGeometry
	if c.document == nil {
		return g, errors.New("plain caret needs the existing native document")
	}
	count, err := plainTextLength(c.widget.Text)
	if err != nil {
		return g, err
	}
	if position != 0 && position != count {
		return g, errPlainCaretInterior
	}
	if !s.checkNativeGuard() {
		return g, s.err
	}
	id := uint64(s.integer(label, "get_instance_id"))
	read := func(method string, args ...any) int {
		if s.err != nil {
			return 0
		}
		live := s.objectByID(id)
		if live == nil {
			s.err = errors.Join(s.err, errors.New("plain formatter retired during geometry query"))
			return 0
		}
		value := s.integer(live, method, args...)
		if s.objectByID(id) == nil {
			s.err = errors.Join(s.err, errors.New("plain formatter retired during geometry query"))
		}
		return value
	}
	lines := read("get_line_count")
	chars := read("get_total_character_count")
	docHeight := read("get_content_height")
	lineSeparation := read("get_theme_constant", "line_separation")
	paragraphSeparation := read("get_theme_constant", "paragraph_separation")
	if s.err != nil {
		return g, s.err
	}
	if lines <= 0 || lines > math.MaxInt32 || chars < 0 || chars > math.MaxInt32 || docHeight <= 0 || docHeight > math.MaxInt32 {
		return g, errors.New("plain formatter has no representable actual lines")
	}

	if lineSeparation != 0 || paragraphSeparation != 0 {
		return g, errors.New("plain caret backend separation is not bound")
	}
	line := 0
	if position == count {
		line = lines - 1
	}
	var raw C.x5_rich_line_geometry
	var failure C.x5_win_error
	if C.x5_rich_line_read(c.window.native, C.uint64_t(id), C.int64_t(line), &raw, &failure) == 0 {
		return g, errors.New(C.GoString(&failure.text[0]))
	}
	if !s.checkNativeGuard() {
		return g, s.err
	}
	y, err := richSourcePixel(float64(raw.offset))
	if err != nil {
		return g, err
	}
	height, err := richSourcePixel(float64(raw.height))
	if err != nil {
		return g, err
	}
	width, err := richSourcePixel(float64(raw.width))
	if err != nil {
		return g, err
	}
	if y < 0 || height <= 0 || width < 0 || raw.start < 0 || raw.end < raw.start {
		return g, errors.New("invalid actual plain formatter line")
	}
	g = plainCaretGeometry{SourceOffset: position, Line: int32(line), LineStart: int32(raw.start), LineEnd: int32(raw.end), Y: y, Height: height, DocumentHeight: int32(docHeight)}
	if position == count {
		g.X = width
		g.NativeOffset = int32(chars)
	}
	return g, nil
}
