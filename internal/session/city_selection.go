//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_selection.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type citySelection struct {
	p    gamecore.Provider
	host *services
}

func (s citySelection) sdk(op C.int, ref C.x5_city_ref, flag bool) (C.x5_city_ref, error) {
	var fail C.x5_failure
	rc := C.x5_city_sdk_v1(s.p.Handle, s.p.Base, op, &ref, truth(flag), &fail)
	return ref, nativePointerResult(s.p, rc, &fail)
}
func (s citySelection) resolve(id selectedObject) (C.x5_city_ref, error) {
	return s.sdk(C.X5_CS_LOOKUP, C.x5_city_ref{owner: C.int32_t(id.owner), id: C.int32_t(id.id)}, false)
}
func (s citySelection) head() (C.x5_city_ref, error) {
	node := s.host.selectedCities.head()
	if node == nil {
		return C.x5_city_ref{}, nil
	}
	return s.resolve(cityNodeID(node))
}

func (s citySelection) query(name string, id selectedObject) (int32, int32, error) {
	switch name {
	case "clearSelectedCities":
		return 0, 0, s.clear()
	case "isOneCitySelected":
		return int32(truth(s.host.selectedCities.len() == 1)), 0, nil
	case "isCitySelected":
		return int32(truth(s.host.selectedCities.find(id) != nil)), 0, nil
	case "getHeadSelectedCity", "isCitySelection":
		ref, e := s.head()
		if name == "isCitySelection" {
			return int32(truth(ref.ptr != nil)), 0, e
		}
		if e != nil || ref.ptr == nil {
			return -1, -1, e
		}
		return int32(ref.owner), int32(ref.id), nil
	}
	ref, e := s.resolve(id)
	if e != nil {
		return 0, 0, e
	}
	if ref.ptr == nil && id != (selectedObject{-1, -1}) {
		return 0, 0, errors.New("retired city in Python selection")
	}
	if name == "addSelectedCity" {
		return 0, 0, s.change(C.X5_CITY_APPEND, ref.ptr, false)
	}
	return 0, 0, s.change(C.X5_CITY_OPEN, ref.ptr, name == "selectCityTestProduction")
}

func (s citySelection) markSelection() error {
	list := &s.host.selectedCities
	for node := list.head(); node != nil; node = list.next(node) {
		ref, e := s.resolve(cityNodeID(node))
		if e != nil {
			return e
		}
		if ref.ptr != nil {
			if _, e = s.sdk(C.X5_CS_MARK, ref, true); e != nil {
				return e
			}
		}
	}
	return nil
}

func (s citySelection) dirtyList() {
	for _, bit := range [...]int32{6, 7, 8, 18, 24, 27, 9, 12} {
		s.host.setDirty(bit, true)
	}
}
func (s citySelection) refresh(old C.x5_city_ref) error {
	h := s.host
	h.publishEventMessages()

	if h.input != nil {
		if hover := h.input.hover.Load(); hover != nil && hover.Widget != nil {
			h.retiredCityHelpFrame = hover.Widget.Frame
			h.helpSeen = helpObservation{}
		}
	}
	next, e := s.head()
	if e != nil {
		return e
	}
	if old.ptr != nil {
		if _, e = s.sdk(C.X5_CS_UPDATE, old, h.testCityProduction); e != nil {
			return e
		}
	}
	s.dirtyList()
	for _, bit := range [...]int32{4, 1, 5, 6, 9, 10, 13, 16, 14, 21, 23} {
		h.setDirty(bit, true)
	}
	if _, e = s.sdk(C.X5_CS_SYMBOLS, C.x5_city_ref{}, false); e != nil {
		return e
	}
	if next.ptr != nil {
		if h.plotColumn != 0 {
			h.plotColumn = 0
			h.dirtyPlotList()
		}
		if e = h.setMode(s.p, 0); e != nil {
			return e
		}
		if _, e = s.sdk(C.X5_CS_UPDATE, next, false); e != nil {
			return e
		}
	}
	_, e = s.sdk(C.X5_CS_LOOK, C.x5_city_ref{}, false)
	return e
}
func (s citySelection) clear() error {
	old, e := s.head()
	if e != nil || old.ptr == nil {
		return e
	}
	if e = s.markSelection(); e != nil {
		return e
	}
	h := s.host
	h.selectedCities.clear()
	if h.cityScreen {
		h.cityScreen = false
		if e = s.refresh(old); e != nil {
			return e
		}
	} else {
		s.dirtyList()
	}
	h.testCityProduction = false
	return nil
}

func (s citySelection) lookAt(add bool) error {
	view, ok := s.host.viewport.Read()
	if !ok || !view.HasTarget {
		return nil
	}
	var next C.x5_city_ref
	var fail C.x5_failure
	rc := C.x5_city_look_at_v1(s.p.Handle, s.p.Base,
		C.float(view.TargetXY[0]), C.float(view.TargetXY[1]), &next, &fail)
	if err := nativePointerResult(s.p, rc, &fail); err != nil {
		return err
	}
	return s.selectTarget(next.ptr, add)
}

func (s citySelection) selectTarget(target unsafe.Pointer, add bool) error {
	if target == nil {
		return nil
	}
	if add {
		if err := s.clear(); err != nil {
			return err
		}
		return s.change(C.X5_CITY_APPEND, target, false)
	}
	return s.change(C.X5_CITY_OPEN, target, false)
}

func (s citySelection) change(op C.int, ptr unsafe.Pointer, option bool) error {
	if op == C.X5_CITY_LOOK_AT {
		return s.lookAt(option)
	}
	if op == C.X5_CITY_CLEAR {
		return s.clear()
	}
	next := C.x5_city_ref{ptr: ptr}
	var e error
	if ptr != nil {
		next, e = s.sdk(C.X5_CS_IDENTIFY, next, false)
		if e != nil {
			return e
		}
	}
	id := selectedObject{int32(next.owner), int32(next.id)}
	h := s.host
	screen := h.cityScreen
	switch op {
	case C.X5_CITY_OPEN:
		old, e := s.head()
		if e != nil {
			return e
		}
		if old.ptr == ptr && (ptr == nil || screen) {
			return nil
		}
		if e = s.markSelection(); e != nil {
			return e
		}
		h.selectedCities.clear()
		if ptr != nil {
			if err := h.selectedCities.append(id); err != nil {
				return err
			}
			h.setCityTab(0)
		}
		h.cityScreen = ptr != nil
		if e = s.refresh(old); e != nil {
			return e
		}
		if option {
			h.testCityProduction = true
		}
	case C.X5_CITY_APPEND:
		if ptr == nil {
			return errors.New("addSelectedCity requires a live SDK city")
		}
		if screen {
			if e = s.clear(); e != nil {
				return e
			}
		}
		var existing unsafe.Pointer
		if option {
			existing = h.selectedCities.find(id)
		}
		if existing == nil {
			if err := h.selectedCities.append(id); err != nil {
				return err
			}
		} else {
			h.selectedCities.remove(existing)
		}
		if _, e = s.sdk(C.X5_CS_MARK, next, true); e != nil {
			return e
		}
		s.dirtyList()
	default:
		return errors.New("unknown city selection request")
	}
	return nil
}

//export x5_change_city
func x5_change_city(token C.uintptr_t, op C.int, ptr unsafe.Pointer, flag C.int) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		h.fail(errors.New("city selection outside the active SDK owner"))
		return
	}
	if e := (citySelection{client.provider, h}).change(op, ptr, flag != 0); e != nil {
		h.fail(e)
	}
}
