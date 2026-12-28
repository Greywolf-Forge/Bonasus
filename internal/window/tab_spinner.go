//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
	"runtime/cgo"
)

func (m *tabMount) validSpinner(key gfc.PaintTarget, class func(nodeRef, string) bool) bool {
	c := m.spinners[key]
	return c != nil && c.root == m.nodes[key] && class(c.root, "Control") && class(c.edit, "LineEdit") && class(c.arrows[0], "Button") && class(c.arrows[1], "Button")
}

func (s *scene) mountTabSpin(root nodeRef, key gfc.PaintTarget, n gfc.Node, signal cgo.Handle) {
	if n.Spin == nil {
		s.err = fmt.Errorf("missing spinner at %v", key)
		return
	}
	format := spinFormat{n.Spin.Width, n.Spin.Precision}
	value := n.Spin.SpinBox
	m, e := s.measureSpinBox(n.NamedStyle, &value, format)
	if e != nil {
		s.err = e
		return
	}
	c := &formSpinBox{tree: s.tree, key: key, root: root, format: format, styles: m.styles, editWidth: m.editWidth, held: -1, state: &formSpinState{source: value, value: value, draft: format.text(value.Value)}}
	if signal != 0 {
		c.target = signal.Value().(*signalTarget)
	}
	s.mountSpinBox(c, m, nil)
	if s.err != nil {
		return
	}
	if n.Disabled {
		c.setDisabled(s, true)
	}
	mount := s.tree.tabMount
	if mount.spinners == nil {
		mount.spinners = make(map[gfc.PaintTarget]*formSpinBox)
	}
	mount.spinners[key] = c
}

func (c *formSpinBox) setDisabled(s *scene, disabled bool) {
	c.disabled = disabled
	if disabled {
		c.hold.Cancel()
		c.held = -1
	}
	for _, arrow := range c.arrows {
		s.set(arrow, "set_disabled", disabled)
	}
	s.set(c.edit, "set_editable", !disabled)
	mode := 0
	if disabled {
		mode = 1
	}
	s.set(c.root, "set_mouse_behavior_recursive", mode)
	s.set(c.root, "set_focus_behavior_recursive", mode)
}
