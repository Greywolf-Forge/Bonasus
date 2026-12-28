// SPDX-License-Identifier: MIT
package gfc

import "errors"

func (t *Table) ChildFocusSelected(pos TablePosition, flags uint32) (bool, error) {
	if t == nil {
		return false, errors.New("Table child-focus needs a current model")
	}
	if flags&0x300000 != 0 {
		return false, errors.New("Table child-focus multi-range selection is outside the current profile")
	}
	if pos.Column < 0 || pos.Row < 0 || pos.Column >= t.Columns || pos.Row >= t.Rows || !t.Selection.Active {
		return false, nil
	}
	if flags&0x1000 != 0 && pos.Row != t.Selection.Row {
		return false, nil
	}
	if flags&0x2000 != 0 && pos.Column != t.Selection.Column {
		return false, nil
	}
	return true, nil
}

type TableCurrentCell struct {
	Position         TablePosition
	Active, Selected bool
}

type TableChildFocusChange struct {
	Before, After  TableCurrentCell
	OperationFlags uint32
	InnerCalled    bool
}

func (t *Table) CommitChildFocus(pos TablePosition, flags uint32) (out TableChildFocusChange, err error) {
	if t == nil || !t.contains(pos) {
		return out, errors.New("Table child-focus commit needs normalized physical coordinates")
	}
	if flags&0x300000 != 0 {
		return out, errors.New("Table child-focus multi-range selection is outside the current profile")
	}
	before := TablePosition{t.Selection.Column, t.Selection.Row}
	oldSelected, err := t.ChildFocusSelected(before, flags)
	if err != nil {
		return out, err
	}
	out.Before = TableCurrentCell{before, t.Selection.Active, oldSelected}
	out.After = out.Before
	out.OperationFlags = 0x30
	if t.Selection.Active {
		out.OperationFlags |= 0x40
	}

	if before == pos && t.Selection.Active {
		return out, nil
	}
	out.InnerCalled = true
	t.Selection.Active = out.OperationFlags&0x20 != 0 && out.OperationFlags&0x40 == 0
	t.Selection.Row, t.Selection.Column = pos.Row, pos.Column
	selected, err := t.ChildFocusSelected(pos, flags)
	if err != nil {
		return out, err
	}
	out.After = TableCurrentCell{pos, t.Selection.Active, selected}

	return out, nil
}
