//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "player_info.h"
#include "unit_sub_queries.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) parentHealthDetailMode() (uint32, error) {

	reader, ok := any(h).(interface{ currentDetailMode() (uint32, error) })
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "health display requires a detail mode"}
	}
	return reader.currentDetailMode()
}

func (h *services) setupUnitParentHealth(q unitSubQueries) error {
	if err := q.check(); err != nil {
		return err
	}
	runtime := q.body.runtime
	if runtime == nil || runtime.healthModel != nil {
		return errors.New("Parent health setup has no fresh physical owner")
	}
	model, err := makeUnitParentHealth(runtime.tree, runtime.parentRoot, q.body.Health)
	runtime.healthModel = model
	if err != nil {
		return err
	}

	var read C.x5_player_info_read
	if err = h.updateUnitHealth(q.provider, q.binding, unsafe.Pointer(q.binding.sdk), &read); err != nil {
		return err
	}
	if q.binding.UnitBody == nil || q.binding.UnitBody.runtime != runtime {
		return errors.New("Parent health callback retired its physical BODY")
	}
	q.body = q.binding.UnitBody
	ready, err := q.integer(C.X5_UQ_PROMOTION_READY, 0)
	if err != nil {
		return err
	}
	if ready != 0 {
		if err = runtime.setParentOverlay(q, unitParentOverlay8C, true); err != nil {
			return err
		}
	}
	return runtime.updateEnemyOverlay(q)
}

func (runtime *unitBodyRuntime) parentOverlaySlot(slot unitParentOverlaySlot) (**unitParentOverlay, error) {
	switch slot {
	case unitParentOverlay8C:
		return &runtime.promotion, nil
	case unitParentOverlay90:
		return &runtime.enemy, nil
	}
	return nil, errors.New("unknown physical Parent overlay slot")
}

func (runtime *unitBodyRuntime) setParentOverlay(q unitSubQueries, kind unitParentOverlaySlot, show bool) error {
	if err := runtime.checkParentCall(unitSubCall{queries: q}); err != nil {
		return err
	}
	slot, err := runtime.parentOverlaySlot(kind)
	if err != nil {
		return err
	}
	if show {
		err = createUnitParentOverlay(runtime.tree, slot, &runtime.overlayCall, func() (*nap.CurrentAsset, error) {
			value, err := q.scalar(C.X5_UQ_PARENT_EFFECT_PATH, int32(kind))
			if err != nil {
				return nil, err
			}
			if value.text == nil {
				return nil, errors.New("Parent effect has no SDK path")
			}
			path, err := q.host.codePage.Decode([]byte(C.GoString(value.text)))
			if err != nil {
				return nil, err
			}
			if q.host.graphicsAssets == nil {
				return nil, errors.New("Parent overlay lacks its existing graphics asset owner")
			}
			return q.host.graphicsAssets.Acquire(path, 0x24)
		}, func(root int) error {
			return attachUnitParentOverlayLight(runtime.tree, root, q.host.graphicsLights)
		})
		if err != nil {
			return err
		}
	} else {
		if err = retireUnitParentOverlay(slot); err != nil {
			return err
		}
	}
	runtime.parent.Flags &^= 4
	if runtime.promotion != nil || runtime.enemy != nil {
		runtime.parent.Flags |= 4
	}
	return nil
}

func (runtime *unitBodyRuntime) updateEnemyOverlay(q unitSubQueries) error {
	visible, err := q.integer(C.X5_UQ_ENEMY_GLOW, 0)
	if err != nil {
		return err
	}
	if visible != 0 {

		disabled, e := ClientOption(q.provider, true, 4)
		if e != nil {
			return e
		}
		if disabled {
			visible = 0
		}
	}
	return runtime.setParentOverlay(q, unitParentOverlay90, visible != 0)
}

func (runtime *unitBodyRuntime) poseParentOverlay(slot unitParentOverlaySlot) error {
	ptr, err := runtime.parentOverlaySlot(slot)
	if err != nil {
		return err
	}
	if *ptr == nil {
		return nil
	}
	if !runtime.host.unitFrame.initialized {
		return errors.New("Parent overlay lacks Host+D0")
	}
	return poseUnitParentOverlay(runtime.tree, runtime.parentRoot, *ptr, runtime.host.unitFrame.frameTotal)
}

func (h *services) parentBillboardScale(p gamecore.Provider) (float32, error) {
	reader, ok := any(h).(interface {
		currentDetailValue(gamecore.Provider, string) (float64, error)
	})
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "health display lacks UNIT_HEALTH_BILLBOARD_SCALE"}
	}
	value, err := reader.currentDetailValue(p, "UNIT_HEALTH_BILLBOARD_SCALE")
	return float32(value), err
}

func attachUnitParentOverlayLight(tree *nap.CurrentTree, root int, manager *graphicsLighting) error {
	if manager == nil || manager.failure != nil || manager.units.asset == nil || manager.units.asset.Origin == nil {
		return errors.New("Parent overlay lacks Engine+AC+8 UnitLight")
	}
	light := manager.units
	ref, err := light.asset.Origin.Tree().EffectReference(light.object)
	if err != nil {
		return err
	}
	return tree.AttachEffectReference(root, ref)
}
