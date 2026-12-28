//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"
)

func (w *Window) closeTextProbe() {
	for key, face := range w.titleFonts {
		C.x5_scene_destroy(w.native, unsafe.Pointer(face.probe))
		face.face.close()
		delete(w.titleFonts, key)
	}
	if w.textProbe != nil {
		C.x5_scene_destroy(w.native, unsafe.Pointer(w.textProbe))
		w.textProbe = nil
	}
}

func (w *Window) MeasureScreenText(source string) (int32, error) {
	width, _, err := w.measureTextExtent(source, -1)
	return int32(width), err
}

func (w *Window) measureTextExtent(source string, wrap int) (int, int, error) {
	if err := w.check(); err != nil {
		return 0, 0, err
	}
	s := scene{w: w}
	if w.textProbe == nil {
		var parent unsafe.Pointer
		var failure C.x5_win_error
		if C.x5_scene_parent(w.native, &parent, &failure) == 0 {
			return 0, 0, errors.New(C.GoString(&failure.text[0]))
		}
		n := s.add(nodeRef(parent), "RichTextLabel")
		if s.err != nil {
			return 0, 0, s.err
		}
		w.textProbe = n
		s.set(n, "hide")
		s.set(n, "set_mouse_filter", 2)
		s.set(n, "set_use_bbcode", true)
		s.set(n, "set_scroll_active", false)
		s.set(n, "set_autowrap_mode", 0)
		s.set(n, "set_fit_content", true)
		s.set(n, "add_theme_font_size_override", "normal_font_size", s.w.captionSize())
		if s.err != nil {
			w.destroySceneNode(w.textProbe)
			w.textProbe = nil
			return 0, 0, s.err
		}
	}
	if wrap >= 0 {
		s.set(w.textProbe, "set_autowrap_mode", 3)
		s.set(w.textProbe, "set_size", vec2{float32(wrap), 0})
		defer s.set(w.textProbe, "set_autowrap_mode", 0)
	}
	s.setCaption(w.textProbe, source, 1)
	width := s.integer(w.textProbe, "get_content_width")

	height := s.integer(w.textProbe, "get_content_height")
	if s.err != nil {
		return 0, 0, s.err
	}
	if width < 0 || width > math.MaxInt32 || height < 0 || height > math.MaxInt32 {
		return 0, 0, errors.New("shaped caption outside SDK coordinates")
	}
	return width, height, nil
}
