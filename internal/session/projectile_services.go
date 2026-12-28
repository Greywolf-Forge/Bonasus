//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "trigger.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (h *services) readProjectileDefinition(provider gamecore.Provider, id int) (float32, float32, error) {
	var value C.x5_projectile_info
	var failure C.x5_failure
	if C.x5_projectile_info_by_id(provider.Handle, provider.Base, C.int(id), &value, &failure) == 0 {
		return 0, 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value.speed), float32(value.arc), Check(provider)
}

type projectileMissionTarget interface {
	projectileTarget(*ordinaryEffectInstance, *unitSubRuntime) error
}

func (h *services) initializeAnimationProjectile(provider gamecore.Provider, e *ordinaryEffectInstance, source any) error {
	return e.initializeProjectile(projectileInitialization{
		definition: func(id int) (float32, float32, error) { return h.readProjectileDefinition(provider, id) },
		target: func(e *ordinaryEffectInstance) error {
			if source == nil {
				return nil
			}

			if model, known := source.(*ordinaryEffectModel); known && model != nil {
				return nil
			}
			sub, ok := source.(*unitSubRuntime)
			if !ok || sub == nil {
				return &nap.UnsupportedCurrent{Operation: "projectile: source is not a unit figure"}
			}
			if sub.owner == nil || sub.owner.host != h || sub.owner.binding == nil {
				return errors.New("projectile: unit figure lost its parent")
			}
			binding := sub.owner.binding
			q := h.unitFrameQueries(provider, binding, sub)
			if err := q.check(); err != nil {
				return err
			}
			mission, err := h.visualMissions.first(missionUnit{sdk: binding.sdk, serial: binding.Serial})
			if err != nil {
				return err
			}
			if mission != nil {
				receiver, ok := mission.(projectileMissionTarget)
				if !ok {
					return &nap.UnsupportedCurrent{Operation: "projectile: mission has no target handler"}
				}
				return receiver.projectileTarget(e, sub)
			}

			local, err := sub.currentLocal()
			if err != nil {
				return err
			}
			e.projectile.target = local.Translation
			size, err := q.plotSize()
			if err != nil {
				return err
			}
			e.projectile.target[0] = float32(pc24.Add(float64(size), float64(e.projectile.target[0])))
			return nil
		},
	})
}
