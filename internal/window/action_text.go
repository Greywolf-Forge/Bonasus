//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "scene.h"
*/
import "C"

import (
	"fmt"
	"image"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type actionTextLeaf struct {
	stack, button, label nodeRef
	paint                *buttonVisual
}

type pointCaption struct {
	style theme.Style
	text  string
}

type pointSize struct {
	caption pointCaption
	size    image.Point
}

func (s *scene) prepareHiddenPoint(v gfc.ScreenWidget) error {
	key := pointCaption{v.NamedStyle, v.Text}
	if s.tree.hiddenCaptions[key] {
		return nil
	}
	if s.previous == nil || !s.previous.hiddenCaptions[key] {

		if _, err := s.pointTextRect(v, v.Rect); err != nil {
			return err
		}
		if _, err := v.NamedStyle.ButtonContent(); err != nil {
			return err
		}
		if _, err := v.NamedStyle.ButtonCaptionPalette(); err != nil {
			return err
		}
		if _, err := v.NamedStyle.ButtonBorder(); err != nil {
			return err
		}
	}
	if s.tree.hiddenCaptions == nil {
		s.tree.hiddenCaptions = make(map[pointCaption]bool)
	}
	s.tree.hiddenCaptions[key] = true
	return nil
}

func (s *scene) pointTextSize(v gfc.ScreenWidget) (image.Point, error) {
	key := pointCaption{v.NamedStyle, v.Text}
	if s.tree != nil && v.Name != "" {
		if m, ok := s.tree.pointSizes[v.Name]; ok && m.caption == key {
			return m.size, nil
		}
		if s.tree.pointSizes == nil {
			s.tree.pointSizes = make(map[string]pointSize)
		}
		if s.previous != nil {
			if m, ok := s.previous.pointSizes[v.Name]; ok && m.caption == key {
				s.tree.pointSizes[v.Name] = m
				return m.size, nil
			}
		}
	}
	extent, _, err := s.attachedButtonText(v.NamedStyle, v.Text)
	if err != nil {
		return image.Point{}, err
	}
	geometry, err := v.NamedStyle.AttachedButton()
	if err != nil {
		return image.Point{}, err
	}
	geometry.Minimum = [2]int{}
	size, err := geometry.Preferred(image.Pt(extent[0], extent[1]))
	if err == nil && s.tree != nil && v.Name != "" {
		s.tree.pointSizes[v.Name] = pointSize{key, size}
	}
	return size, err
}

func (s *scene) pointTextRect(v gfc.ScreenWidget, origin gfc.Rect) (gfc.Rect, error) {
	size, err := s.pointTextSize(v)
	if err != nil {
		return origin, err
	}
	return v.PointCaptionBounds(origin, size.X, size.Y)
}

func (s *scene) pointActionText(parent nodeRef, key gfc.PaintTarget, v gfc.ScreenWidget, origin gfc.Rect, signal cgo.Handle) (leaf actionTextLeaf, rect gfc.Rect, err error) {
	rect, err = s.pointTextRect(v, origin)
	if err != nil {
		return
	}
	g, err := v.NamedStyle.ButtonContent()
	if err != nil {
		return
	}
	face, _, err := v.NamedStyle.FormButtonSize()
	if err != nil {
		return
	}
	font, err := s.w.titleFont(face)
	if err != nil {
		return
	}
	leaf.stack = s.add(parent, "MarginContainer")
	s.set(leaf.stack, "set_mouse_filter", 2)
	leaf.button = s.add(leaf.stack, "Button")
	s.set(leaf.button, "set_flat", true)
	plane := s.add(leaf.stack, "Control")
	s.set(plane, "set_mouse_filter", 2)
	leaf.label = s.titleLabel(plane, &font.face)
	leaf.paint = &buttonVisual{control: leaf.button}
	if err = s.skinFlowButton(leaf.paint, leaf.label, v.NamedStyle, v.Name, nil); err != nil {
		return
	}
	leaf.paint.flow.point = &g
	leaf.updatePoint(s, v, rect)
	s.listen(leaf.button, key.Owner, key.Index, "Button", signal)
	return leaf, rect, s.err
}

func (leaf actionTextLeaf) updatePoint(s *scene, w gfc.ScreenWidget, rect gfc.Rect) {

	text := s.setFaceCaption(leaf.label, w.Text, w.Justify, w.NamedStyle)
	s.set(leaf.button, "set_accessibility_name", text)
	g := leaf.paint.flow.point

	s.place(leaf.button, gfc.Rect{Width: rect.Width, Height: rect.Height})
	width := rect.Width - int32(g.Border[0]+g.Border[2]+g.Extra[0]+g.Extra[2])
	height := rect.Height - int32(g.Border[1]+g.Border[3]+g.Extra[1]+g.Extra[3])
	s.set(leaf.label, "set_position", pointCaptionOffset(g, false))
	s.set(leaf.label, "set_size", vec2{float32(max(0, width)), float32(max(0, height))})
	leaf.paint.flow.lastState = ""
}

func pointCaptionOffset(g *theme.ButtonContent, down bool) vec2 {
	offset := g.ContentOffset.Add(g.TextOffset).Add(image.Pt(g.Border[0]+g.Extra[0], g.Border[1]+g.Extra[1]))
	if down {
		offset = offset.Add(g.PressText)
	}
	return vec2{float32(offset.X), float32(offset.Y)}
}

func (t *DialogTree) replaceActionText(s *scene, key gfc.PaintTarget, w gfc.ScreenWidget, frame *gfc.Frame) (err error) {
	leaf, ok := t.actionText[key]
	if !ok {
		return fmt.Errorf("missing retained action text %d:%d", key.Owner, key.Index)
	}
	next := s.add(leaf.stack, "Button")
	defer func() {
		if err != nil && next != nil {
			delete(t.buttonTargets, next)
			delete(t.hoverTargets, next)
			C.x5_scene_destroy(s.w.native, unsafe.Pointer(next))
		}
	}()
	s.set(next, "set_flat", true)
	if leaf.paint == nil {
		s.caption(next, leaf.label, w.Text, w.Justify)
	} else {
		rect, err := s.pointTextRect(w, w.Rect)
		if err != nil {
			return err
		}
		border, err := w.NamedStyle.ButtonBorder()
		if err != nil {
			return err
		}
		if err = s.buttonContentBox(next, border); err != nil {
			return err
		}
		successor := leaf
		successor.button = next
		successor.updatePoint(s, w, rect)
		s.place(leaf.stack, rect)
	}
	if w.Disabled {
		s.set(next, "set_disabled", true)
	}
	if w.HitTest == 3 || w.HitTest == 4 {
		s.set(next, "set_mouse_filter", 2)
	}
	s.set(leaf.stack, "move_child", next, 0)
	s.listen(next, key.Owner, key.Index, "Button", t.signal)
	if s.err != nil {
		return s.err
	}
	if target, ok := t.buttonTargets[next]; ok {
		target.input.Frame = frame
		t.buttonTargets[next] = target
		in := target.input
		t.hoverTargets[next] = &in
	}
	delete(t.buttonTargets, leaf.button)
	delete(t.hoverTargets, leaf.button)
	C.x5_scene_destroy(s.w.native, unsafe.Pointer(leaf.button))
	leaf.button = next
	if leaf.paint != nil {
		leaf.paint.control = next
	}
	t.actionText[key] = leaf
	return nil
}
