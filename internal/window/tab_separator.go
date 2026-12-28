//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type tabSeparator struct {
	*formSurface
	style    theme.Style
	vertical bool
}

func (s *scene) mountTabSeparator(node nodeRef, key gfc.PaintTarget, n gfc.Node) {
	vertical := n.Kind == "VSeparator"
	geometry, err := n.NamedStyle.SeparatorGeometry(vertical)
	if err != nil {
		s.err = err
		return
	}
	minimum := geometry.Minimum()
	s.set(node, "set_custom_minimum_size", vec2{float32(minimum[0]), float32(minimum[1])})
	s.set(node, "set_mouse_filter", 2)
	s.set(node, "set_clip_contents", true)
	bar := &tabSeparator{formSurface: &formSurface{frame: node, separator: &geometry, name: n.Name}, style: n.NamedStyle, vertical: vertical}
	bar.setSkin(s, n.Disabled)
	if s.err != nil {
		return
	}
	m := s.tree.tabMount
	if m.separators == nil {
		m.separators = make(map[gfc.PaintTarget]*tabSeparator)
	}
	m.separators[key] = bar
	s.trackSurface(bar.formSurface)
}

func (b *tabSeparator) setSkin(s *scene, disabled bool) {
	layers, err := b.style.SeparatorLayers(b.vertical, disabled)
	if err != nil {
		s.err = err
		return
	}
	b.skin = &theme.WindowSurface{Layers: layers}
	b.size, b.dirty = [2]int{}, true
}
