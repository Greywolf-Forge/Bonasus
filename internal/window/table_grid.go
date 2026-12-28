//go:build libgodot && linux && amd64 && cgo

package window

import (
	"maps"
	"slices"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

func (s *scene) drawTableGrid(content nodeRef, v gfc.ScreenWidget, activity theme.TableActivity, vertical, horizontal bool, widths map[int32]int32, origin map[int32]int, g tableGeometry, offset int, position func(int, tableGeometry) (int, int), report *SceneReport) (tablePaintRefresh, error) {
	width, rowHeight, pageHeight := g.width, g.rows.Minimum(), g.pageHeight
	rows := int(v.Table.Rows)
	if rows == 0 || width <= 0 || pageHeight <= 0 || !vertical && !horizontal {
		return nil, nil
	}
	ink, pending, err := v.NamedStyle.ResolveTableGrid(activity, v.Disabled)
	if err != nil {
		return nil, err
	}
	if pending != "" {
		report.PendingGraphics = append(report.PendingGraphics, v.Name+": "+pending)
		return nil, nil
	}
	c := ink.Color
	alpha := float32(c[3]) / 255
	if ink.Copy {
		alpha = 1
	}
	color := rgba{float32(c[0]) / 255, float32(c[1]) / 255, float32(c[2]) / 255, alpha}
	line := func() nodeRef {
		node := s.add(content, "ColorRect")
		s.set(node, "set_mouse_filter", 2)
		s.set(node, "set_color", color)
		return node
	}
	var refresh tablePaintRefresh
	if horizontal && width > 1 {
		slots := make([]nodeRef, min(rows, (pageHeight+rowHeight-1)/rowHeight+1))
		for i := range slots {
			slots[i] = line()
		}
		layout := func(view *scene, scrollY int) {
			first, rowOrigin := position(scrollY, g)
			for i, node := range slots {
				row := first + i
				view.set(node, "set_visible", row < rows)
				if row < rows {
					_, pitch := g.rows.Row(row)
					rowOrigin += pitch
					view.place(node, gfc.Rect{Y: int32(rowOrigin - 1), Width: int32(width - 1), Height: 1})
				}
			}
		}
		layout(s, offset)
		refresh = layout
	}
	height := g.rows.Pixels()
	if vertical && height > 1 {

		cols := slices.Sorted(maps.Keys(widths))
		for i, col := range cols {
			right := origin[col] + int(widths[col])
			if right == 0 {
				continue
			}
			next := v.Table.Columns
			if i+1 < len(cols) {
				next = cols[i+1]
			}
			if !ink.Copy && next > col+1 {
				report.PendingGraphics = append(report.PendingGraphics, v.Name+": blended repeated zero-width grid boundaries")
			}
			s.place(line(), gfc.Rect{X: int32(right - 1), Width: 1, Height: int32(height - 1)})
		}
	}
	return refresh, s.err
}
