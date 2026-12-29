// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type ordinaryEffectInstance struct {
	id                         int
	mission                    visualMission
	model                      *ordinaryEffectModel
	clock                      ordinaryEffectClock
	retire                     func(*ordinaryEffectModel) error
	projectile                 *projectileEffect
	initializeProjectileSource func(*ordinaryEffectInstance, any) error
	position                   func(*ordinaryEffectModel, [3]float32) error
	process                    *nap.EffectIssuer
}

type ordinaryEffectConstruction struct {
	limit       *float32
	disabled    func() (bool, error)
	resolve     func(int) (TriggeredEffect, error)
	acquire     ordinaryEffectAcquire
	loadKFM     ordinaryEffectKFMLoad
	assets      *nap.CurrentAssets
	attach      *nap.CurrentAttachServices
	process     *nap.EffectIssuer
	sun         func(*ordinaryEffectModel) error
	fog         func(*ordinaryEffectModel) error
	defaultSize func() (float32, error)
	register    func(*ordinaryEffectModel) error
	position    func(*ordinaryEffectModel, [3]float32) error
	retire      func(*ordinaryEffectModel) error
	projectile  func(*ordinaryEffectInstance, any) error
	isolation   *ordinaryEffectIsolation
	missing     *ordinaryEffectFileObserver
}

func constructTriggeredOrdinaryEffect(request TriggeredEffect, calls ordinaryEffectConstruction) (*ordinaryEffectInstance, error) {
	input, err := ordinaryEffectPlacement(request.Point, 0)
	if err != nil {
		return nil, err
	}
	return constructOrdinaryEffectAt(request, input, calls)
}

func constructOrdinaryEffectAt(request TriggeredEffect, input lsystem.DefinitionTransform, calls ordinaryEffectConstruction) (*ordinaryEffectInstance, error) {
	if calls.disabled == nil {
		return nil, errors.New("effect: graphics settings are missing")
	}
	disabled, err := calls.disabled()
	if err != nil || disabled {
		return nil, err
	}
	if calls.resolve != nil {
		id := request.ID
		request, err = calls.resolve(id)
		if err != nil {
			return nil, err
		}
		if request.ID != id {
			return nil, errors.New("effect: selected effect ID changed")
		}
	}
	instance := &ordinaryEffectInstance{id: request.ID, clock: newOrdinaryEffectClock(), retire: calls.retire,
		initializeProjectileSource: calls.projectile, position: calls.position, process: calls.process}
	instance.model = newOrdinaryEffectModel()
	model := instance.model
	acquire := calls.acquire
	var entered error
	var output *nap.CurrentAsset
	called := false
	if calls.isolation != nil {
		entered = calls.isolation.check()
	}
	if acquire != nil && (calls.isolation != nil || calls.missing != nil) {
		actual := acquire
		acquire = func(path string, flags uint32) (*nap.CurrentAsset, error) {
			var err error
			output, err = actual(path, flags)
			called = true
			return output, err
		}
	}
	if err := model.load(acquire, calls.loadKFM, request.Path); err != nil {
		if !called || output != nil {
			return instance, err
		}
		if missing := calls.missing; missing != nil && nap.CurrentEffectFileMissing(err, request.Path) {
			return retireEmptyOrdinaryEffect(instance, request.ID, err, missing.check, func() error {
				return missing.observe(request, err)
			})
		}
		return isolateOrdinaryEffectPreparation(instance, request, calls.isolation, entered, err)
	}
	if err := model.finishLoadedModel(request.UpdateRate, calls.assets, calls.attach); err != nil {
		return instance, err
	}

	if request.Projectile {
		if calls.process == nil {
			return instance, errors.New("effect: model construction defaults are missing")
		}
		instance.projectile = newProjectileEffect(calls.process.ConstructionProfile())
	}
	if err := model.readMaxStop(&instance.clock); err != nil {
		return instance, err
	}
	instance.clock.limit, instance.clock.elapsed = -1, 0
	if calls.limit != nil {
		instance.clock.limit = *calls.limit
	}
	if calls.sun == nil {
		return instance, &nap.UnsupportedCurrent{Operation: "effect: sunlight requires a retained effect"}
	}
	if err := calls.sun(model); err != nil {
		return instance, err
	}
	if err := model.tree.RefreshLightScopes(model.root); err != nil {
		return instance, err
	}
	if calls.fog == nil {
		return instance, &nap.UnsupportedCurrent{Operation: "effect: fog handler is missing"}
	}
	if err := calls.fog(model); err != nil {
		return instance, err
	}
	if err := model.prepareCurrentAtZero(); err != nil {
		return instance, err
	}
	bound, err := model.tree.Bound(model.root)
	if err != nil {
		return instance, err
	}

	if bound.Radius <= 0 {
		if calls.defaultSize == nil {
			return instance, errors.New("effect: EFFECT_DEFAULT_SIZE is unavailable")
		}
		size, err := calls.defaultSize()
		if err != nil {
			return instance, err
		}
		model.defaultSize = size
	}
	if calls.process == nil {
		return instance, errors.New("effect: instance construction defaults are missing")
	}
	if err := model.preparePlacement(calls.process.ConstructionProfile(), input, request.Scale); err != nil {
		return instance, err
	}
	if calls.register == nil {
		return instance, &nap.UnsupportedCurrent{Operation: "effect: spatial registration requires a shared owner"}
	}
	if err := calls.register(model); err != nil {
		return instance, err
	}
	if calls.position == nil {
		return instance, &nap.UnsupportedCurrent{Operation: "effect: position handler is missing"}
	}
	if err := calls.position(model, input.Translation); err != nil {
		return instance, err
	}
	return instance, nil
}

func (m *ordinaryEffectModel) prepareCurrentAtZero() error {
	if err := m.tree.PrepareUnitProperties(m.root); err != nil {
		return err
	}
	if err := m.tree.RefreshLightScopes(m.root); err != nil {
		return err
	}
	return m.tree.Update(m.root, nap.CurrentUpdate{VisitHidden: true, Controllers: true})
}

func (e *ordinaryEffectInstance) update(delta float32) error {
	if e.projectile != nil {
		return e.updateProjectile(delta)
	}
	return e.clock.update(delta, func() (float32, error) {
		if e.model == nil {
			return 0, errors.New("ordinary effect Rate read lost physical model+8")
		}
		return e.model.fields.Rate, nil
	})
}
func (e *ordinaryEffectInstance) expired() (bool, error) {
	if e.projectile != nil {
		return e.projectileExpired()
	}
	return e.clock.expired()
}
func (e *ordinaryEffectInstance) destroy() error {
	if e.projectile != nil {
		if err := e.projectile.node.Clear(); err != nil {
			return err
		}
	}
	if e.model == nil {
		return nil
	}
	if e.retire == nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary effect destructor lacks its physical model retirement receiver"}
	}
	e.model.retiring = true
	if err := e.retire(e.model); err != nil {
		return err
	}
	e.model.retired, e.model.retiring = true, false
	e.model = nil
	return nil
}
