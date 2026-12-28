package gfc

import (
	"maps"
	"slices"
)

type TextList struct {
	tableHeaders
	Rows     []TextRow
	Visible  int
	Selected int32
	Active   bool
	Ensure   uint64
}
type TextRow struct {
	Text    string
	Action  WidgetAction
	Justify int32
	birth   uint64
}

func (l *TextList) clone() *TextList {
	copy := *l
	copy.Rows = slices.Clone(l.Rows)
	copy.Column = maps.Clone(l.Column)
	return &copy
}
func (l *TextList) at(index int32) (*TextRow, bool) {
	if l == nil || index < 0 || int64(index) >= int64(l.Visible) {
		return nil, false
	}
	return &l.Rows[index], true
}

func (l *TextList) selectRow(row int32) {
	l.Active, l.Selected = true, row
}

func (s *Screen) updateTextList(method string, args []any) bool {
	index, ok := s.named[args[0].(string)]
	if !ok {
		return false
	}
	w := &s.Widgets[index]
	if method == "enableSelect" {
		if w.List == nil && w.Table == nil {
			return false
		}
		disabled := !args[1].(bool)
		if w.SelectionDisabled == disabled {
			return false
		}
		w.SelectionDisabled = disabled
		return true
	}
	l := w.List
	if l == nil {
		return false
	}
	switch method {
	case "clearListBoxGFC":
		if len(l.Rows) == 0 {
			return false
		}
		l.Rows = nil
		l.Visible = 0
		l.Selected = 0
		l.Ensure = 0
	case "setSelectedListBoxStringGFC":
		row := args[1].(int32)
		if row < 0 || int64(row) >= int64(len(l.Rows)) {
			return false
		}
		l.selectRow(row)
		s.serial++
		l.Ensure = s.serial
	case "updateListBox":
		if l.Visible == len(l.Rows) {
			return false
		}
		l.Visible = len(l.Rows)
	default:
		n := 1
		if method == "setListBoxStringGFC" {
			n++
		}
		text := args[n].(string)
		if text == "" && method != "setListBoxStringGFC" {
			return false
		}
		if method == "setListBoxStringGFC" {
			row := args[1].(int32)
			if row < 0 || int64(row) >= int64(len(l.Rows)) {
				return false
			}
		}
		s.serial++
		row := TextRow{Text: text, Action: WidgetAction{args[n+1].(int32), args[n+2].(int32), args[n+3].(int32)}, Justify: args[n+4].(int32), birth: s.serial}
		switch method {
		case "setListBoxStringGFC":
			l.Rows[args[1].(int32)] = row
		case "prependListBoxString":
			l.Rows = slices.Insert(l.Rows, 0, row)
		default:
			l.Rows = append(l.Rows, row)
		}
		if method != "appendListBoxStringNoUpdate" {
			l.Visible = len(l.Rows)
		}
	}
	return true
}
