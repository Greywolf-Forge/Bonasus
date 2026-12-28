//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"

	"bonasusx5/internal/gfc"
)

type nativeTableFocusAccess interface {
	Query(uint32, gfc.TablePosition) (uint32, error)
	Control(gfc.TablePosition, uint32) (uint64, error)
	OnSelect(*gfc.TableSelectNotice) error
}

type nativeTableFocus struct {
	table             *nativeTable
	flags, localFlags uint32
	access            nativeTableFocusAccess
	onSelect          func(*gfc.TableSelectNotice) error
	activationPolicy  func(uint64) (uint32, error)
	point             [2]int32
	cursorDefault     string
}

func (d *nativeTable) BindChildFocus(flags, localFlags uint32, access nativeTableFocusAccess, activationPolicy func(uint64) (uint32, error), onSelect func(*gfc.TableSelectNotice) error) error {
	if _, err := d.current(); err != nil {
		return err
	}
	v := d.view
	if d.childFocus != nil || v.scrollState == nil || v.dirty || v.refreshing ||
		!d.scrollPresentation.ready || access == nil || activationPolicy == nil {
		return errors.New("native Table child-focus requires one settled current provider")
	}
	if v.widget.Table.Columns != 1 || flags&0x300000 != 0 || flags&0x3000 != 0x1000 || localFlags&0x3000000 != 0 {
		return errors.New("native Table child-focus requires the ordinary identity row profile")
	}
	cursor, err := v.widget.NamedStyle.ControlCursorDefault()
	if err != nil {
		return err
	}
	f := &nativeTableFocus{table: d, flags: flags, localFlags: localFlags, access: access, activationPolicy: activationPolicy, onSelect: onSelect, point: [2]int32{-1, -1}, cursorDefault: cursor}
	if err = f.pointerProfile(0); err != nil {
		return err
	}
	d.childFocus = f
	return v.scrollState.effects(func(s *scene) error {
		if err := f.verifyDefaultCursor(s); err != nil {
			return err
		}
		for row := int32(0); row < v.widget.Table.Rows; row++ {
			pos := gfc.TablePosition{Column: 0, Row: row}
			slot, ok := v.slots[pos]
			id := v.children[pos]
			if !ok || id == 0 {
				return errors.New("native Table child-focus requires every mounted physical child")
			}
			node, err := v.node(s, id, slot.id)
			if err != nil {
				return err
			}
			for _, entry := range []struct {
				name   string
				gained bool
			}{{"focus_entered", true}, {"focus_exited", false}} {
				s.noticeRetained(node, entry.name, func() {
					live, err := f.Alive()
					if err == nil && live {
						err = v.widget.Table.ChildFocus(pos, entry.gained, f)
					}
					d.fail(err)
				}, d.owner().keepSignal)
			}
			if !s.checkNativeGuard() {
				return s.err
			}
		}
		s.noticeRetained(v.root, "mouse_entered", func() { d.fail(f.enter()) }, d.owner().keepSignal)
		s.noticeRetained(v.root, "mouse_exited", func() { d.fail(f.leave()) }, d.owner().keepSignal)
		return s.err
	})
}

func (f *nativeTableFocus) Alive() (bool, error) {
	d := f.table
	if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
		return false, err
	}
	if d.retired || d.released {
		return false, nil
	}
	if d.childFocus != f || d.view == nil || d.view.scrollState == nil {
		return false, errors.New("native Table child-focus owner changed")
	}
	err := d.view.scrollState.current()
	return err == nil, err
}
func (f *nativeTableFocus) SelectionFlags() uint32 { return f.flags }
func (f *nativeTableFocus) Normalize(pos gfc.TablePosition) (gfc.TablePosition, bool, error) {
	if f.localFlags&0x3000000 != 0 {
		return pos, false, errors.New("native Table focus axis remapping is outside the identity profile")
	}
	t := f.table.view.widget.Table
	return pos, pos.Column >= 0 && pos.Row >= 0 && pos.Column < t.Columns && pos.Row < t.Rows, nil
}
func (f *nativeTableFocus) query(kind uint32, pos gfc.TablePosition) (uint32, error) {
	if live, err := f.Alive(); err != nil || !live {
		return 0, err
	}
	if f.access == nil {
		return 0, errors.New("native Table query lost its current provider")
	}
	return f.access.Query(kind, pos)
}
func (f *nativeTableFocus) CellFlags(pos gfc.TablePosition) (uint32, error) { return f.query(12, pos) }
func (f *nativeTableFocus) EnsureCell(pos gfc.TablePosition) (bool, error) {
	if pos.Column != -1 {
		return false, errors.New("native Table horizontal ensure is outside the row profile")
	}
	return f.table.EnsureRow(pos.Row)
}
func (f *nativeTableFocus) OnSelectTable(n *gfc.TableSelectNotice) error {
	if f.onSelect != nil {
		return f.onSelect(n)
	}
	return nil
}
func (f *nativeTableFocus) OnSelectProvider(n *gfc.TableSelectNotice) error {
	if f.access != nil {
		return f.access.OnSelect(n)
	}
	return nil
}
func (f *nativeTableFocus) RedrawCurrentRows(old gfc.TablePosition) error {
	if f.flags&0x3000 != 0x1000 {
		return errors.New("native Table redraw reentered another selection axis")
	}

	for _, row := range []int32{f.table.view.widget.Table.Selection.Row, old.Row} {
		if live, err := f.Alive(); err != nil || !live {
			return err
		}
		if err := f.redrawCell(gfc.TablePosition{Column: 0, Row: row}); err != nil {
			return err
		}
	}
	return nil
}
func (f *nativeTableFocus) redrawCell(pos gfc.TablePosition) error {
	_, ok, err := f.Normalize(pos)
	if err != nil || !ok {
		return err
	}
	d := f.table
	return d.view.scrollState.effects(func(s *scene) error {
		slot, ok := d.view.slots[pos]
		if !ok {
			return errors.New("native Table redraw lost its physical slot")
		}

		if err := d.view.set(s, slot.id, d.view.contentID, "queue_redraw"); err != nil {
			return err
		}
		id := d.view.children[pos]
		if id != 0 {
			return d.view.set(s, id, slot.id, "queue_redraw")
		}
		return s.err
	})
}
