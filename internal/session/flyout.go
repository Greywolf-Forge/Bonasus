//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "flyout.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type flyoutState struct {
	data unsafe.Pointer
	view *gfc.Flyout
	last uint64
}

func (m *flyoutState) close() {
	if m.data != nil {
		C.x5_flyout_drop(m.data)
	}
	m.data, m.view = nil, nil
}

func (m *flyoutState) open(p gamecore.Provider, plot unsafe.Pointer, x, y int) (*gfc.Flyout, error) {
	m.close()
	var data unsafe.Pointer
	var count C.size_t
	var f C.x5_failure
	rc := C.x5_flyout_open_v1(p.Handle, p.Base, plot, &data, &count, &f)
	defer func() {
		if data != nil {
			C.x5_flyout_drop(data)
		}
	}()
	if err := nativePointerResult(p, rc, &f); err != nil {
		return nil, err
	}
	if count == 0 {
		return nil, nil
	}
	if uint64(count) > math.MaxInt || m.last == math.MaxUint64 {
		return nil, errors.New("flyout exceeds host representation")
	}
	view := &gfc.Flyout{Serial: m.last + 1, X: x, Y: y, Rows: make([]gfc.FlyoutRow, int(count))}
	for i := range view.Rows {
		var r C.x5_flyout_row
		if C.x5_flyout_row_v1(data, C.size_t(i), &r) == 0 {
			return nil, errors.New("SDK flyout vector changed during publication")
		}
		text, e := wideText(r.text, r.length)
		if e != nil {
			return nil, e
		}
		row := gfc.FlyoutRow{Text: text}
		if r.marker != 0 {
			row.Kind = gfc.FlyoutBegin
			if text == "" {
				row.Kind = gfc.FlyoutEnd
			}
		}
		view.Rows[i] = row
	}
	m.data, m.view, m.last = data, view, view.Serial
	data = nil
	return view, nil
}

func CurrentFlyout(p gamecore.Provider) (*gfc.Flyout, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	return h.pointer.flyout.view, nil
}

func ReplyFlyout(p gamecore.Provider, r gfc.FlyoutReply) (bool, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return false, e
	}
	m := &h.pointer.flyout
	if m.view == nil || r.Serial != m.view.Serial {
		return false, nil
	}
	if r.Dismiss {
		m.close()
		return false, nil
	}
	if r.Ordinal < 0 || r.Ordinal >= len(m.view.Rows) || m.view.Rows[r.Ordinal].Kind != gfc.FlyoutAction {
		return false, errors.New("selected flyout ordinal is not an action")
	}
	defer m.close()
	var f C.x5_failure
	rc := C.x5_flyout_apply_v1(p.Handle, p.Base, m.data, C.size_t(r.Ordinal), &f)
	if e = nativePointerResult(p, rc, &f); e != nil {
		return false, e
	}
	e = h.finishInput(p)
	return e == nil, e
}
