//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "engine.h"
#include "selection.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"runtime/cgo"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

//export x5_engine_selection_lifetime
func x5_engine_selection_lifetime(token C.uintptr_t, present C.int) C.int {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() {
		h.fail(errors.New("Engine selection lifetime outside its host thread"))
		return 0
	}
	if present != 0 {
		if h.enginePresent {
			h.fail(errors.New("duplicate physical Engine selection owner"))
			return 0
		}
		h.enginePresent = true
	} else {
		h.enginePresent = false

		h.engineSelection = unitSelectionList{}
	}
	return 1
}

func (h *services) unitSelectionBinding(key unitSelectionKey) (*entityBinding, error) {
	binding := h.entities.byHolder[key.holder]
	if binding == nil || binding.Kind != UnitEntity || binding.Serial != key.serial || h.entities.bySDK[binding.sdk] != key.holder {
		return nil, errors.New("Engine selection lost its physical Entity allocation")
	}
	return binding, nil
}

func (h *services) unitSelectionKey(p gamecore.Provider, unit unsafe.Pointer) (unitSelectionKey, error) {
	if unit == nil {
		return unitSelectionKey{}, errors.New("Engine selection references a missing SDK Unit")
	}
	value, err := nativeSelection(p, h.group, C.X5_N_ENTITY, unit, 0)
	if err != nil {
		return unitSelectionKey{}, err
	}
	return h.presentedUnitKey(uintptr(unit), value.ptr)
}
func (h *services) presentedUnitKey(unit uintptr, holder unsafe.Pointer) (unitSelectionKey, error) {
	binding := h.entities.byHolder[holder]
	if binding == nil || binding.Kind != UnitEntity || h.entities.bySDK[binding.sdk] != holder {
		return unitSelectionKey{}, errors.New("Engine selection references an unbound SDK Unit")
	}
	if binding.sdk != unit {
		if h.entities.bySDK[unit] != nil || binding.UnitBody != nil {
			return unitSelectionKey{}, errors.New("Engine selection reached the Entity of another SDK Unit")
		}
		binding.unitShared = true
	}
	return unitSelectionKey{holder: holder, serial: binding.Serial}, nil
}
func (h *services) readUnitSelected(key unitSelectionKey) (bool, error) {
	binding, err := h.unitSelectionBinding(key)
	if err != nil {
		return false, err
	}
	return binding.unitFields.Flags&0x80 != 0, nil
}
func (h *services) unitParentQueries(p gamecore.Provider, binding *entityBinding) (unitSubQueries, error) {
	q := h.unitFrameQueries(p, binding, nil)
	if q.body == nil {
		id, err := unitSDKIdentity(p, binding.sdk)
		if err != nil {
			return q, err
		}
		q.unit = &id
	}
	return q, q.check()
}
func (h *services) setUnitSelected(p gamecore.Provider, key unitSelectionKey, value bool) error {
	binding, err := h.unitSelectionBinding(key)
	if err != nil {
		return err
	}

	if (binding.unitFields.Flags&0x80 != 0) == value {
		return nil
	}

	if binding.unitShared {
		unitSelectedLeaf(&binding.unitFields, value)
		binding.Selected = value
		return nil
	}
	q, err := h.unitParentQueries(p, binding)
	if err != nil {
		return err
	}
	defer func() { binding.Selected = binding.unitFields.Flags&0x80 != 0 }()
	err = unitSetSelected(&binding.unitFields, value,
		func() error { return h.advanceUnitParent(binding, q, 0) },
		func(mission int32) error { return h.notifyCurrentUnit(q, mission) },
		func(selected bool) error {
			current, e := q.currentPlot()
			if e != nil {
				return e
			}
			if current.plot != 0 {

				current, e = q.currentPlot()
				if e != nil {
					return e
				}
				pointer, e := current.currentFlag()
				if e != nil {
					return e
				}
				if pointer != nil {
					current, e = q.currentPlot()
					if e != nil {
						return e
					}
					pointer, e = current.currentFlag()
					if e != nil {
						return e
					}
					if e = q.check(); e != nil {
						return e
					}
					record := h.plots.handles[pointer]
					if record == nil || record.flag == nil || record.flag.pooled {
						return errors.New("Unit selection reached a Flag without its physical owner")
					}
					flag := record.flag

					if flag.current == nil {
						return errors.New("Flag selection lost its physical model")
					}
					flag.current.Selected(selected)
					if flag.state.Selected != selected {
						flag.state.Selected = selected
						h.entities.visualRevision++
					}
				}
			}
			return q.check()
		})
	if err != nil {

		return errors.Join(err, h.unitPartial(binding, nil, err))
	}
	return nil
}
func (h *services) insertEngineUnit(p gamecore.Provider, key unitSelectionKey) error {
	_, err := h.insertEngineSelection(p, key)
	return err
}
func (h *services) removeEngineUnit(p gamecore.Provider, key unitSelectionKey) error {
	_, err := h.removeEngineSelection(p, key, false)
	return err
}
func (h *services) clearEngineUnits(p gamecore.Provider) error {
	if !h.enginePresent && h.engineSelection.entries.Len() != 0 {
		return errors.New("Unit selection outlived its Engine")
	}
	return h.engineSelection.clear(func(k unitSelectionKey, value bool) error {
		return h.setEngineSelected(p, k, value, false)
	})
}

func (h *services) retireUnitSelection(p gamecore.Provider, binding *entityBinding, base bool) error {
	err := unitRetireSelection(&binding.unitFields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(binding)
		binding.unitTimeOrdinal = 0
		return h.removeUnitSpatial(binding.unitSpatialOwner, binding.unitSpatial, &binding.unitFields)
	}, func() error {
		key := unitSelectionKey{holder: h.entities.bySDK[binding.sdk], serial: binding.Serial}
		_, err := h.removeEngineSelection(p, key, base)
		return err
	}, func() error {
		if binding.UnitBody == nil || binding.UnitBody.runtime == nil {
			return nil
		}
		runtime := binding.UnitBody.runtime
		return detachUnitSpatialRoot(runtime.tree, runtime.parentRoot)
	})
	if err == nil && binding.unitFields.Descriptor == nil {
		binding.unitSpatial, binding.unitSpatialOwner = nil, nil
	}
	return err
}
