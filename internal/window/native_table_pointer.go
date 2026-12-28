//go:build libgodot && linux && amd64 && cgo

package window

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc"
)

func (f *nativeTableFocus) enter() error {
	d := f.table
	if err := errors.Join(d.err, d.window.guiFailure, d.window.drawFailure); err != nil {
		return err
	}
	if d.retired || d.released {
		return nil
	}
	if d.view == nil {
		return errors.New("native Table Enter lost its view")
	}
	ctx, err := d.window.controlEnterContext(d.view.root, d.rootID)
	if err != nil {
		return err
	}
	if !ctx.Available || ctx.Receiver != d.rootID {
		return errors.New("native Table Enter has no matching synchronous provider payload")
	}
	return f.motion(ctx.Local.X, ctx.Local.Y)
}

func (f *nativeTableFocus) pointCell(point [2]int32) (gfc.TablePosition, error) {
	v := f.table.view
	row, err := v.scrollState.rows.PointRow(v.scrollState.position, point[1])
	if err != nil {
		return gfc.TablePosition{}, err
	}
	column := int32(0)
	if int64(point[0]) >= int64(v.geometry.width) {
		column = -1
	}
	return gfc.TablePosition{Column: column, Row: row}, nil
}

func (f *nativeTableFocus) motionCell(point [2]int32) (gfc.TablePosition, error) {
	g := f.table.view.geometry
	if point[0] < 0 || point[1] < 0 || int64(point[0]) >= int64(g.available) || int64(point[1]) >= int64(g.pageHeight) {
		return gfc.TablePosition{Column: -1, Row: -1}, nil
	}
	return f.pointCell(point)
}

func (f *nativeTableFocus) pointFlags(raw gfc.TablePosition) (uint32, error) {
	pos, valid, err := f.Normalize(raw)
	if err != nil || !valid {
		return 0, err
	}
	return f.query(12, pos)
}

func (f *nativeTableFocus) pointerProfile(cellFlags uint32) error {
	if f.localFlags&0x10003000 != 0 || f.flags&0x10000 != 0 || cellFlags&0x6000 != 0 {
		return errors.New("native Table pointer reentered an unbound hover/resize profile")
	}
	return nil
}

func (f *nativeTableFocus) motion(x, y float32) error {
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	px, py, err := scrollPoint(0, x, y)
	if err != nil {
		return err
	}
	v := f.table.view

	cx, cy := int64(px)-int64(v.geometry.viewport.X), int64(py)-int64(v.geometry.viewport.Y)
	if cx < math.MinInt32 || cx > math.MaxInt32 || cy < math.MinInt32 || cy > math.MaxInt32 {
		return errors.New("native Table client point exceeds signed source coordinates")
	}
	old, err := f.motionCell(f.point)
	if err != nil {
		return err
	}
	f.point = [2]int32{int32(cx), int32(cy)}
	next, err := f.motionCell(f.point)
	if err != nil {
		return err
	}
	oldFlags, err := f.pointFlags(old)
	if err != nil {
		return err
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	newFlags, err := f.pointFlags(next)
	if err != nil {
		return err
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if err = f.pointerProfile(oldFlags | newFlags); err != nil {
		return err
	}

	if old == next {
		return nil
	}
	if oldFlags&0x1000 != 0 {
		if err = f.redrawCell(old); err != nil {
			return err
		}
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if newFlags&0x1000 != 0 {
		if err = f.redrawCell(next); err != nil {
			return err
		}
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if (oldFlags|newFlags)&0x1000 != 0 {
		return f.presentPointer()
	}
	return nil
}

func (f *nativeTableFocus) leave() error {
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	old, err := f.pointCell(f.point)
	if err != nil {
		return err
	}
	flags, err := f.pointFlags(old)
	if err != nil {
		return err
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if flags&0x1000 != 0 {
		f.point = [2]int32{-1, -1}
		if err = f.redrawCell(old); err != nil {
			return err
		}
		if live, err := f.Alive(); err != nil || !live {
			return err
		}
		if err = f.presentPointer(); err != nil {
			return err
		}
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}

	return f.table.view.scrollState.effects(f.verifyDefaultCursor)
}

func (f *nativeTableFocus) verifyDefaultCursor(s *scene) error {
	if f.cursorDefault != "GFC_Draw_Cursor_Arrow" {
		return errors.New("native Table cursor resource is outside the unchanged Arrow profile")
	}
	root := s.objectByID(f.table.rootID)
	shape := s.integer(root, "get_default_cursor_shape")
	if s.err != nil {
		return s.err
	}
	if shape != 0 {
		return errors.New("native Table default cursor changed outside its source owner")
	}
	return nil
}

func (f *nativeTableFocus) presentPointer() error {
	d := f.table
	return d.view.scrollState.effects(func(s *scene) error {
		s.set(s.objectByID(d.rootID), "queue_redraw")
		return s.err
	})
}

func (f *nativeTableFocus) RedrawCachedPoint() error {
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	pos, err := f.pointCell(f.point)
	if err != nil {
		return err
	}
	flags, err := f.pointFlags(pos)
	if err != nil {
		return err
	}
	if live, err := f.Alive(); err != nil || !live {
		return err
	}
	if flags&0x1000 != 0 {
		return f.redrawCell(pos)
	}
	return nil
}
