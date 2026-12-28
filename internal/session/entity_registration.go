//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "entities.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (runtime *unitBodyRuntime) registerParentEntity(mask uint32, defaultSize func() (float32, error)) error {
	if runtime == nil || runtime.host == nil || runtime.binding == nil ||
		runtime.parent != &runtime.binding.unitFields || runtime.tree == nil ||
		runtime.parentRoot < 0 || runtime.parentOwner.Borrow().IsNull() {
		return errors.New("Parent registration lost its physical Entity/root owner")
	}
	binding, h := runtime.binding, runtime.host
	entry, err := newEntitySpatialDescriptor(binding, runtime.parent)
	if err != nil {
		return err
	}
	binding.unitSpatialHost, binding.unitSpatial = h, entry
	if err = initializeEntitySpatialDescriptor(runtime.tree, runtime.parentRoot, nil, runtime.parent, defaultSize); err != nil {
		return err
	}
	binding.unitTimeOrdinal, binding.unitSpatialOwner, err = h.registerEngineEntity(entry, mask)
	return err
}

func (h *services) applySDKEntityRegistration(p gamecore.Provider, holder unsafe.Pointer, mask uint32) error {
	binding := h.entities.byHolder[holder]
	if binding == nil {
		return errors.New("SDK addEntity referenced an unknown entity")
	}
	if binding.Kind != UnitEntity {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("SDK addEntity requires the physical registration owner for Entity kind%d", binding.Kind)}
	}
	body := binding.UnitBody
	if body == nil || body.runtime == nil {
		return &nap.UnsupportedCurrent{Operation: "SDK addEntity reached Unit Parent before its physical BODY/root owner"}
	}
	runtime := body.runtime
	if runtime.failed != nil {
		return runtime.failed
	}
	if runtime.host != h || runtime.binding != binding {
		return errors.New("SDK addEntity replaced its retained Parent owner")
	}
	q := unitSubQueries{provider: p, host: h, binding: binding, body: body, parent: true}
	if err := q.check(); err != nil {
		return err
	}

	if binding.unitFields.Descriptor != nil {
		return &nap.UnsupportedCurrent{Operation: "SDK addEntity would replace a retained physical descriptor"}
	}
	if binding.unitSpatial != nil || binding.unitSpatialOwner != nil {
		return errors.New("SDK addEntity retained an incomplete prior registration")
	}
	err := runtime.registerParentEntity(mask, func() (float32, error) {
		return detailFloat(p, "EFFECT_DEFAULT_SIZE")
	})
	if err != nil {
		runtime.failed = err
	}
	return err
}

//export x5_entity_add
func x5_entity_add(token C.uintptr_t, holder unsafe.Pointer, mask C.uint32_t) {
	h := entityHost(token)
	if h == nil {
		return
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		h.fail(errors.New("SDK addEntity outside the active GameCore session"))
		return
	}
	if err := h.applySDKEntityRegistration(client.provider, holder, uint32(mask)); err != nil {
		h.fail(err)
	}
}
