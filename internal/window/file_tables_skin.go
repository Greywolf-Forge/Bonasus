//go:build libgodot && linux && amd64 && cgo

package window

import (
	"fmt"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type fileTableSkin struct {
	viewport, marker, tree nodeRef
	style                  theme.Style
	width, height          int32
	visible                bool
	y                      int32
}

func (t *fileTables) paintTablePart(s *scene, parent nodeRef, r gfc.Rect, layers []theme.PanelLayer) (nodeRef, error) {
	plans, pending, err := s.planLayers(layers, int(r.Width), int(r.Height), 0)
	if err != nil {
		return nil, err
	}
	if pending != "" {
		return nil, fmt.Errorf("FileChooser table paint: %s", pending)
	}
	node, err := s.paintLayers(parent, plans, &t.body.report)
	if err == nil {
		s.place(node, r)
		err = s.err
	}
	return node, err
}

func (t *fileTables) paintTableBackground(s *scene, bounds gfc.ChooserTables) error {
	root := s.add(t.body.root, "Control")
	s.set(root, "set_mouse_filter", 2)
	s.set(t.body.root, "move_child", root, 0)
	for i, r := range [2]gfc.Rect{bounds.Folders, bounds.Files} {
		v := &t.skins[i]
		body := bounds.FileViewport
		if i == 0 {
			body = bounds.FolderViewport
		}
		inner, err := v.style.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Table_Skin_Inner_Default")
		if err == nil {
			_, err = t.paintTablePart(s, root, body, inner)
		}
		if err == nil {
			var borders [2]theme.PanelTitleGeometry
			borders, err = v.style.TableBorders()
			if err == nil {
				err = s.paintTableBorders(root, v.style.Name, r, body, borders, &t.body.report)
			}
		}
		if err != nil {
			s.w.destroySceneNode(root)
			return err
		}
		s.place(v.viewport, body)
	}
	s.w.destroySceneNode(t.background)
	t.background = root
	return s.err
}

func (t *fileTables) paintSelectedRows(s *scene) error {
	for i := range t.skins {
		v := &t.skins[i]
		area, selected, err := s.fileTreeRow(v.tree)
		if err != nil {
			return err
		}
		r := t.metrics.FileViewport
		if i == 0 {
			r = t.metrics.FolderViewport
		}
		show := selected && area.Height > 0 && area.Y < r.Height && int64(area.Y)+int64(area.Height) > 0
		if !show {
			if v.visible {
				s.set(v.marker, "hide")
				v.visible = false
			}
			continue
		}
		if v.marker == nil || v.width != r.Width || v.height != area.Height {
			layers, err := v.style.BitmapLayers("GFC_CtrlTheme_Bitmap_Control_Table_Skin_Row_Select")
			if err != nil {
				return err
			}
			node, err := t.paintTablePart(s, v.viewport, gfc.Rect{Y: area.Y, Width: r.Width, Height: area.Height}, layers)
			if err != nil {
				return err
			}
			s.set(v.viewport, "move_child", node, 0)
			t.window.destroySceneNode(v.marker)
			v.marker = node
			v.width = r.Width
			v.height = area.Height
			v.y = area.Y
		} else if v.y != area.Y {
			v.y = area.Y
			s.set(v.marker, "set_position", vec2{0, float32(area.Y)})
		}
		if !v.visible {
			s.set(v.marker, "show")
			v.visible = true
		}
	}
	return s.err
}
