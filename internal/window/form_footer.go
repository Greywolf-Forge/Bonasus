//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type formFooter struct {
	style    theme.Style
	geometry theme.SeparatorGeometry
	layers   []theme.PanelLayer
	gap      int
}

func (s *scene) prepareFormFooter(q gfc.PopupForm) (*formFooter, error) {
	found := false
	for _, part := range q.Content {
		if part.Kind != "Button" {
			continue
		}
		if part.Button < 0 || part.Button >= len(q.Buttons) {
			return nil, fmt.Errorf("popup references missing button %d", part.Button)
		}
		found = found || q.Buttons[part.Button].Default
	}
	if !found {
		return nil, nil
	}
	style, err := q.NamedStyle.StandardSeparator()
	if err != nil {
		return nil, err
	}
	geometry, err := style.HorizontalSeparatorGeometry()
	if err != nil {
		return nil, err
	}
	layers, err := style.HorizontalSeparatorLayers(false)
	if err != nil {
		return nil, err
	}
	metrics, err := q.NamedStyle.FormFlowMetrics()
	if err != nil {
		return nil, err
	}
	return &formFooter{style: style, geometry: geometry, layers: layers, gap: metrics.Gap}, nil
}

func (s *scene) formColumns(contents nodeRef, footer *formFooter) (scroll, buttons nodeRef) {
	if footer == nil {
		return s.add(contents, "ScrollContainer"), nil
	}
	root := s.add(contents, "VBoxContainer")
	s.set(root, "add_theme_constant_override", "separation", footer.gap)
	scroll = s.add(root, "ScrollContainer")
	s.set(scroll, "set_h_size_flags", 3)
	s.set(scroll, "set_v_size_flags", 3)

	separator := s.add(root, "Control")
	minimum := footer.geometry.Minimum()
	s.set(separator, "set_custom_minimum_size", vec2{float32(minimum[0]), float32(minimum[1])})
	s.set(separator, "set_h_size_flags", 3)
	s.set(separator, "set_mouse_filter", 2)
	s.trackSurface(&formSurface{frame: separator, skin: &theme.WindowSurface{Layers: footer.layers},
		separator: &footer.geometry, name: footer.style.Name, dirty: true})

	buttons = s.add(root, "VBoxContainer")
	s.set(buttons, "add_theme_constant_override", "separation", 0)
	s.set(buttons, "set_h_size_flags", 3)
	return scroll, buttons
}
