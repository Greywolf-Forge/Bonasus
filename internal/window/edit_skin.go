//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc/theme"
)

type editVisual struct {
	style    theme.Style
	geometry theme.EditGeometry
	surface  formSurface
	state    theme.EditState
	caret    editCaret
}

func (s *scene) standardEdit(node nodeRef, style theme.Style, face theme.FontFace) error {
	v, err := s.standardEditVisual(node, style, face)
	if err != nil {
		return err
	}
	s.tree.edits = append(s.tree.edits, v)
	h := cgo.NewHandle(func(string) { v.surface.dirty = true })
	s.tree.textSignals = append(s.tree.textSignals, h)
	s.listenText(node, "resized", false, h)
	return s.err
}

func (s *scene) standardEditVisual(node nodeRef, style theme.Style, face theme.FontFace) (*editVisual, error) {
	g, err := style.EditGeometry()
	if err != nil {
		return nil, err
	}
	var fail C.x5_win_error
	in := g.Insets()
	if C.x5_edit_content_box(s.w.native, unsafe.Pointer(node), (*C.int32_t)(unsafe.Pointer(&in[0])), &fail) == 0 {
		return nil, errors.New(C.GoString(&fail.text[0]))
	}
	if err = s.fileFont(node, face); err != nil {
		return nil, err
	}

	s.set(node, "add_theme_constant_override", "minimum_character_width", 0)
	s.set(node, "set_expand_to_text_length_enabled", false)
	s.set(node, "set_deselect_on_focus_loss_enabled", false)
	caret, err := s.mountInsertCaret(node, style)
	if err != nil {
		return nil, err
	}
	v := &editVisual{style: style, geometry: g, surface: formSurface{frame: node, name: style.Name, dirty: true}, caret: caret}
	return v, s.err
}

func (v *editVisual) refresh(s *scene, windowActive bool) error {
	f := &v.surface
	next := theme.EditState{Focused: s.integer(f.frame, "has_focus") != 0, WindowActive: windowActive, Disabled: s.integer(f.frame, "is_editable") == 0}
	if s.err != nil {
		return s.err
	}
	if f.skin == nil || next != v.state {
		p, err := v.style.EditPaint(next, v.geometry)
		if err != nil {
			return err
		}
		for _, entry := range []struct {
			name string
			c    [4]uint8
		}{
			{"font_color", p.Text}, {"font_uneditable_color", p.Text}, {"font_selected_color", p.SelectedText}, {"selection_color", p.Selection},
		} {
			c := entry.c
			s.set(f.frame, "add_theme_color_override", entry.name, rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, float32(c[3]) / 255})
		}
		f.skin = &theme.WindowSurface{Layers: p.Layers}
		f.size, f.dirty, v.state = [2]int{}, true, next
	}
	return f.refresh(s)
}

func (t *DialogTree) statefulControls() bool {
	return t != nil && (len(t.buttons) > 0 || len(t.edits) > 0)
}

func (t *DialogTree) paintControls(s *scene, active bool) error {
	if err := t.advanceSpinBoxes(active); err != nil {
		return err
	}
	for _, b := range t.buttons {
		b.refresh(s, active)
	}
	for _, e := range t.edits {
		if err := e.refresh(s, active); err != nil {
			return err
		}
	}
	return s.err
}
