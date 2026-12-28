//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"errors"
	"math"
	"runtime/cgo"
	"unsafe"
)

func (s *scene) menuVerticalSplit(parent, upper, lower nodeRef, style theme.VerticalSplitPanel, ratio float64, minimum [2]int32, handles *[3]nodeRef, bindings *[]cgo.Handle, listen func(nodeRef, string, func())) (func() error, error) {
	divider := s.add(parent, "Control")
	handles[0] = divider
	s.set(divider, "set_mouse_filter", 0)
	s.set(divider, "set_default_cursor_shape", 9)
	background, err := style.Divider.ButtonBackgrounds()
	if err != nil {
		return nil, err
	}
	layers, err := background.Resolve("Default", false)
	if err != nil {
		return nil, err
	}
	paint, err := s.newResizeThemePaint(divider, layers, gfc.Rect{Width: 1, Height: style.Length}, 0)
	if err != nil {
		return nil, err
	}
	s.set(paint.root, "show")
	var controls [2]nodeRef
	var visuals [2]sliderSkin
	var report SceneReport
	var failure C.x5_win_error
	var mode, available, first int32
	var grab float32
	var held bool
	dirty := true
	for i, st := range style.Buttons {
		n := s.add(divider, "Button")
		controls[i] = n
		handles[i+1] = n
		s.set(n, "set_focus_mode", 0)
		size := style.Sizes[i]
		r := gfc.Rect{Width: size[0], Height: size[1]}
		s.place(n, r)
		if C.x5_blank_button(s.w.native, unsafe.Pointer(n), &failure) == 0 {
			return nil, errors.New(C.GoString(&failure.text[0]))
		}
		visuals[i] = s.staticArrowSkin(n, r, st, &report)
		if s.err != nil {
			return nil, s.err
		}
		listen(n, "pressed", func() {

			target := int32(i*2 - 1)
			if mode == 0 {
				mode = target
			} else if mode != target {
				mode = 0
			}
			held = false
			dirty = true
		})
	}
	token := cgo.NewHandle(func(e GroundEvent) {
		if e.Motion {
			if e.HeldButtons&1 == 0 {
				held = false
			}
			if held && available > 0 {
				ratio = min(1., max(0., (float64(first)+float64(e.Y-grab))/float64(available)))
				dirty = true
			}
		} else if e.Button == 1 {
			held = e.Pressed && mode == 0
			grab = e.Y
		}
	})
	*bindings = append(*bindings, token)
	if C.x5_control_local_pointer(s.w.native, unsafe.Pointer(divider), C.uintptr_t(token), &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	listen(parent, "resized", func() { dirty = true })
	win := s.borrowedNode(parent, "get_window")
	return func() error {
		if dirty {
			dirty = false
			r := s.observedRect(parent)
			width, height := int32(r[2]), int32(r[3])
			if width <= 0 || height < style.Length {
				dirty = true
				return s.err
			}
			available = height - style.Length
			first = int32(math.Floor(ratio*float64(available) + 0.5))
			if mode == 0 && available >= minimum[0]+minimum[1] {
				first = max(minimum[0], min(first, available-minimum[1]))
			} else if mode < 0 {
				first = 0
			} else if mode > 0 {
				first = available
			}
			s.set(upper, "set_visible", first > 0)
			s.set(lower, "set_visible", available > first)
			s.place(upper, gfc.Rect{Width: width, Height: first})
			s.place(lower, gfc.Rect{Y: first + style.Length, Width: width, Height: available - first})
			s.place(divider, gfc.Rect{Y: first, Width: width, Height: style.Length})
			if err := paint.update(s, gfc.Rect{Width: width, Height: style.Length}); err != nil {
				return err
			}
			x := (width - style.Sizes[0][0] - style.Sizes[1][0] - style.Spacing) / 2

			for _, i := range [...]int{1, 0} {
				n := controls[i]
				size := style.Sizes[i]
				s.place(n, gfc.Rect{X: x, Y: (style.Length - size[1]) / 2, Width: size[0], Height: size[1]})
				s.set(n, "set_disabled", mode == int32(i*2-1))
				x += size[0] + style.Spacing
			}
		}
		active := s.integer(win, "has_focus") != 0
		if !active {
			held = false
		}
		for i, n := range controls {
			draw := s.integer(n, "get_draw_mode")
			state := "Default"
			switch {
			case !active && draw == 3:
				state = "WinoffDisable"
			case !active:
				state = "Winoff"
			case draw == 3:
				state = "Disable"
			case draw == 1 || draw == 4:
				state = "Press"
			case draw == 2:
				state = "Rollover"
			}
			visuals[i].show(s, state)
		}
		return s.err
	}, s.err
}
