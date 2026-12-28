//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "slider.h"
#include "pointer.h"
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"runtime/cgo"
	"slices"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type sliderKey struct{ screen, activation, allocation uint64 }

type sliderPointer struct {
	attached *attachedSliderSkin
	frame    *gfc.Frame
	key      sliderKey
	anchor   int32
}

type sliderVisual struct {
	w                     *Window
	key                   sliderKey
	root, hit, grip       nodeRef
	model                 *gfc.ScreenSlider
	input                 gfc.Input
	interactive, disabled bool
	raw                   int32
	offered               []int32
	styles                [3]sliderSkin
}
type sliderSkin struct {
	state  map[string]nodeRef
	active nodeRef
}

func (s *scene) sliderSkin(parent nodeRef, r gfc.Rect, st theme.Style, prefix string, states []string, report *SceneReport) sliderSkin {
	return s.sliderSkinLayers(parent, r, prefix, states, func(key string) ([]theme.PanelLayer, error) { return st.BitmapLayers(prefix + key) }, report)
}
func (s *scene) sliderSkinLayers(parent nodeRef, r gfc.Rect, prefix string, states []string, loadLayers func(string) ([]theme.PanelLayer, error), report *SceneReport) sliderSkin {
	out := sliderSkin{state: map[string]nodeRef{}}
	var materials [][]theme.PanelLayer
	var nodes []nodeRef
	for _, key := range states {
		layers, e := loadLayers(key)
		if e != nil {
			s.err = e
			break
		}
		i := slices.IndexFunc(materials, func(v []theme.PanelLayer) bool { return slices.Equal(v, layers) })
		if i < 0 {
			p, why, e := s.planLayers(layers, int(r.Width), int(r.Height), 0)
			if e != nil {
				s.err = e
				break
			}
			if why != "" {
				s.err = fmt.Errorf("%s: %s", prefix+key, why)
				break
			}
			n, e := s.paintLayers(parent, p, report)
			if e != nil {
				s.err = e
				break
			}
			s.place(n, r)
			s.set(n, "set_visible", false)
			i = len(nodes)
			nodes = append(nodes, n)
			materials = append(materials, layers)
		}
		out.state[key] = nodes[i]
	}
	return out
}
func (k *sliderSkin) show(s *scene, state string) {
	n := k.state[state]
	if k.active == n {
		return
	}
	if k.active != nil {
		s.set(k.active, "set_visible", false)
	}
	if n != nil {
		s.set(n, "set_visible", true)
	}
	k.active = n
}
func (s *scene) drawSlider(parent nodeRef, screen gfc.Screen, index int, v gfc.ScreenWidget, report *SceneReport) nodeRef {
	root := s.add(parent, "Control")
	s.set(root, "set_mouse_filter", 2)
	m := v.Slider
	if m == nil {
		s.err = errors.New("screen slider has no layout")
		return root
	}
	if v.AutoPlaced {
		placed := m.InAllocation(v.Rect)
		m = &placed
		s.set(root, "set_clip_contents", true)
	}
	key := sliderKey{screen.Handle(), screen.Activation(), v.Allocation()}
	n := &sliderVisual{w: s.w, key: key, root: root, model: m, raw: m.Pixel(m.Value), disabled: v.Disabled, interactive: !v.Disabled && !v.Hidden && v.HitTest != 3 && v.HitTest != 4, input: gfc.Input{Frame: s.tree.frame, Dialog: screen.Handle(), Control: index}}
	if prev := s.w.gui; prev != nil && prev.frame.SameOwner(s.tree.frame) {
		if old := prev.sliders[key]; old != nil {
			if m.Value == old.model.Value {
				n.raw, n.offered = old.raw, slices.Clone(old.offered)
			} else if i := slices.Index(old.offered, m.Value); i >= 0 {
				n.raw, n.offered = old.raw, slices.Clone(old.offered[i+1:])
			}
		}
	}
	axis := "H"
	if m.Vertical {
		axis = "V"
	}
	prefix := "GFC_CtrlTheme_Bitmap_Control_Slider_Skin_" + axis + "Track_"
	states := []string{"Default", "Press", "Rollover", "Disable", "Focus", "FocusPress", "FocusRollover", "FocusDisable", "Winoff", "WinoffDisable"}
	borderStates := []string{"Default", "Disable", "Focus", "FocusDisable", "Winoff", "WinoffDisable"}
	track := m.Track()
	n.styles[0] = s.sliderSkin(root, track, m.Style, prefix+"Inner_", states, report)
	if s.err != nil {
		return root
	}
	n.styles[1] = s.sliderSkin(root, track, m.Style, prefix+"Border_", borderStates, report)
	if s.err != nil {
		return root
	}
	n.hit = s.add(root, "Control")
	s.place(n.hit, m.HitTrack())
	n.grip = s.add(root, "Control")
	r := m.Grip(n.raw)
	s.place(n.grip, r)
	n.styles[2] = s.sliderSkin(n.grip, gfc.Rect{Width: r.Width, Height: r.Height}, m.GripStyle, "GFC_CtrlTheme_Bitmap_Control_Button_Skin_", states, report)
	if s.err != nil {
		return root
	}
	filter := 2
	if n.interactive && s.w.input != nil {
		filter = 0
		s.set(root, "set_focus_mode", 2)
		h := cgo.NewHandle(n)
		s.tree.textSignals = append(s.tree.textSignals, h)
		if s.err = s.w.listenControl(n.hit, h); s.err == nil {
			s.err = s.w.listenControl(n.grip, h)
		}
	}
	s.set(n.hit, "set_mouse_filter", filter)
	s.set(n.grip, "set_mouse_filter", filter)
	if s.tree.sliders == nil {
		s.tree.sliders = map[sliderKey]*sliderVisual{}
	}
	s.tree.sliders[key] = n
	n.paint(s, true, nil, false)
	return root
}

func (n *sliderVisual) paint(s *scene, focused bool, hover nodeRef, held bool) {
	prefix := ""
	if !focused {
		prefix = "Winoff"
	} else if held {
		prefix = "Focus"
	} else if s.integer(n.root, "is_inside_tree") != 0 && s.integer(n.root, "has_focus") != 0 {
		prefix = "Focus"
	}
	base := prefix
	if n.disabled {
		base += "Disable"
	}
	border := base
	if border == "" {
		border = "Default"
	}
	for i, k := range []nodeRef{n.hit, n.grip} {
		state := base
		if !n.disabled && focused {
			if held {
				state += "Press"
			} else if hover == k {
				state += "Rollover"
			}
		}
		if state == "" {
			state = "Default"
		}
		n.styles[i*2].show(s, state)
	}
	n.styles[1].show(s, border)
}
func (w *Window) advanceSliders() error {
	if _, err := w.attachedSliderCapture(); err != nil {
		return err
	}
	p := &w.sliderPointer
	tree := w.gui
	if !tree.alive() || len(tree.sliders) == 0 {
		if p.attached == nil {
			p.frame = nil
		}
		return nil
	}
	s := scene{w: w, tree: tree}
	var active C.int
	var f C.x5_win_error
	var hover unsafe.Pointer
	if C.x5_button_window_focus(w.native, unsafe.Pointer(tree.root), &active, &f) == 0 || C.x5_hover_control(w.native, unsafe.Pointer(tree.root), &hover, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	pressed := tree.sliders[p.key]
	if p.attached == nil && (pressed == nil || !pressed.interactive || active == 0 || !tree.frame.SameOwner(p.frame) || s.integer(pressed.root, "is_visible_in_tree") == 0) {
		p.frame = nil
	}
	for _, n := range tree.sliders {
		n.paint(&s, active != 0, nodeRef(hover), p.frame != nil && p.key == n.key)
	}
	return s.err
}

func sliderEvent(target any, op int, px, py float32) {
	var w *Window
	var n *sliderVisual
	if op == 1 {
		n = target.(*sliderVisual)
		w = n.w
		if !w.gui.alive() || w.gui.sliders[n.key] != n {
			return
		}
	} else {
		w = target.(*Window)
		p := &w.sliderPointer
		if p.attached != nil || p.frame == nil || !w.gui.alive() || !p.frame.SameOwner(w.gui.frame) {
			return
		}
		n = w.gui.sliders[p.key]
	}
	p := &w.sliderPointer
	if n == nil || !n.interactive {
		p.frame = nil
		return
	}
	tree := w.gui
	s := scene{w: w, tree: tree}
	if s.integer(n.root, "is_visible_in_tree") == 0 {
		p.frame = nil
		return
	}
	var rect [4]C.float
	var f C.x5_win_error
	if C.x5_control_rect(w.native, unsafe.Pointer(n.root), &rect[0], &f) == 0 {
		tree.inputError = errors.Join(tree.inputError, errors.New(C.GoString(&f.text[0])))
		p.frame = nil
		return
	}
	x, y := int32(px-float32(rect[0])), int32(py-float32(rect[1]))
	raw := n.raw
	if op == 1 {
		p.attached = nil
		p.frame, p.key = tree.frame, n.key
		raw, p.anchor = n.model.Press(n.raw, x, y)
		s.set(n.root, "grab_focus")
		if !s.checkNativeGuard() {
			tree.inputError = errors.Join(tree.inputError, s.err)
			p.frame = nil
			return
		}
	} else {
		axis := x
		if n.model.Vertical {
			axis = y
		}
		raw = n.model.Drag(p.anchor, axis)
		if op == 3 {
			p.frame = nil
		}
	}
	if raw != n.raw {
		old := n.model.Stop(n.raw)
		n.raw = raw
		s.place(n.grip, n.model.Grip(raw))
		if !s.checkNativeGuard() {
			tree.inputError = errors.Join(tree.inputError, s.err)
			p.frame = nil
			return
		}
		if next := n.model.Stop(raw); next != old {
			message := n.input
			message.Value = next
			n.offered = append(n.offered, next)
			w.input.Post(message)
		}
	}
	if s.err != nil {
		tree.inputError = errors.Join(tree.inputError, s.err)
	}
}
