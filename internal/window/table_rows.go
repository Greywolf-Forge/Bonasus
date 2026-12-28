//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
)

type rowSkinKey struct {
	state  string
	height int
}
type tableRowSlot struct {
	mark  nodeRef
	skins map[rowSkinKey]nodeRef
	state rowSkinKey
}

func (s *scene) drawTableRows(content nodeRef, v gfc.ScreenWidget, activity theme.TableActivity, g tableGeometry, offset int, position func(int, tableGeometry) (int, int), report *SceneReport) (tablePaintRefresh, error) {
	width, pageHeight, pitch := g.width, g.pageHeight, g.rows.Minimum()
	t := v.Table
	if t.Rows == 0 || t.Columns == 0 || width <= 0 || pageHeight <= 0 {
		return nil, nil
	}
	states := []string{"Default", "Alt_Default"}
	if !t.Simple && !v.SelectionDisabled {
		if t.Selection.Active {
			states = append(states, "Select", "Alt_Select")
		}
		if len(t.Selection.Ranges) != 0 {
			states = append(states, "Multiselect", "Alt_Multiselect")
		}
	}
	plans := map[rowSkinKey][]themeDraw{}
	var keys []rowSkinKey
	anyPaint := false
	for _, state := range states {
		layers, pending, err := v.NamedStyle.ResolveTableRow(theme.TableRowState{
			Activity: activity, Disabled: v.Disabled,
			Alternate:   state == "Alt_Default" || state == "Alt_Select" || state == "Alt_Multiselect",
			Selected:    state == "Select" || state == "Alt_Select",
			Multiselect: state == "Multiselect" || state == "Alt_Multiselect",
		})
		if err != nil {
			return nil, err
		}
		if pending != "" {
			report.PendingGraphics = append(report.PendingGraphics, v.Name+" "+state+": "+pending)
			continue
		}
		for h := range g.rows.Heights {
			p, pending, err := s.planLayers(layers, width, h, 0)
			if err != nil {
				return nil, err
			}
			if pending != "" {
				report.PendingGraphics = append(report.PendingGraphics, v.Name+": "+pending)
				continue
			}
			if len(p) > 0 {
				key := rowSkinKey{state, h}
				plans[key] = p
				keys = append(keys, key)
				anyPaint = true
			}
		}
	}
	if !anyPaint {
		return nil, nil
	}

	count := min(int(t.Rows), (pageHeight+pitch-1)/pitch+1)
	slots := make([]tableRowSlot, count)
	for i := range slots {
		slot := &slots[i]
		slot.mark = s.add(content, "Control")
		s.set(slot.mark, "set_mouse_filter", 2)
		slot.skins = map[rowSkinKey]nodeRef{}
		for _, state := range keys {
			skin, err := s.paintLayers(slot.mark, plans[state], report)
			if err != nil {
				return nil, err
			}
			slot.skins[state] = skin
			s.set(skin, "set_visible", false)
		}
	}
	layout := func(view *scene, y int) {
		first, rowOrigin := position(y, g)
		for i := range slots {
			slot := &slots[i]
			row := int32(first + i)
			shown := row < t.Rows
			view.set(slot.mark, "set_visible", shown)
			if !shown {
				continue
			}
			state := "Default"
			if !t.Simple && !v.SelectionDisabled {
				if t.Selection.Active && t.Selection.Row == row {
					state = "Select"
				} else if _, ok := t.Selection.Ranges[row]; ok {
					state = "Multiselect"
				}
			}
			if row%2 != 0 {
				state = "Alt_" + state
			}
			_, h := g.rows.Row(int(row))
			key := rowSkinKey{state, h}
			if key != slot.state {
				if old := slot.skins[slot.state]; old != nil {
					view.set(old, "set_visible", false)
				}
				if next := slot.skins[key]; next != nil {
					view.set(next, "set_visible", true)
				}
				slot.state = key
			}
			view.place(slot.mark, gfc.Rect{Y: int32(rowOrigin), Width: int32(width), Height: int32(h)})
			rowOrigin += h
		}
	}
	layout(s, offset)
	return layout, s.err
}
