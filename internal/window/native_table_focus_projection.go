//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc"
)

type tableCellRect struct{ left, top, right, bottom int32 }

func (r tableCellRect) clip(bounds tableCellRect) tableCellRect {
	return tableCellRect{max(r.left, bounds.left), max(r.top, bounds.top), min(r.right, bounds.right), min(r.bottom, bounds.bottom)}
}

func (f *nativeTableFocus) ProjectChildFocus(change gfc.TableChildFocusChange, requested gfc.TablePosition) error {
	q0, err := f.query(0, gfc.TablePosition{})
	if err != nil {
		return err
	}
	q12, err := f.query(12, requested)
	if err != nil {
		return err
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	d, v := f.table, f.table.view
	if q12&0x20 != 0 {
		err = v.scrollState.effects(func(s *scene) error {
			current := s.focusOwner(s.objectByID(d.rootID))
			root := s.objectByID(d.rootID)
			if current == nil || current != root && s.integer(root, "is_ancestor_of", current) == 0 {
				q12 &^= 0x20
			}
			return s.err
		})
		if err != nil {
			return err
		}
		if live, err := f.Alive(); err != nil || !live {
			return err
		}
	}
	if q0&0x01000000 == 0 {
		return nil
	}
	if f.flags&0x3000 != 0x1000 {
		return errors.New("native Table projection reentered another selection axis")
	}
	model := v.widget.Table

	columns, row := model.Columns, model.Selection.Row
	old := tableCellRect{0, change.Before.Position.Row, columns, change.Before.Position.Row}
	next := tableCellRect{0, row, columns, row}
	candidate := gfc.TablePosition{Column: -1, Row: -1}
	if q12&0x20 != 0 {
		candidate.Row = row
		normalized, ok, err := f.Normalize(gfc.TablePosition{Column: model.Selection.Column, Row: row})
		if err != nil {
			return err
		}
		if ok {
			column, err := f.query(13, normalized)
			if err != nil {
				return err
			}
			candidate.Column = int32(column)
		}
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}

	membership := tableCellRect{0, 0, model.Columns - 1, model.Rows - 1}
	old, next = old.clip(membership), next.clip(membership)
	current := gfc.TablePosition{Column: model.Selection.Column, Row: model.Selection.Row}
	if old != next || current != change.Before.Position || change.Before.Selected != change.After.Selected {
		if err = f.projectCells(old); err != nil {
			return err
		}
		if live, err := f.Alive(); err != nil || !live {
			return err
		}

		if err = f.projectCells(next); err != nil {
			return err
		}
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if f.localFlags&0x3000000 != 0 {
		return errors.New("native Table focus reverse maps are outside the identity profile")
	}
	if candidate.Column != -1 && candidate.Row != -1 {

		id := v.children[candidate]
		if id != 0 {
			return f.requestFocus(candidate, id, false)
		}
	}
	return nil
}

func (f *nativeTableFocus) projectCells(captured tableCellRect) error {
	q0, err := f.query(0, gfc.TablePosition{})
	if err != nil {
		return err
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if q0&0x01000000 == 0 {
		return errors.New("native Table cell projection lost its ControlsAccess provider")
	}
	v := f.table.view
	first, last, err := v.scrollState.rows.ProjectionRows(v.scrollState.position)
	if err != nil {
		return err
	}
	area := captured.clip(tableCellRect{0, first, v.widget.Table.Columns - 1, last})

	for row := area.top; row <= area.bottom; row++ {
		for column := area.left; column <= area.right; column++ {
			pos := gfc.TablePosition{Column: column, Row: row}
			q12, err := f.query(12, pos)
			if err != nil {
				return err
			}
			if live, err := f.Alive(); err != nil || !live {
				return err
			}
			if q12&0x10 == 0 {
				continue
			}
			descriptor := uint32(0)
			current := v.widget.Table.Selection
			if pos.Row == current.Row {
				descriptor |= 0x20
			}
			if pos.Row == current.Row && pos.Column == current.Column {
				descriptor |= 0x40
			}
			slot, ok := v.slots[pos]
			if !ok {
				return errors.New("native Table projection lost its physical slot")
			}
			assigned := slot.rect
			if f.access == nil {
				return errors.New("native Table cell projection lost its provider")
			}
			id, err := f.access.Control(pos, descriptor)
			if err != nil {
				return err
			}
			if live, err := f.Alive(); err != nil || !live {
				return err
			}
			if id == 0 || id != v.children[pos] {
				return errors.New("native Table focus projection requires the retained same child")
			}
			err = v.scrollState.effects(func(s *scene) error {
				child, err := v.node(s, id, slot.id)
				if err != nil {
					return err
				}
				p, size := s.vector2(child, "get_position"), s.vector2(child, "get_size")
				if s.err != nil {
					return s.err
				}
				if p != (vec2{float32(assigned.X), float32(assigned.Y)}) ||
					size != (vec2{float32(assigned.Width), float32(assigned.Height)}) {
					return v.place(s, id, slot.id, assigned)
				}
				return nil
			})
			if err != nil {
				return err
			}
			if live, err := f.Alive(); err != nil || !live {
				return err
			}

			if q12&0x20 != 0 && descriptor&0x40 != 0 {
				if err = f.requestFocus(pos, id, true); err != nil {
					return err
				}
				if live, err := f.Alive(); err != nil || !live {
					return err
				}
			}
		}
	}
	return nil
}

func (f *nativeTableFocus) requestFocus(pos gfc.TablePosition, id uint64, tableOnly bool) error {
	d, v := f.table, f.table.view
	return v.scrollState.effects(func(s *scene) error {
		root := s.objectByID(d.rootID)
		current := s.focusOwner(root)
		if s.err != nil {
			return s.err
		}
		if tableOnly && current != root {
			return nil
		}
		child := s.objectByID(id)
		if child == nil {
			return errors.Join(s.err, errors.New("native Table focus candidate retired"))
		}
		if !tableOnly && child == current {
			return nil
		}
		primary, err := f.activationPolicy(id)
		if err != nil {
			return err
		}
		if !s.checkNativeGuard() {
			return s.err
		}
		if primary&0x30 != 0 {
			return nil
		}
		slot, ok := v.slots[pos]
		if !ok || v.children[pos] != id {
			return errors.New("native Table focus candidate changed")
		}

		return v.set(s, id, slot.id, "grab_focus")
	})
}
