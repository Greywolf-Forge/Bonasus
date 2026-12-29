//go:build libgodot && linux && amd64 && cgo

package window

// #include "cursor.h"
import "C"

import (
	"errors"
	"image"
	"unsafe"
)

type CursorFootprint struct {
	Point, Hotspot, Size image.Point
	Ink                  image.Rectangle
}

func (w *Window) ObserveCursor() (CursorFootprint, bool, error) {
	if err := w.check(); err != nil {
		return CursorFootprint{}, false, err
	}
	if w.cursors.hidden || w.cursors.current == 0 {
		return CursorFootprint{}, false, nil
	}
	return w.clientCursorInk()
}

func (w *Window) clientCursorInk() (CursorFootprint, bool, error) {
	var sample C.x5_cursor_reading
	var failure C.x5_win_error
	if C.x5_cursor_read(w.native, &sample, &failure) == 0 {
		return CursorFootprint{}, false, errors.New(C.GoString(&failure.text[0]))
	}
	if sample.storage == nil {
		return CursorFootprint{}, false, nil
	}
	defer C.x5_cursor_read_free(sample.storage)
	size := image.Pt(int(sample.width), int(sample.height))
	pixels := unsafe.Slice(sample.pixels, size.X*size.Y)
	minX, minY, maxX, maxY := size.X, size.Y, -1, -1
	for y := 0; y < size.Y; y++ {
		for x, pixel := range pixels[y*size.X : (y+1)*size.X] {
			if uint32(pixel)>>24 != 0 {
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}
	if maxX < 0 {
		return CursorFootprint{}, false, nil
	}
	return CursorFootprint{
		Point: image.Pt(int(sample.x), int(sample.y)), Size: size,
		Hotspot: image.Pt(int(sample.xhot), int(sample.yhot)),
		Ink:     image.Rect(minX, minY, maxX+1, maxY+1),
	}, true, nil
}
