//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc/theme"
)

type folderCaption struct {
	node            nodeRef
	active, painted bool
	hidden          bool
	on, off         theme.PanelTitleCaption
}

func (m *MainStart) ShowModCaption(w *Window, name string) error {
	if err := w.check(); err != nil {
		return err
	}
	if w.menuCaption != nil || m.captionWindow != nil || name == "" {
		return errors.New("invalid MainStart mod caption owner or name")
	}
	standard, err := m.theme.StandardLabel()
	if err != nil {
		return err
	}
	off, err := standard.Label.TitleCaption("Winoff")
	if err != nil {
		return err
	}
	s := scene{w: w}
	c := &folderCaption{node: s.add(s.sceneParent(), "Label"), on: standard.Caption, off: off}
	if c.node == nil {
		return s.err
	}
	m.captionWindow, w.menuCaption = w, c
	s.set(c.node, "set_text", name)
	s.set(c.node, "set_mouse_filter", 2)
	s.set(c.node, "set_horizontal_alignment", 2)
	s.set(c.node, "set_vertical_alignment", 0)
	s.set(c.node, "set_z_index", 1)
	s.set(c.node, "set_anchors_and_offsets_preset", 1)
	s.set(c.node, "set_h_grow_direction", 0)
	if s.err != nil {
		return s.err
	}
	return c.update(w)
}

func (c *folderCaption) update(w *Window) error {
	s := scene{w: w}

	hidden := w.gui.alive() && w.gui.frame.RenderInterfaceOnly()
	if hidden != c.hidden {
		s.set(c.node, "set_visible", !hidden)
		if s.err != nil {
			return s.err
		}
		c.hidden = hidden
	}
	if hidden {
		return nil
	}
	active, err := s.buttonWindowActive(c.node)
	if err != nil || (c.painted && active == c.active) {
		return err
	}
	face := c.on
	if !active {
		face = c.off
	}
	if err := s.fileFont(c.node, face.Face); err != nil {
		return err
	}
	s.styledLabelColors(c.node, face)

	s.set(c.node, "set_offsets_preset", 1)
	s.set(c.node, "set_offset", 2, face.Offset[0])
	s.set(c.node, "set_offset", 1, face.Offset[1])
	c.active, c.painted = active, true
	return s.err
}
