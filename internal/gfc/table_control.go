package gfc

import (
	"cmp"
	"fmt"
	"slices"
)

func (s *Screen) attachTableControl(name, table string, pos TablePosition) (bool, error) {
	index, exists := s.named[name]
	t := s.table(table)
	if !exists || t == nil {
		return false, nil
	}
	if pos.Column < 0 || pos.Column >= t.Columns || pos.Row < 0 || pos.Row >= t.Rows {
		return false, fmt.Errorf("attachment outside %s at column %d row %d", table, pos.Column, pos.Row)
	}
	if s.within(table, name) {
		return false, fmt.Errorf("cyclic table attachment %s/%s", table, name)
	}
	w := s.Widgets[index]
	cell := TableCell{Kind: TableControl, ControlName: name, Control: w.allocation}
	old := t.Cells[pos]
	if old == cell {
		return false, nil
	}
	records := uint64(1)
	if old.Kind == TableControl {
		if i, ok := s.named[old.ControlName]; ok && s.Widgets[i].allocation == old.Control {
			records++
		}
	}
	if err := s.activity.admit(records); err != nil {
		return false, err
	}
	if err := s.activity.append(ActivityOp{Kind: ActivityReparent, Target: s.activityRef(w), Parent: s.activityParent(table)}); err != nil {
		return false, err
	}
	s.unlinkTableChild(w)
	if old.Kind == TableControl {

		s.Widgets[index].Parent = table
		s.retireTableChild(old)
		if err := s.activity.failure(); err != nil {
			return false, err
		}
	}
	index = s.named[name]
	s.Widgets[index].Parent = table
	s.serial++
	s.Widgets[index].incarnation = s.serial
	if index < s.named[table] {
		rest, branch := s.splitBranch(index)
		s.Widgets = append(rest, branch...)
		s.indexWidgets()
	}
	t.Cells[pos] = cell
	return true, nil
}

func (s *Screen) unlinkTableChild(w ScreenWidget) {
	t := s.table(w.Parent)
	if t == nil {
		return
	}
	for p, cell := range t.Cells {
		if cell.Control != 0 && cell.Control == w.allocation {
			delete(t.Cells, p)
			return
		}
	}
}

func (s *Screen) retireTableChild(cell TableCell) {
	if pos, ok := s.named[cell.ControlName]; ok && s.Widgets[pos].allocation == cell.Control {
		s.removeBranch(pos)
	}
}

func (s *Screen) updateTable(method string, a []any) (int64, bool, error) {
	t := s.table(a[0].(string))
	if method == "setTableTextKey" {
		column, searchColumn, limit := a[1].(int32), a[3].(int32), a[9].(int32)
		if t == nil || column < 0 || column >= t.Columns || searchColumn < 0 || searchColumn >= t.Columns || limit <= 0 {
			return 0, false, nil
		}

		first := min(limit, t.Rows)
		found := false
		for pos, cell := range t.Cells {
			if pos.Column == searchColumn && pos.Row < first && cell.Kind != TableControl && cell.Kind != TableSimpleItem && t.plain(pos.Column, pos.Row) == a[2].(string) {
				first, found = pos.Row, true
			}
		}
		if !found {
			return 0, false, nil
		}

		a = []any{a[0], column, first, a[4], "", a[5], a[6], a[7], a[8]}
		method = "setTableText"
	}
	type retirement struct {
		position TablePosition
		cell     TableCell
	}
	var retired []retirement
	if t != nil {
		switch method {
		case "setTableNumRows":
			n := a[1].(int32)
			if n >= 0 && n < t.Rows {
				for pos, c := range t.Cells {
					if pos.Row >= n && c.Kind == TableControl {
						retired = append(retired, retirement{pos, c})
					}
				}
			}
		case "setTableText", "setTableInt", "setTableDate":
			pos := TablePosition{a[1].(int32), a[2].(int32)}
			if cell := t.Cells[pos]; cell.Kind == TableControl {
				retired = append(retired, retirement{pos, cell})
			}
		}
	}
	var records uint64
	for _, r := range retired {
		if i, ok := s.named[r.cell.ControlName]; ok && s.Widgets[i].allocation == r.cell.Control {
			records++
		}
	}
	if err := s.activity.admit(records); err != nil {
		return 0, false, err
	}
	result, changed, err := t.update(method, a)
	if changed && err == nil {

		slices.SortFunc(retired, func(a, b retirement) int {
			if order := cmp.Compare(a.position.Row, b.position.Row); order != 0 {
				return order
			}
			return cmp.Compare(a.position.Column, b.position.Column)
		})
		for _, c := range retired {
			s.retireTableChild(c.cell)
			if err := s.activity.failure(); err != nil {
				return 0, false, err
			}
		}
	}
	return result, changed, err
}
