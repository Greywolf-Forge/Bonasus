// SPDX-License-Identifier: MIT
package gfc

import "errors"

type TableSelectNotice struct {
	Parameters [6]int32
	Flags      uint32
}

type TableChildFocusPort interface {
	Alive() (bool, error)
	SelectionFlags() uint32
	Normalize(TablePosition) (TablePosition, bool, error)
	CellFlags(TablePosition) (uint32, error)
	ProjectChildFocus(TableChildFocusChange, TablePosition) error
	EnsureCell(TablePosition) (bool, error)
	RedrawCurrentRows(TablePosition) error
	OnSelectTable(*TableSelectNotice) error
	OnSelectProvider(*TableSelectNotice) error
	RedrawCachedPoint() error
}

func tableEnsureAxes(pos TablePosition, flags uint32) TablePosition {
	if flags&0x1000 == 0 {
		pos.Row = -1
	}
	if flags&0x2000 == 0 {
		pos.Column = -1
	}
	return pos
}

func (t *Table) ChildFocus(pos TablePosition, gained bool, port TableChildFocusPort) error {
	if t == nil || port == nil {
		return errors.New("Table child-focus needs its current model and owner")
	}
	if !gained {
		return nil
	}
	if live, err := port.Alive(); err != nil || !live {
		return err
	}
	selected, err := t.ChildFocusSelected(pos, port.SelectionFlags())
	if err != nil || selected {
		return err
	}
	normalized, admitted, err := port.Normalize(pos)
	if err != nil || !admitted {
		return err
	}
	if live, err := port.Alive(); err != nil || !live {
		return err
	}
	cellFlags, err := port.CellFlags(normalized)
	if err != nil {
		return err
	}
	if live, err := port.Alive(); err != nil || !live {
		return err
	}
	if cellFlags&0x8000 != 0 {
		return nil
	}
	change, err := t.CommitChildFocus(pos, port.SelectionFlags())
	if err != nil {
		return err
	}
	if change.InnerCalled {
		if err = port.ProjectChildFocus(change, pos); err != nil {
			return err
		}
		if live, err := port.Alive(); err != nil || !live {
			return err
		}
		changed, err := port.EnsureCell(tableEnsureAxes(pos, port.SelectionFlags()))
		if err != nil {
			return err
		}
		if live, err := port.Alive(); err != nil || !live {
			return err
		}
		current := TablePosition{t.Selection.Column, t.Selection.Row}
		if !changed && change.OperationFlags&4 == 0 &&
			(current != change.Before.Position || change.Before.Active != change.After.Active) {
			if err = port.RedrawCurrentRows(change.Before.Position); err != nil {
				return err
			}
			if live, err := port.Alive(); err != nil || !live {
				return err
			}
		}
		current = TablePosition{t.Selection.Column, t.Selection.Row}
		flags := port.SelectionFlags()
		if flags&0x300000 != 0 {
			return errors.New("Table child-focus reentered multi-range selection outside the current profile")
		}
		if current != change.Before.Position || change.Before.Selected != change.After.Selected || flags&0x40000 != 0 {
			notice := &TableSelectNotice{Parameters: [6]int32{
				current.Column, current.Row, int32(change.OperationFlags>>12) & 7,
				change.Before.Position.Column, change.Before.Position.Row, 0,
			}}
			if err = port.OnSelectTable(notice); err != nil {
				return err
			}
			if live, err := port.Alive(); err != nil || !live {
				return err
			}

			if err = port.OnSelectProvider(notice); err != nil {
				return err
			}
			if live, err := port.Alive(); err != nil || !live {
				return err
			}
		}
	}

	if _, err = port.EnsureCell(tableEnsureAxes(pos, port.SelectionFlags())); err != nil {
		return err
	}
	if live, err := port.Alive(); err != nil || !live {
		return err
	}
	return port.RedrawCachedPoint()
}
