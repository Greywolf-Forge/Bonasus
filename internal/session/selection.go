//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "selection.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/platform"
	"errors"
	"unsafe"
)

type selectionState struct {
	enginePresent                  bool
	engineSelection                unitSelectionList
	cityScreen, testCityProduction bool
	cachedPlotUnits                []selectedObject
	plotLayoutReady                bool
	originalPlot                   unsafe.Pointer
	originalIndex                  int32
	plotColumn, plotButtons        int32
	group                          unsafe.Pointer
	selectionProvider              gamecore.Provider
	changing                       bool
	lastSelected                   *selectedObject
	previousDelta                  C.int32_t
	selectedHolders                []unsafe.Pointer
}

func nativeSelectionCall(p gamecore.Provider, group unsafe.Pointer, op C.int, arg unsafe.Pointer, extra C.int) (v C.x5_sel_result, e error) {
	var f C.x5_failure
	if C.x5_native_selection_v1(p.Handle, p.Base, group, op, arg, extra, &v, &f) == 0 {
		e = errors.New(C.GoString(&f.text[0]))
	}
	return
}

func nativeSelection(p gamecore.Provider, group unsafe.Pointer, op C.int, arg unsafe.Pointer, extra C.int) (v C.x5_sel_result, e error) {
	v, e = nativeSelectionCall(p, group, op, arg, extra)
	if e == nil {
		e = Check(p)
	}
	return
}

func (h *services) constructSelection(p gamecore.Provider) error {
	if h == nil || h.tid != platform.ThreadID() || p.Handle == nil || p.Base == nil ||
		activeClient.Load() != nil || h.opened || h.closed {
		return errors.New("selection constructor outside its cold SDK owner")
	}
	if h.group != nil {
		return errors.New("interface selection list already initialized")
	}
	if h.err != nil {
		return h.err
	}
	value, err := nativeSelectionCall(p, nil, C.X5_N_CREATE, nil, 0)

	h.group = value.ptr
	if h.group != nil {
		h.selectionProvider = p
	}
	if err != nil {
		return err
	}
	if h.err != nil {
		return h.err
	}
	if h.group == nil {
		return errors.New("interface selection constructor returned no owner")
	}
	return nil
}

func (h *services) adoptSelection(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	if activeClient.Load().host != h || h.group == nil || h.selectionProvider != p {
		return errors.New("active interface lost its constructed selection owner")
	}
	return nil
}

func (h *services) resetSelectionGroup(p gamecore.Provider) error {
	if h == nil || h.tid != platform.ThreadID() || h.group == nil || h.selectionProvider != p {
		return errors.New("interface reset lost its existing SDK selection owner")
	}
	if client := activeClient.Load(); client != nil {
		if client.host != h {
			return errors.New("interface reset belongs to another Host")
		}
		if err := Check(p); err != nil {
			return err
		}
	} else if h.opened || h.closed {
		return errors.New("interface reset outside its constructor or active client")
	} else if h.err != nil {
		return h.err
	}
	if _, err := nativeSelectionCall(p, h.group, C.X5_N_RESET, nil, 0); err != nil {
		return err
	}
	if h.err != nil {
		return h.err
	}
	h.selected, h.selectedHolders = nil, nil
	return nil
}

func (h *services) closeUnpublishedSelection(p gamecore.Provider) error {
	if h.group == nil {
		return nil
	}
	if h.tid != platform.ThreadID() || activeClient.Load() != nil || h.selectionProvider != p {
		return errors.New("cold selection terminal outside its SDK owner")
	}
	if _, err := nativeSelectionCall(p, h.group, C.X5_N_DESTROY, nil, 0); err != nil {
		return err
	}
	h.group = nil

	h.score.stamps = nil
	h.selectionProvider = gamecore.Provider{}
	h.selected, h.selectedHolders = nil, nil
	return h.err
}

func (h *services) closeSelection(p gamecore.Provider) error {
	h.selectedCities.close()
	h.pointer.flyout.close()
	if h.group == nil {
		if h.engineSelection.entries.Len() != 0 {
			return errors.New("Engine selection retained members without its interface list")
		}
		h.lastSelected = nil
		return nil
	}
	if err := h.clearSelectionUnits(p, false); err != nil {
		return err
	}
	if _, err := nativeSelection(p, h.group, C.X5_N_DESTROY, nil, 0); err != nil {
		return err
	}
	h.group, h.originalPlot = nil, nil

	h.score.stamps = nil
	h.selectionProvider = gamecore.Provider{}
	h.lastSelected, h.selected, h.selectedHolders = nil, nil, nil
	return nil
}

func (h *services) syncSelection(p gamecore.Provider) error {
	v, e := nativeSelection(p, h.group, C.X5_N_READ, nil, 0)
	if e != nil {
		return e
	}
	defer C.free(unsafe.Pointer(v.units))
	ids := make([]selectedObject, 0, int(v.count))
	holders := make([]unsafe.Pointer, 0, int(v.count))
	for _, u := range unsafe.Slice(v.units, int(v.count)) {
		holder := u.entity
		if b := h.entities.byHolder[holder]; b == nil || b.Kind != UnitEntity {
			return errors.New("unregistered SDK unit in the selection group")
		}
		ids = append(ids, selectedObject{int32(u.owner), int32(u.id)})
		holders = append(holders, holder)
	}

	h.selected = ids
	h.selectedHolders = holders
	return nil
}

//export x5_has_selected_city
func x5_has_selected_city(token C.uintptr_t, owner, id C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	return truth(h.selectedCities.find(selectedObject{int32(owner), int32(id)}) != nil)
}

//export x5_selection_call
func x5_selection_call(token C.uintptr_t, op C.int, arg unsafe.Pointer, flags C.int) C.uintptr_t {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		return 0
	}
	p := client.provider
	if err := Check(p); err != nil {
		h.fail(err)
		return 0
	}
	invoke := func(op C.int, arg unsafe.Pointer, extra C.int) C.x5_sel_result {
		if h.err != nil {
			return C.x5_sel_result{}
		}
		value, err := nativeSelection(p, h.group, op, arg, extra)
		if err != nil {
			h.fail(err)
		}
		return value
	}
	failed := func(err error) bool {
		if err != nil {
			h.fail(err)
			return true
		}
		return false
	}
	switch op {
	case C.X5_S_LAST_GET:
		if h.lastSelected == nil {
			return 0
		}
		id := C.x5_sel_id{owner: C.int32_t(h.lastSelected.owner), id: C.int32_t(h.lastSelected.id)}
		return C.uintptr_t(uintptr(invoke(C.X5_N_RESOLVE_ID, unsafe.Pointer(&id), 0).ptr))
	case C.X5_S_LAST_SET:
		failed(h.rememberSelectedUnit(p, arg))
		return 0
	}
	if h.group == nil {
		h.fail(errors.New("interface selection callback lacks its live list"))
		return 0
	}
	switch op {
	case C.X5_S_LIST:
		return C.uintptr_t(uintptr(h.group))
	case C.X5_S_HEAD:
		return C.uintptr_t(uintptr(invoke(C.X5_N_HEAD, nil, 0).ptr))
	case C.X5_S_NEXT:
		return C.uintptr_t(uintptr(invoke(C.X5_N_NEXT, arg, 0).ptr))
	case C.X5_S_AT:
		return C.uintptr_t(uintptr(invoke(C.X5_N_AT, nil, flags).ptr))
	case C.X5_S_FOUND:
		return C.uintptr_t(invoke(C.X5_N_FOUND, nil, 0).value)
	case C.X5_S_MIRRORS:
		return C.uintptr_t(invoke(C.X5_N_MIRRORS, nil, 0).value)
	case C.X5_S_SELECT:
		if arg != nil {
			invoke(C.X5_N_SELECT, arg, flags)
		}
	case C.X5_S_PRE:
		if h.changing {
			h.fail(errors.New("nested selectionListPreChange"))
			return 0
		}
		before, err := h.selectionDelta(p)
		if failed(err) {
			return 0
		}
		h.previousDelta, h.changing = before, true
	case C.X5_S_POST:
		if !h.changing {
			h.fail(errors.New("selectionListPostChange without open change"))
			return 0
		}
		invoke(C.X5_N_NOTIFY, nil, 0)
		if h.err != nil {
			return 0
		}
		h.changing = false
		failed(h.selectionApplyDelta(p, h.previousDelta))
	case C.X5_S_DIRTY:
		failed(h.selectionDirty(p, 1))
	case C.X5_S_CLEAR:
		failed(h.clearSelectionUnits(p, true))
	case C.X5_S_REMOVE:
		removed, err := h.removeSelectionUnit(p, arg)
		if failed(err) {
			return 0
		}
		return C.uintptr_t(truth(removed))
	case C.X5_S_INSERT:
		key, err := h.unitSelectionKey(p, arg)
		if failed(err) {
			return 0
		}
		if invoke(C.X5_N_BUSY, arg, 0).value != 0 || h.err != nil {
			return 0
		}
		minimal := flags & C.X5_SF_MINIMAL
		var before C.int32_t
		if minimal == 0 {
			before, err = h.selectionDelta(p)
			if failed(err) {
				return 0
			}
		}
		if flags&C.X5_SF_CLEAR != 0 && failed(h.clearSelectionUnits(p, false)) {
			return 0
		}
		if _, err = h.unitSelectionBinding(key); failed(err) {
			return 0
		}
		removed, err := h.removeSelectionUnit(p, arg)
		if failed(err) {
			return 0
		}
		if removed && flags&C.X5_SF_TOGGLE != 0 {
			return 0
		}
		if _, err = h.unitSelectionBinding(key); failed(err) {
			return 0
		}
		added := invoke(C.X5_N_ADD, arg, minimal).value != 0
		if h.err != nil || !added {
			return 0
		}

		key, err = h.unitSelectionKey(p, arg)
		if failed(err) || failed(h.insertEngineUnit(p, key)) {
			return 0
		}
		if failed(h.syncSelection(p)) {
			return 0
		}
		if failed(h.setMode(p, 0)) {
			return 0
		}
		if failed(h.selectionDirty(p, 1)) {
			return 0
		}
		if len(h.selected) == 1 && failed(h.verifyPlotColumn(p)) {
			return 0
		}
		if minimal == 0 && failed(h.selectionApplyDelta(p, before)) {
			return 0
		}
		if flags&C.X5_SF_GROUP != 0 {
			invoke(C.X5_N_JOIN_GROUP, arg, 0)
			if h.err != nil {
				return 0
			}
		}
		if flags&C.X5_SF_SOUND != 0 && len(h.selected) == 1 {
			id := invoke(C.X5_N_SOUND_ID, arg, 0).value
			if h.err != nil {
				return 0
			}
			if id != -1 && h.beginGeneralSound() {
				binding, err := h.unitSelectionBinding(key)
				if failed(err) {
					return 0
				}
				if binding.UnitBody != nil && binding.unitParent.placed {
					if failed(h.submitGeneralSound(h.tags.NumberedPlay(2, int32(id), binding.unitParent.point))) {
						return 0
					}
				}
			}
		}
		invoke(C.X5_N_EVENT, arg, 0)
	default:
		h.fail(errors.New("unknown interface selection callback"))
	}
	return 0
}

//export x5_original_plot
func x5_original_plot(token C.uintptr_t, index *C.int) unsafe.Pointer {
	h := mapOwner(token)
	if index != nil {
		*index = -1
	}
	if h == nil || h.originalPlot == nil {
		return nil
	}
	if index != nil {
		*index = C.int(h.originalIndex)
	}
	return h.originalPlot
}
