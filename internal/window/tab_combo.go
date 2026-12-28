//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "texture.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabComboPaint struct{ body, arrow *resizeThemePaint }
type tabComboPaintKey struct {
	body  string
	arrow int
}

type comboFace struct {
	node, caption nodeRef
	font          theme.FontFace
	state         theme.ComboViewState
	style         theme.Style
	disabled      bool
	size          [2]int32
	cache         map[tabComboPaintKey]*tabComboPaint
	current       *tabComboPaint
}

type tabComboFace struct {
	*comboFace
	popup              nodeRef
	items              []string
	preferred, minimum [2]int32
	list               *comboPopupSkin
}

func (c *tabComboFace) valid(s *scene, class func(nodeRef, string) bool) bool {
	if c == nil || !class(c.node, "OptionButton") || !class(c.caption, "Label") ||
		s.borrowedNode(c.caption, "get_parent") != c.node || c.current == nil ||
		!class(c.popup, "PopupMenu") || s.borrowedNode(c.node, "get_popup") != c.popup {
		return false
	}
	for _, p := range c.cache {
		for _, paint := range []*resizeThemePaint{p.body, p.arrow} {
			if paint == nil || !class(paint.root, "Control") || s.borrowedNode(paint.root, "get_parent") != c.node {
				return false
			}
		}
	}
	return c.list != nil && c.list.menu == c.popup && c.list.valid(s, class) && s.err == nil
}

func (s *scene) mountTabCombo(node nodeRef, n gfc.Node) *tabComboFace {
	if n.NamedStyle.Name == "" {
		return nil
	}
	c, err := s.mountComboFace(node, n.NamedStyle, n.Items, n.Disabled)
	if err != nil {
		s.err = err
		return nil
	}
	m, w := s.tree.tabMount, s.w
	c.bind(func(node nodeRef, signal string, use func(*scene) error) {
		s.notice(node, signal, func() {

			t := w.gui
			if !t.alive() || t.tabMount != m || t.inputError != nil {
				return
			}
			view := scene{w: w, tree: t}
			callErr := use(&view)
			if err := errors.Join(callErr, view.err); err != nil {
				t.inputError = err
			}
		})
	})
	s.tree.report.PendingGraphics = append(s.tree.report.PendingGraphics, fmt.Sprintf("%s Combo popup-button refused-open/custom-trigger gesture and extra focus passes; popup capture/navigation transition parity, full popup sizing/placement and inverted ClipCut caps, NULL primitive combine remain open", n.Name))
	return c
}

func (s *scene) mountComboFace(node nodeRef, style theme.Style, values []string, disabled bool) (*tabComboFace, error) {
	items := make([]gfc.PullDownItem, len(values))
	for i, text := range values {
		items[i].Text = text
	}
	measure, err := s.measureCombo(style, &gfc.PullDown{Items: items})
	if err != nil {
		return nil, err
	}
	s.set(node, "set_custom_minimum_size", vec2{float32(measure.width), float32(measure.height)})
	preferred := [2]int32{measure.width, measure.height}
	face, err := s.paintComboFace(node, style, values, disabled, preferred)
	if err != nil {
		return nil, err
	}

	face.preferred = preferred
	face.minimum = [2]int32{measure.button[0], max(measure.button[1], measure.minimumHeight)}
	return face, nil
}

func (s *scene) paintComboFace(node nodeRef, style theme.Style, values []string, disabled bool, size [2]int32) (*tabComboFace, error) {
	s.set(node, "set_fit_to_longest_item", false)
	popup := s.borrowedNode(node, "get_popup")
	face, err := s.newComboFace(node, style, disabled, size, popup)
	if err != nil {
		return nil, err
	}
	c := &tabComboFace{comboFace: face, popup: popup, items: values}
	c.list, err = s.mountComboPopup(c.popup, c.style, len(c.items))
	return c, errors.Join(err, s.err)
}

func (s *scene) newComboFace(node nodeRef, style theme.Style, disabled bool, size [2]int32, popup nodeRef) (*comboFace, error) {
	if s.err != nil {
		return nil, s.err
	}
	var failure C.x5_win_error
	if C.x5_blank_button(s.w.native, unsafe.Pointer(node), &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	s.set(node, "set_clip_text", true)
	s.set(node, "set_self_modulate", rgba{1, 1, 1, 0})
	c := &comboFace{node: node, style: style, disabled: disabled, cache: make(map[tabComboPaintKey]*tabComboPaint)}
	caption, err := style.ComboCaption(comboFaceState(disabled))
	if err == nil {
		err = s.fileFont(node, caption.Face)
	}
	if err == nil {
		c.caption, err = s.styledLabelNode(node, gfc.Rect{}, "", caption.Face, 0, caption)
		c.font = caption.Face
	}
	if err == nil {
		err = c.paint(s, size, popup)
	}
	return c, errors.Join(err, s.err)
}

func (c *comboFace) observeFace(observe func(nodeRef, string, func(*scene) error), refresh func(*scene) error) {
	for _, signal := range []string{"resized", "mouse_entered", "mouse_exited", "focus_entered", "focus_exited"} {
		observe(c.node, signal, refresh)
	}
}

func (c *tabComboFace) bind(observe func(nodeRef, string, func(*scene) error)) {
	refresh := func(s *scene) error {
		rect := s.observedRect(c.node)
		if s.err != nil {
			return s.err
		}
		if err := c.resize(s, [2]int32{int32(rect[2]), int32(rect[3])}); err != nil {
			return err
		}
		return c.list.refresh(s, false, false)
	}

	c.observeFace(observe, refresh)
	c.list.bind(func() nodeRef { return c.node }, observe, refresh, func(s *scene) error {
		return c.list.drawText(s, len(c.items), func(i int) string { return c.items[i] })
	})
}

func (c *tabComboFace) bindChoice(observe func(nodeRef, string, func(*scene) error)) {
	c.bind(observe)
	observe(c.node, "item_selected", func(view *scene) error {
		c.presentCaption(view, int32(view.integer(c.node, "get_selected")))
		return view.err
	})
}

func (c *tabComboFace) resize(s *scene, size [2]int32) error {
	return c.paint(s, size, c.popup)
}

func (c *comboFace) paint(s *scene, size [2]int32, popup nodeRef) error {
	if size[0] <= 0 || size[1] <= 0 {
		return s.err
	}
	layout, err := comboFaceGeometry(c.style, size[0], size[1])
	if err != nil {
		return err
	}
	state, err := c.readState(s, popup)
	if err != nil {
		return err
	}
	if c.current != nil && c.state == state && c.size == size {
		return s.err
	}
	paint, err := c.style.ComboViewPaint(state)
	if err != nil {
		return err
	}
	standard, err := layout.arrowStyle.StandardButtonPaint()
	if err != nil {
		return err
	}
	if !standard {
		return fmt.Errorf("Combo popup-button %s requires source ControlStandard renderer", layout.arrowStyle.Name)
	}
	skin := s.w.buttonSkin(layout.arrowStyle, true)
	arrowSlot, err := comboArrowSlot(skin, state)
	if err != nil {
		return fmt.Errorf("Combo popup-button %s: %w", layout.arrowStyle.Name, err)
	}
	key := tabComboPaintKey{body: paint.BitmapState, arrow: arrowSlot}
	p := c.cache[key]
	if p == nil {
		p = &tabComboPaint{}
		p.body, err = s.newResizeThemePaint(c.node, paint.Layers, layout.body, 0)
		if err != nil {
			return err
		}
		p.arrow, err = s.newResizeThemePaint(c.node, skin.materials[arrowSlot], layout.arrow, 1)
		if err != nil {
			return err
		}
		c.cache[key] = p
	} else {
		if err = p.body.update(s, layout.body); err != nil {
			return err
		}
		if err = p.arrow.update(s, layout.arrow); err != nil {
			return err
		}
	}
	if c.current != nil && c.current != p {
		s.set(c.current.body.root, "set_visible", false)
		s.set(c.current.arrow.root, "set_visible", false)
	}
	s.set(p.body.root, "set_visible", true)
	s.set(p.arrow.root, "set_visible", true)
	s.set(c.node, "move_child", p.body.root, 0)
	s.set(c.node, "move_child", p.arrow.root, 1)
	if c.font != paint.Caption.Face {
		if !paint.Caption.Face.Alpha {
			s.set(c.caption, "set_texture_filter", 0)
		}
		if err = s.fileFont(c.caption, paint.Caption.Face); err != nil {
			return err
		}
		c.font = paint.Caption.Face
	}
	s.styledLabelColors(c.caption, paint.Caption)
	s.place(c.caption, layout.caption)
	c.current, c.size, c.state = p, size, state
	return s.err
}

func (c *comboFace) readState(s *scene, popup nodeRef) (theme.ComboViewState, error) {
	state := theme.ComboViewState{Disabled: c.disabled}
	if s.integer(c.node, "is_inside_tree") == 0 {
		return state, s.err
	}
	focus := s.focusOwner(c.node)
	state.Focused = focus == c.node || focus != nil && s.integer(c.node, "is_ancestor_of", focus) != 0
	state.PopupOpen = popup != nil && s.integer(popup, "is_visible") != 0
	state.Hovered = s.integer(c.node, "is_hovered") != 0
	return state, s.err
}

func comboArrowSlot(skin *buttonSkin, state theme.ComboViewState) (int, error) {
	if skin.err != nil {
		return 0, skin.err
	}
	prefix := ""
	contexts := [3]string{"Focus", "Inactive", "Winoff"}
	if state.PopupOpen {
		prefix = "Toggle"
		contexts = [3]string{"ToggleFocus", "InactiveToggle", "WinoffToggle"}
	}
	effect := ""
	if state.Disabled {
		effect = "Disable"
	} else if state.Hovered {
		effect = "Rollover"
	}
	name := prefix + effect
	if name == "" {
		name = "Default"
	}
	slot, ok := skin.slot[name]
	if !ok {
		return 0, fmt.Errorf("missing arrow material %s", name)
	}
	for _, context := range contexts {
		other := context + effect
		otherSlot, exists := skin.slot[other]
		if !exists || otherSlot != slot {
			return 0, fmt.Errorf("unresolved source focus/activity changes %s/%s material", name, other)
		}
	}
	return slot, nil
}

func (c *tabComboFace) setDisabled(s *scene, disabled bool) error {
	if c.disabled == disabled {
		return nil
	}
	c.disabled = disabled
	return c.resize(s, c.size)
}

func (c *tabComboFace) presentCaption(s *scene, value int32) string {
	text := ""
	if value >= 0 && int64(value) < int64(len(c.items)) {
		text = c.items[value]
	}
	s.set(c.caption, "set_text", text)
	return text
}

func (c *tabComboFace) present(s *scene, value int32) {
	s.set(c.node, "set_accessibility_name", c.presentCaption(s, value))
}

func (t *DialogTree) validTabCombo(s *scene, key gfc.PaintTarget, c *tabValueControl, class func(nodeRef, string) bool) bool {
	d, ok := t.frame.Dialog(key.Owner)
	if !ok || key.Index < 0 || key.Index >= len(d.Nodes) || c == nil {
		return false
	}
	n := d.Nodes[key.Index]
	if n.Kind != "DropDown" {
		return false
	}
	if n.NamedStyle.Name == "" {
		return c.combo == nil
	}
	return c.combo != nil && c.combo.node == c.node && c.combo.valid(s, class)
}
