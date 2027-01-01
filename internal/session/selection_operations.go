//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "selection.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

func (h *services) rememberSelectedUnit(p gamecore.Provider, unit unsafe.Pointer) error {
	if unit == nil {
		h.lastSelected = nil
		return nil
	}
	v, err := nativeSelection(p, h.group, C.X5_N_UNIT_ID, unit, 0)
	if err != nil {
		return err
	}
	h.lastSelected = &selectedObject{int32(v.identity.owner), int32(v.identity.id)}
	return nil
}
func (h *services) selectionDelta(p gamecore.Provider) (C.int32_t, error) {
	defense, err := nativeSelection(p, h.group, C.X5_N_DEFENSE, nil, 0)
	if err != nil {
		return 0, err
	}
	found, err := nativeSelection(p, h.group, C.X5_N_FOUND, nil, 0)
	return defense.value | found.value<<1, err
}
func (h *services) selectionDirty(p gamecore.Provider, mask C.int) error {
	if mask&1 != 0 {
		if err := h.changeGoto(p, nil); err != nil {
			return err
		}

		if _, err := nativeSelection(p, h.group, C.X5_N_RESET_PATH, nil, 0); err != nil {
			return err
		}
		v, err := nativeSelection(p, h.group, C.X5_N_ORIGINAL, nil, 0)
		if err != nil {
			return err
		}
		h.originalPlot, h.originalIndex = v.ptr, int32(v.value)
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		return errors.New("selection dirty lost its active SDK owner")
	}
	C.x5_selection_dirty(C.uintptr_t(client.token), mask)
	return Check(p)
}
func (h *services) selectionApplyDelta(p gamecore.Provider, before C.int32_t) error {
	defense, err := nativeSelection(p, h.group, C.X5_N_DEFENSE, nil, 0)
	if err != nil {
		return err
	}
	if (before^defense.value)&1 != 0 {
		if err = h.selectionDirty(p, 2); err != nil {
			return err
		}
	}

	found, err := nativeSelection(p, h.group, C.X5_N_FOUND, nil, 0)
	if err != nil {
		return err
	}
	if (before^(found.value<<1))&2 != 0 {
		if _, err = nativeSelection(p, h.group, C.X5_N_UPDATE_SYMBOLS, nil, 0); err != nil {
			return err
		}
		if err = h.selectionDirty(p, 4); err != nil {
			return err
		}
		return h.updateFoundingBorder(p)
	}
	return nil
}

func (h *services) clearSelectionUnits(p gamecore.Provider, update bool) error {
	var before C.int32_t
	var err error
	if update {
		before, err = h.selectionDelta(p)
		if err != nil {
			return err
		}
	}
	head, err := nativeSelection(p, h.group, C.X5_N_AT, nil, 0)
	if err != nil {
		return err
	}
	if err = h.rememberSelectedUnit(p, head.ptr); err != nil {
		return err
	}
	if _, err = nativeSelection(p, h.group, C.X5_N_CLEAR, nil, 0); err != nil {
		return err
	}
	if err = h.clearEngineUnits(p); err != nil {
		return err
	}
	if err = h.syncSelection(p); err != nil {
		return err
	}
	if err = h.setMode(p, 0); err != nil {
		return err
	}
	if err = h.selectionDirty(p, 1); err != nil {
		return err
	}
	if update {
		return h.selectionApplyDelta(p, before)
	}
	return nil
}

func (h *services) removeSelectionUnit(p gamecore.Provider, unit unsafe.Pointer) (bool, error) {
	if unit == nil {
		return false, nil
	}
	node, err := nativeSelection(p, h.group, C.X5_N_FIND_NODE, unit, 0)
	if err != nil || node.ptr == nil {
		return false, err
	}
	key, err := h.unitSelectionKey(p, unit)
	if err != nil {
		return false, err
	}
	before, err := h.selectionDelta(p)
	if err != nil {
		return false, err
	}
	if _, err = h.unitSelectionBinding(key); err != nil {
		return false, err
	}
	if _, err = nativeSelection(p, h.group, C.X5_N_DELETE_NODE, node.ptr, 0); err != nil {
		return false, err
	}
	if err = h.removeEngineUnit(p, key); err != nil {
		return false, err
	}
	if err = h.syncSelection(p); err != nil {
		return false, err
	}
	if err = h.setMode(p, 0); err != nil {
		return false, err
	}
	if err = h.selectionDirty(p, 1); err != nil {
		return false, err
	}
	if err = h.selectionApplyDelta(p, before); err != nil {
		return false, err
	}
	return true, nil
}
