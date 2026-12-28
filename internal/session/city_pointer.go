//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "ground_input.h"
*/
import "C"

import "bonasusx5/internal/gamecore"

type delayedCityClick struct {
	x, y              int
	alt, shift, ctrl  bool
	started, interval uint32
}

func InterfaceFocused(p gamecore.Provider) (bool, error) {
	var f C.x5_failure
	var focused C.int
	err := nativePointerResult(p, C.x5_pointer_focus(p.Handle, p.Base, &focused, &f), &f)
	return focused != 0, err
}

func (s citySelection) selectGround(hit C.x5_pointer_hit, ctrl, alt bool) (bool, error) {
	if hit.center != nil {
		var f C.x5_failure
		rc := C.x5_pointer_select(s.p.Handle, s.p.Base, hit.center, truth(ctrl), truth(alt), &f)
		return true, nativePointerResult(s.p, rc, &f)
	}
	city, e := s.head()
	if e != nil || city.ptr == nil {
		return false, e
	}
	return true, s.clear()
}

func (s citySelection) screenPlot(op C.int, hit C.x5_pointer_hit, k GroundPointer) error {
	city := hit.city
	if op != C.X5_CITY_RALLY {
		head, e := s.head()
		if e != nil {
			return e
		}
		city = head.ptr
	}
	var f C.x5_failure
	rc := C.x5_pointer_city_plot(s.p.Handle, s.p.Base, op, city, hit.plot, truth(k.Alt), truth(k.Shift), truth(k.Ctrl), &f)
	return nativePointerResult(s.p, rc, &f)
}

func DispatchDelayedCityClick(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	cmd := h.pointer.pendingCity
	if cmd == nil || GameMilliseconds()-cmd.started < cmd.interval {
		return nil
	}
	h.pointer.pendingCity = nil
	if h.input == nil || h.pointer.mode != 0 || h.worldBuilder {
		return nil
	}
	sample := h.input.hover.Load()
	if sample == nil || sample.View.Scale <= 0 {
		return nil
	}
	var f C.x5_failure
	focused, e := InterfaceFocused(p)
	if e != nil {
		return e
	}
	if focused && !h.cityScreen {
		return nil
	}
	previous := h.keyProjection
	h.keyProjection = &sample.View
	defer func() { h.keyProjection = previous }()
	var hit C.x5_pointer_hit
	token := C.uintptr_t(activeClient.Load().token)
	if e := nativePointerResult(p, C.x5_pointer_pick(token, p.Handle, p.Base, C.int(cmd.x), C.int(cmd.y), 1, &hit, &f), &f); e != nil || hit.plot == nil {
		return e
	}

	_, e = (citySelection{p, h}).selectGround(hit, cmd.ctrl, cmd.alt)
	return e
}
