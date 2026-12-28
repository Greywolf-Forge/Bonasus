//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "trigger.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (sub *unitSubRuntime) effectCommand(command presentation.UnitTextCommand, call unitSubCall) error {
	q := call.queries
	h := q.host
	vm := sub.vm
	var actor *nap.CurrentActor
	if vm != nil {
		actor = vm.Actor()
	}
	_, err := dispatchAnimationEffect(command.Payload, animationEffectServices{
		body: func() (nap.CurrentAVReference, error) {
			if vm == nil || sub.vm != vm {
				return nap.CurrentAVReference{}, errors.New("EFFECT lost its actual animation-path context")
			}
			return actor.ObserveEffectBody(command.Event)
		},
		lookup: func(name string) (animationEffectSelection, error) {
			if err := q.check(); err != nil {
				return animationEffectSelection{}, err
			}
			return h.readAnimationEffectSelection(q.provider, name)
		},
		disabled: func() (bool, error) {
			if err := q.check(); err != nil {
				return false, err
			}
			return ClientOption(q.provider, true, 6)
		},
		sticky: func(id int) (bool, error) {
			if err := q.check(); err != nil {
				return false, err
			}
			return h.readAnimationEffectSticky(q.provider, id)
		},
		ground: func(world lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error) {
			if err := q.check(); err != nil {
				return world, err
			}
			if h.entities.initialAlpha == nil {
				return world, errors.New("EFFECT lacks its observed landscape alpha flag")
			}
			if *h.entities.initialAlpha {
				return world, nil
			}
			land, err := sub.terrain(call)
			if err != nil {
				return world, err
			}
			water := land.WaterElevation()
			height, err := land.HeightAt(world.Translation, false)
			if err != nil {
				return world, err
			}
			return groundAnimationEffect(world, height, water), nil
		},
		construct: func(id int, world lsystem.DefinitionTransform) (*ordinaryEffectInstance, error) {
			calls := h.ordinaryEffectCalls(q.provider)
			calls.resolve = func(selected int) (TriggeredEffect, error) {
				if err := q.check(); err != nil {
					return TriggeredEffect{}, err
				}
				return h.readOrdinaryEffectDefinition(q.provider, selected)
			}
			return h.ordinaryEffects.constructAt(TriggeredEffect{ID: id}, world, calls)
		},
		associate: func(instance *ordinaryEffectInstance) error {

			if err := q.check(); err != nil {
				return err
			}
			if vm == nil || sub.vm != vm || vm.Actor() != actor || q.sub != sub {
				return errors.New("unit: effect callback context changed")
			}
			return h.associateAnimationEffectSource(actor, instance)
		},
	})
	return err
}

func (h *services) readAnimationEffectSelection(p gamecore.Provider, name string) (animationEffectSelection, error) {
	encoded, err := h.codePage.Encode(name)
	if err != nil {
		return animationEffectSelection{}, err
	}
	key := C.CString(encoded)
	defer C.free(unsafe.Pointer(key))
	var value C.x5_animation_effect_selection
	var failure C.x5_failure
	if C.x5_animation_effect_lookup(p.Handle, p.Base, key, &value, &failure) == 0 {
		return animationEffectSelection{}, errors.New(C.GoString(&failure.text[0]))
	}
	return animationEffectSelection{ID: int(value.id), Projectile: value.projectile != 0, Sticky: value.sticky != 0}, Check(p)
}

func (h *services) readOrdinaryEffectDefinition(p gamecore.Provider, id int) (TriggeredEffect, error) {
	var value C.x5_effect_info
	var failure C.x5_failure
	if C.x5_effect_info_by_id(p.Handle, p.Base, C.int(id), &value, &failure) == 0 {
		return TriggeredEffect{}, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return TriggeredEffect{}, err
	}
	if value.path == nil {
		return TriggeredEffect{}, errors.New("unit: selected effect has no model path")
	}
	name, err := h.codePage.Decode([]byte(C.GoString(value._type)))
	if err != nil {
		return TriggeredEffect{}, err
	}
	path, err := h.codePage.Decode([]byte(C.GoString(value.path)))
	if err != nil {
		return TriggeredEffect{}, err
	}
	return TriggeredEffect{ID: int(value.id), Type: name, Path: path, Scale: float32(value.scale), UpdateRate: float32(value.update_rate), Projectile: value.projectile != 0}, nil
}

func (h *services) readAnimationEffectSticky(p gamecore.Provider, id int) (bool, error) {
	var value C.int
	var failure C.x5_failure
	if C.x5_effect_sticky_by_id(p.Handle, p.Base, C.int(id), &value, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return value != 0, Check(p)
}
