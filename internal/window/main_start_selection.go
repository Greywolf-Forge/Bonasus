//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"time"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type mainArrowBank [5]cachedTexture

func (m *MainStart) loadArrows(w *Window) error {
	for bank, suffix := range []string{"l", "r"} {
		for i := range m.arrows[bank] {
			path := fmt.Sprintf("Civ4/arrow_ani_%s_%02d.tga", suffix, i+1)
			t, e := w.themeImage(theme.PanelLayer{Namespace: m.theme.Namespace, Path: path})
			if errors.Is(e, fs.ErrNotExist) {
				if i == 0 {
					break
				}
				continue
			}
			if e != nil {
				return e
			}
			if t.info.Width > math.MaxInt32 || t.info.Height > math.MaxInt32 {
				return fmt.Errorf("invalid MainStart arrow dimensions in %s", path)
			}
			m.arrows[bank][i] = t
		}
	}
	m.layout.LeftFrame = int32(m.arrows[0][0].info.Width)
	m.layout.RightFrame = int32(m.arrows[1][0].info.Width)
	return nil
}

type mainSelection struct {
	pending     []int
	captions    []nodeRef
	state       []menuCaptionState
	scene       *scene
	menu        *MainStart
	parent      nodeRef
	buttons     []nodeRef
	bounds      []gfc.Rect
	row, phase  int
	footerStart int
	deadline    int64
	dirty       bool
	nodes       [2][3]nodeRef
}

func localMillis(now time.Time) int64 {
	_, offset := now.Zone()
	return now.UnixMilli() + int64(offset)*1000
}
func (v *mainSelection) timing() (repeat int, interval int64) {
	if v.row >= v.footerStart {
		return 1, 150
	}
	return 3, 100
}
func (v *mainSelection) focus(row int, now time.Time) {
	if row == v.row {
		return
	}
	v.row = row
	v.dirty = true
	if row >= 0 {
		_, interval := v.timing()
		v.phase = 0
		v.deadline = localMillis(now) + interval
	}
}

func (v *mainSelection) advance(now time.Time) {
	if v.row < 0 {
		return
	}
	current := localMillis(now)
	if current < v.deadline {
		return
	}
	repeat, interval := v.timing()
	v.deadline = current + interval
	v.phase = (v.phase + 1) % (repeat + len(v.menu.arrows[0]) + 1)
	v.dirty = true
}
func (v *mainSelection) paint(now time.Time) {
	if v.scene.err != nil {
		return
	}
	for _, row := range v.pending {
		v.caption(row)
	}
	v.pending = v.pending[:0]
	v.advance(now)
	if !v.dirty {
		return
	}
	v.dirty = false
	s := v.scene
	repeat, _ := v.timing()
	for side := range v.nodes {
		bank := side
		footer := v.row >= v.footerStart
		footerSide := v.row - v.footerStart
		if footer {
			bank = 1 - footerSide
		}
		sprites := v.menu.arrows[bank]
		for slot, sprite := range v.nodes[side] {
			frame := v.phase - slot - 1
			if v.row < 0 || slot >= repeat || footer && side != footerSide || frame < 0 || frame >= len(sprites) || sprites[0].ref == nil || sprites[frame].ref == nil || len(v.bounds) == 0 {
				if sprite != nil {
					s.set(sprite, "set_visible", false)
				}
				continue
			}
			im := sprites[frame]
			first := sprites[0].info
			width, height := int32(first.Width), int32(first.Height)
			rect := v.bounds[v.row]
			b := v.menu.layout.Border
			x := b[0] + int32(slot)*width
			if side == 1 {
				x = rect.Width - 1 - b[2] - (int32(slot)+1)*width
			}
			y := b[1] + (rect.Height-b[1]-b[3])/2 - height/2
			var shader string
			if sprite == nil {
				sprite = s.add(v.parent, "NinePatchRect")
				v.nodes[side][slot] = sprite
				s.set(sprite, "set_mouse_filter", 2)
				s.set(sprite, "set_texture_filter", 1)
				shader = addThemeShader
			}
			if s.err != nil {
				return
			}
			region := [4]int{0, 0, int(im.info.Width), int(im.info.Height)}
			if s.err = s.w.panelPatch(sprite, im, region, shader); s.err != nil {
				return
			}

			factor := rgba{40. / 255, 57. / 255, 89. / 255, 1}
			if footer {
				factor = rgba{1, 192. / 255, 77. / 255, 1}
			}
			s.set(sprite, "set_self_modulate", factor)
			s.place(sprite, gfc.Rect{X: rect.X + x, Y: rect.Y + y, Width: int32(im.info.Width), Height: int32(im.info.Height)})
			s.set(sprite, "set_visible", true)
		}
	}
}

type menuCaptionState struct{ hover, pressed, rich, queued, disabled bool }

func (v *mainSelection) queueCaption(row int) {
	if !v.state[row].queued {
		v.state[row].queued = true
		v.pending = append(v.pending, row)
	}
}
func (v *mainSelection) caption(row int) {
	v.state[row].queued = false
	s := v.scene
	if s.err != nil {
		return
	}
	state := v.state[row]
	idx := 0
	if row == v.row {
		idx = 4
	}
	if state.disabled {
		idx += 2
	} else if state.pressed {
		idx++
	} else if state.hover {
		idx += 3
	}
	colors, e := v.menu.colors.Resolve(idx, state.hover)
	if e != nil {
		s.err = e
		return
	}
	value := func(c [4]uint8) rgba {
		return rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255}
	}
	key := "font_color"
	if state.rich {
		key = "default_color"
	}
	n := v.captions[row]
	s.set(n, "add_theme_color_override", key, value(colors.Text))
	s.set(n, "add_theme_color_override", "font_shadow_color", value(colors.Shadow))
}

func (v *mainSelection) listen(row int, listen func(nodeRef, string, func())) {
	s := v.scene
	n := v.buttons[row]
	var failure C.x5_win_error
	if C.x5_blank_button(s.w.native, unsafe.Pointer(n), &failure) == 0 {
		s.err = errors.New(C.GoString(&failure.text[0]))
		return
	}
	s.set(v.captions[row], "add_theme_constant_override", "shadow_offset_x", 1)
	s.set(v.captions[row], "add_theme_constant_override", "shadow_offset_y", 1)
	listen(n, "focus_entered", func() { v.focus(row, time.Now()); v.queueCaption(row) })
	listen(n, "focus_exited", func() {
		if v.row == row {
			v.focus(-1, time.Now())
		}
		v.queueCaption(row)
	})
	listen(n, "mouse_exited", func() { v.state[row].hover = false; v.queueCaption(row) })
	listen(n, "button_down", func() { v.state[row].pressed = true; v.queueCaption(row) })
	listen(n, "button_up", func() { v.state[row].pressed = false; v.queueCaption(row) })
	listen(n, "mouse_entered", func() {
		v.state[row].hover = true
		v.queueCaption(row)
		var active C.int
		var fail C.x5_win_error
		if C.x5_button_window_focus(s.w.native, unsafe.Pointer(n), &active, &fail) == 0 {
			s.err = errors.New(C.GoString(&fail.text[0]))
			return
		}
		if active != 0 && s.integer(n, "is_visible_in_tree") != 0 && s.integer(n, "is_disabled") == 0 {
			s.set(n, "grab_focus")
		}
	})
}
