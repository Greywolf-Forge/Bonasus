//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc"
)

func (v *attachedSliderSkin) localInput(op int, px, py float32, key gfc.ScreenKey, echo bool) (bool, error) {
	if op != 5 {
		return v.pointer(op, px, py)
	}
	if !key.Down {
		return false, nil
	}
	var direction int32
	items := false
	switch key.Token {
	case "KB_PGUP":
		direction = -1
	case "KB_PGDN":
		direction = 1
	case "KB_UP", "KB_DOWN":

		if v.control.vertical || key.Shift && key.Ctrl {
			return false, nil
		}
		direction = 1
		if key.Token == "KB_UP" {
			direction = -1
		}

		items = key.Ctrl || !key.Shift && v.items != nil && len(v.items.definitions) != 0
	default:
		return false, nil
	}
	s := v.owner.current()
	if s == nil {
		return true, nil
	}
	c := v.control
	if s.integer(c.node, "is_editable") == 0 || s.integer(c.node, "is_visible_in_tree") == 0 || s.focusOwner(c.node) != c.node {
		return false, s.err
	}
	if err := v.refresh(s); err != nil {
		return true, err
	}
	if !v.available {
		return true, s.err
	}
	next := c.shown
	if items {
		if v.items != nil {
			next = v.items.layout.Navigate(c.shown, direction > 0)
		}
	} else {

		next = int32(max(int64(c.minimum), min(int64(c.maximum), int64(c.shown)+int64(direction))))
	}
	next = c.bounded(next)
	if next != c.shown {

		s.set(c.node, "set_value", float64(c.position(next)))
	}
	var inputError error
	if s.tree != nil {
		inputError = s.tree.inputError
	}
	if err := errors.Join(s.err, inputError); err != nil {
		return true, err
	}

	return true, v.paint(s)
}
