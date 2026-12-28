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

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (h *services) applySDKEntityAnimation(holder unsafe.Pointer, operation int, key uint32, speed float32, queue bool, layer int32, start, end float32) error {
	binding := h.entities.byHolder[holder]
	if binding == nil {
		return errors.New("SDK animation referenced an unknown entity")
	}
	if binding.Kind != UnitEntity {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("SDK animation requires the physical common owner for Entity kind%d", binding.Kind)}
	}
	fields := &binding.unitFields
	var wrapper *presentation.CurrentAnimationWrapper
	switch operation {
	case C.X5_A_PLAY:
		return fields.PlayAnimation(wrapper, key, speed, queue, layer, start, end)
	case C.X5_A_STOP_SEQUENCE:
		return wrapper.StopEntitySequence(key)
	case C.X5_A_STOP:
		fields.StopAnimation()
		return nil
	default:
		return errors.New("SDK animation has an unknown operation")
	}
}

//export x5_entity_animation
func x5_entity_animation(token C.uintptr_t, holder unsafe.Pointer, operation C.int, key C.uint32_t, speed C.float, queue C.int, layer C.int32_t, start, end C.float) {
	h := entityHost(token)
	if h == nil {
		return
	}
	if err := h.applySDKEntityAnimation(holder, int(operation), uint32(key), float32(speed), queue != 0, int32(layer), float32(start), float32(end)); err != nil {
		h.fail(err)
	}
}
