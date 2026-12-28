//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"fmt"
)

func (m *tabMount) validPanel(key gfc.PaintTarget, class func(nodeRef, string) bool) bool {
	p := m.panels[key]
	return p != nil && p.title != nil && p.frame == m.nodes[key] && class(p.frame, "MarginContainer") && class(p.paintParent, "Node2D")
}

func (s *scene) mountTabPanel(frame nodeRef, key gfc.PaintTarget, n gfc.Node) {
	if n.NamedStyle.Name == "" {
		s.err = fmt.Errorf("Tab panel %q requires its mounted style", n.Name)
		return
	}

	if n.Kind == "Panel" && n.Text != "" {
		s.tree.report.PendingGraphics = append(s.tree.report.PendingGraphics, n.Name+": setText without a Panel title child")
		n.Text = ""
	}
	anchor := s.add(frame, "Node2D")
	s.set(anchor, "set_draw_behind_parent", true)
	p := &formSurface{title: &gfc.ScreenWidget{Kind: n.Kind, Name: n.Name, Text: n.Text, Disabled: n.Disabled, NamedStyle: n.NamedStyle}, frame: frame, paintParent: anchor, dirty: true}
	s.tabPanelMargins(p)
	if s.err != nil {
		return
	}
	m := s.tree.tabMount
	if m.panels == nil {
		m.panels = make(map[gfc.PaintTarget]*formSurface)
	}
	m.panels[key] = p
	s.trackSurface(p)
}

func (s *scene) tabPanelMargins(p *formSurface) {
	v := *p.title
	g, err := v.NamedStyle.PanelTitleGeometry()
	if err != nil {
		s.err = err
		return
	}
	state := "Default"
	if v.Disabled {
		state = "Disable"
	}
	_, _, w, h, err := s.measurePanelCaption(v, g.Label, state)
	if err != nil {
		s.err = err
		return
	}
	if v.Kind == "Panel" {
		h = -1
	}
	in, err := g.Insets(h)
	if err != nil {
		s.err = err
		return
	}
	for i, side := range []string{"margin_left", "margin_top", "margin_right", "margin_bottom"} {
		s.set(p.frame, "add_theme_constant_override", side, in[i])
	}
	s.set(p.frame, "set_custom_minimum_size", vec2{float32(in[0] + w + in[2]), float32(in[1] + in[3])})
}
