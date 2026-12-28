//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (s *scene) mountTreeCell(node nodeRef, n gfc.Node) error {
	c, st := n.TreeCell, n.NamedStyle
	indent, err := st.TreeIndent()
	if err != nil {
		return err
	}
	w, h := c.Width, n.Bounds.Height
	if int64(indent)*int64(c.Depth) >= int64(w) {
		return fmt.Errorf("tree indentation outside %s", n.Name)
	}
	if err := s.buttonContentBox(node, [4]int32{}); err != nil {
		return err
	}
	s.set(node, "set_flat", true)
	box := s.add(node, "Control")
	s.set(box, "set_mouse_filter", 2)
	s.set(box, "set_clip_contents", true)
	s.place(box, gfc.Rect{Width: w, Height: h})
	paint := func(layers []theme.PanelLayer, width int32) error {
		plans, pending, err := s.planLayers(layers, int(width), int(h), 0)
		if err != nil {
			return err
		}
		if pending != "" {
			return fmt.Errorf("%s tree bitmap: %s", n.Name, pending)
		}
		_, err = s.paintLayers(box, plans, &s.tree.report)
		return err
	}
	layers, pending, err := st.ResolveTableRow(theme.TableRowState{Activity: theme.TableActive, Alternate: c.Alternate})
	if err != nil {
		return err
	}
	if pending != "" {
		return fmt.Errorf("%s tree row: %s", n.Name, pending)
	}
	if err = paint(layers, w); err != nil {
		return err
	}
	if c.Branch {
		part := "OpenBox"
		if c.Collapsed {
			part = "ClosedBox"
		}
		layers, err = st.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Tree_Skin_Indent_" + part + "_Default")
		if err != nil {
			return err
		}
		if err = paint(layers, indent); err != nil {
			return err
		}
	}
	x := indent*c.Depth + 2
	if c.Icon != "" {
		icon := s.add(box, "TextureRect")
		s.set(icon, "set_mouse_filter", 2)
		s.set(icon, "set_expand_mode", 1)
		s.set(icon, "set_stretch_mode", 5)
		art, err := s.attachButtonArt(icon, c.Icon)
		if err != nil {
			return err
		}
		s.tree.report.Textures = append(s.tree.report.Textures, art)
		s.place(icon, gfc.Rect{X: x, Y: 1, Width: h - 2, Height: h - 2})
		x += h
	}
	font, err := s.tableCellFonts(gfc.ScreenWidget{Name: n.Name, NamedStyle: st}, &s.tree.report)(false)
	if err != nil {
		return err
	}
	group := tableInkGroup{style: st, name: n.Name}
	if err = group.resolve(theme.TableActive); err != nil {
		return err
	}
	if group.pending != "" {
		return fmt.Errorf("%s", group.pending)
	}
	s.drawTableCaption(box, tableCaptionKey{}, tableCaptionStyle{
		text: n.Text, align: 1, style: st, font: font,
		rect: gfc.Rect{X: x, Width: w - x, Height: h},
	}, &group)
	return s.err
}
