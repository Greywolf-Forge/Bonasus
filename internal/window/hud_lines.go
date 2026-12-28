//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (t *DialogTree) ShowHUDMessages(text string, style *theme.Style, width int) error {
	h := &t.hudMessages
	if text == "" && !h.area.Visible {
		return nil
	}
	if !t.alive() || t.window.gui != t {
		return errors.New("HUD messages require the active GFC tree")
	}
	var area gfc.HelpArea
	if text != "" {
		if style == nil {
			return errors.New("active theme has no HUD message panel")
		}
		area = gfc.HelpArea{Visible: true, Configured: true, Text: text, Style: *style, Width: int32(width)}
	}
	if h.area == area {
		return nil
	}
	h.parent = t.root
	s := scene{w: t.window, tree: t}
	if err := h.update(&s, area); err != nil {
		return err
	}
	if area.Visible {

		x := (width - int(h.panel.size.X) + 7) / 2
		s.set(h.panel.box, "set_position", vec2{float32(x), 47})

		s.set(t.root, "move_child", h.panel.box, min(1, len(t.window.screenRoots)))
	}
	return s.err
}
