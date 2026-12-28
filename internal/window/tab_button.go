//go:build libgodot && linux && amd64 && cgo

package window

import (
	"image"
	"strings"

	"bonasusx5/internal/gfc"
)

func (s *scene) tabButton(node nodeRef, key gfc.PaintTarget, n gfc.Node) error {
	m := s.tree.tabMount
	if m.buttonCaptions == nil {
		m.buttonCaptions = make(map[gfc.PaintTarget]*attachedButtonContent)
	}
	st := n.NamedStyle
	if n.TreeCell != nil {
		m.buttonCaptions[key] = &attachedButtonContent{control: node}
		return s.mountTreeCell(node, n)
	}
	standard, err := st.StandardButtonPaint()
	if err != nil {
		return err
	}
	if !standard {
		label, err := st.LabelButtonPaint()
		if err != nil {
			return err
		}
		if !label {
			m.buttonCaptions[key] = &attachedButtonContent{control: node}
			s.set(node, "set_text", n.Text)
			return s.err
		}
	}
	g, err := st.AttachedButton()
	if err != nil {
		return err
	}
	for _, flag := range n.Flags {
		switch flag := strings.TrimPrefix(flag, "GFC_"); flag {
		case "CF_BUTTON_LEFT", "CF_BUTTON_HCENTER", "CF_BUTTON_RIGHT":
			g.Horizontal = "GFC_" + flag
		}
	}
	c := &attachedButtonContent{geometry: g, style: st, text: true, fixedBounds: n.Bounds != nil, control: node, clip: s.add(node, "Control")}
	s.set(c.clip, "set_mouse_filter", 2)
	s.set(c.clip, "set_clip_contents", true)
	m.buttonCaptions[key] = c
	if err := c.setTabText(s, n.Text); err != nil {
		return err
	}
	return s.skinFlowButton(&buttonVisual{control: node, content: c}, c.body, st, n.Name, nil)
}

func (c *attachedButtonContent) setTabText(s *scene, text string) error {
	extent, font, err := s.attachedButtonText(c.style, text)
	if err != nil {
		return err
	}
	natural := image.Pt(extent[0], extent[1])
	size, err := c.geometry.Preferred(natural)
	if err != nil {
		return err
	}
	if err := c.setCaption(s, text, font); err != nil {
		return err
	}

	if !c.fixedBounds {
		s.set(c.control, "set_custom_minimum_size", vec2{float32(size.X), float32(size.Y)})
	}
	c.natural, c.lastState = natural, ""
	return s.err
}

func (t *DialogTree) validButtonCaption(s *scene, key gfc.PaintTarget, class func(nodeRef, string) bool) bool {
	m := t.tabMount
	if m == nil {
		return false
	}
	d, ok := t.frame.Dialog(key.Owner)
	if !ok || key.Index < 0 || key.Index >= len(d.Nodes) || d.Nodes[key.Index].Kind != "Button" {
		return false
	}
	n := d.Nodes[key.Index]
	standard, err := n.NamedStyle.StandardButtonPaint()
	if err != nil {
		s.err = err
		return false
	}
	label, err := n.NamedStyle.LabelButtonPaint()
	if err != nil {
		s.err = err
		return false
	}
	c := m.buttonCaptions[key]
	if c == nil || c.control != m.nodes[key] || !class(c.control, "Button") {
		return false
	}
	if !standard && !label {
		return !c.text
	}
	return c.text && c.visual != nil && c.visual.content == c && c.visual.control == c.control &&
		class(c.clip, "Control") && c.caption != nil && c.body == c.caption.text &&
		s.borrowedNode(c.clip, "get_parent") == c.control && c.caption.valid(s, c.clip, class)
}
