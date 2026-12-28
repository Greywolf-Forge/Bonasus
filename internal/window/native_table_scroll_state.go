//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc"
)

type nativeTableScrollProfile struct {
	Uniform, AnchorEnd bool
	WheelRows          int32
}

type nativeTableScrollState struct {
	table         *nativeTable
	profile       nativeTableScrollProfile
	rows          gfc.TableScrollRows
	position      gfc.TableScrollPosition
	busy, pending bool
}

func (v *tableView) scrollRows(g tableGeometry, uniform bool) (gfc.TableScrollRows, error) {
	if g.rowHeight <= 0 && v.widget.Table.Rows != 0 || g.pageHeight < 0 ||
		int64(g.rowHeight)*int64(v.widget.Table.Rows) > math.MaxInt32 {
		return gfc.TableScrollRows{}, errors.New("native Table row layout is outside ordinary source Scroll")
	}
	rows := gfc.TableScrollRows{Heights: make([]int32, int(v.widget.Table.Rows)), Client: int32(g.pageHeight), Uniform: uniform}
	for i := range rows.Heights {
		rows.Heights[i] = int32(g.rowHeight)
	}
	_, err := rows.Range()
	return rows, err
}

func (d *nativeTable) BindScrollCommands(profile nativeTableScrollProfile) error {
	if _, err := d.current(); err != nil {
		return err
	}
	if profile.AnchorEnd {
		return errors.New("native Table anchor-end resize is outside the ordinary source profile")
	}
	v, b := d.view, d.scrollPresentation
	if b == nil || !b.ready || v.dirty || v.refreshing || v.scrollState != nil {
		return errors.New("native Table Scroll commands require one settled source presentation")
	}
	rows, err := v.scrollRows(v.geometry, profile.Uniform)
	if err != nil {
		return err
	}
	s := b.scene()
	offset := s.integer(s.objectByID(v.scrollID), "get_v_scroll")
	if s.err != nil {
		return s.err
	}
	if offset != 0 {
		return errors.New("native Table source Scroll binding needs the actual constructor zero position")
	}
	p := gfc.TableScrollPosition{}
	st := &nativeTableScrollState{table: d, profile: profile, rows: rows, position: p}
	if err = s.checkTablePaint(v.decorEdges); err != nil {
		return err
	}
	v.scrollState = st
	return st.apply(p)
}

func (st *nativeTableScrollState) current() error {
	if _, err := st.table.current(); err != nil {
		return err
	}
	if st.table.view.scrollState != st {
		return errors.New("native Table source Scroll state changed")
	}
	if err := st.table.scrollPresentation.check(); err != nil {
		return err
	}
	s := scene{w: st.table.window}
	if err := st.table.view.retained(&s); err != nil {
		return err
	}
	return s.checkEdges(st.table.view.decorEdges)
}

func (st *nativeTableScrollState) effects(use func(*scene) error) error {
	d := st.table
	retired := errors.New("native Table Scroll projection retired")
	view := scene{w: d.window}
	view.nativeGuard = func() error {
		if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
			return err
		}
		if d.retired || d.released {
			return retired
		}
		return st.current()
	}
	err := use(&view)
	var retiredOnly func(error) bool
	retiredOnly = func(e error) bool {
		if e == nil || e == retired {
			return true
		}
		if many, ok := e.(interface{ Unwrap() []error }); ok {
			parts := many.Unwrap()
			if len(parts) == 0 {
				return false
			}
			for _, part := range parts {
				if !retiredOnly(part) {
					return false
				}
			}
			return true
		}
		if one, ok := e.(interface{ Unwrap() error }); ok {
			inner := one.Unwrap()
			return inner != nil && retiredOnly(inner)
		}
		return false
	}
	if errors.Is(view.err, retired) && retiredOnly(view.err) && retiredOnly(err) &&
		d.err == nil && d.window.guiFailure == nil && d.window.drawFailure == nil {
		return nil
	}
	return errors.Join(err, view.err)
}

func (st *nativeTableScrollState) validateProjection(p gfc.TableScrollPosition) error {
	if err := st.current(); err != nil {
		return err
	}
	return st.rows.ValidatePosition(p)
}

func (st *nativeTableScrollState) apply(p gfc.TableScrollPosition) error {
	if st.busy {
		return errors.New("reentrant native Table Scroll position operation")
	}
	if err := st.validateProjection(p); err != nil {
		return err
	}
	st.position, st.busy, st.pending = p, true, false
	defer func() { st.busy = false }()
	d, v := st.table, st.table.view
	err := st.effects(func(s *scene) error {
		if !s.checkNativeGuard() {
			return s.err
		}

		if v.gridRefresh != nil {
			v.gridRefresh(s, int(p.Offset))
		}
		if v.rowRefresh != nil {
			v.rowRefresh(s, int(p.Offset))
		}
		if s.err != nil {
			return s.err
		}
		s.set(s.objectByID(v.scrollID), "set_v_scroll", int(p.Offset))
		if s.err != nil {
			return s.err
		}
		actual := s.integer(s.objectByID(v.scrollID), "get_v_scroll")
		if s.err != nil {
			return s.err
		}
		if actual != int(p.Offset) {
			return errors.New("native viewport did not retain the source Table offset")
		}
		if !s.checkNativeGuard() {
			return s.err
		}
		return nil
	})
	if err != nil {
		d.fail(err)
		return err
	}
	if d.retired || d.released {
		return nil
	}
	return d.scrollPresentation.refresh(nil)
}

func (st *nativeTableScrollState) nativeValue(_ *scene, offset int) error {
	if st.busy {
		if offset != int(st.position.Offset) {
			return errors.New("native Table changed source offset during its publication")
		}
		return nil
	}
	if st.table.view.dirty || st.table.view.refreshing {
		st.pending = true
		return nil
	}
	if offset != int(st.position.Offset) {
		return errors.New("native Table received an offset without a source author command")
	}
	return nil
}

func (st *nativeTableScrollState) resize(g tableGeometry) error {
	v := st.table.view
	if g.rowHeight != v.geometry.rowHeight {
		return errors.New("native Table changed the retained row provider")
	}
	rows, err := v.scrollRows(g, st.profile.Uniform)
	if err != nil {
		return err
	}
	r, err := rows.Range()
	if err != nil {
		return err
	}
	offset := min(st.position.Offset, r.Maximum)
	p := st.position
	if offset != p.Offset {
		p, err = rows.AtOffset(offset)
		if err != nil {
			return err
		}
	}
	if err = rows.ValidatePosition(p); err != nil {
		return err
	}
	st.rows, st.position = rows, p
	st.table.scrollPresentation.rangeSync = true
	return nil
}

func (d *nativeTable) ScrollCommand(command uint32) error {
	if _, err := d.current(); err != nil {
		return err
	}
	st := d.view.scrollState
	if st == nil || d.view.dirty || d.view.refreshing || !d.scrollPresentation.ready {
		return errors.New("native Table source Scroll command requires its current settled layout")
	}
	out, err := st.rows.Command(st.position, command, st.profile.WheelRows)
	if err != nil {
		return err
	}
	r := d.scrollPresentation.rangeState
	if out.SyncRange {
		if err = r.SetValue(out.Position.Offset); err != nil {
			return err
		}
	}
	return st.publishRange(r, out.Position)
}

func (d *nativeTable) SetScrollPosition(raw int32) error {
	if _, err := d.current(); err != nil {
		return err
	}
	st := d.view.scrollState
	if st == nil || d.view.dirty || d.view.refreshing || !d.scrollPresentation.ready {
		return errors.New("native Table source Range requires its current settled layout")
	}
	p, err := st.rows.FromRange(st.position, raw)
	if err != nil {
		return err
	}
	r := d.scrollPresentation.rangeState
	if err = r.SetValue(raw); err != nil {
		return err
	}
	return st.publishRange(r, p)
}

func (st *nativeTableScrollState) publishRange(r gfc.ScrollRange, p gfc.TableScrollPosition) error {
	if st.busy {
		return errors.New("reentrant native Table Scroll position operation")
	}
	if err := st.validateProjection(p); err != nil {
		return err
	}
	b := st.table.scrollPresentation
	if b.refreshing || b.painting {
		return errors.New("source Scroll publication during passive projection is not admitted")
	}
	if r.Maximum != b.geometry.Maximum || r.Travel != b.geometry.Travel {
		return errors.New("source Scroll Range belongs to another geometry")
	}
	if err := r.SetValue(r.Value); err != nil {
		return err
	}
	b.rangeState = r
	return st.apply(p)
}

func (st *nativeTableScrollState) fromRange(r gfc.ScrollRange, raw int32) error {
	p, err := st.rows.FromRange(st.position, raw)
	if err != nil {
		return err
	}
	return st.publishRange(r, p)
}
