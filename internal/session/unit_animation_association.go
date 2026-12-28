//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/nap"
	"errors"
)

func (sub *unitSubRuntime) registerAnimationAssociation() error {
	if sub == nil || sub.owner == nil || sub.owner.host == nil || sub.vm == nil {
		return errors.New("Unit association birth lacks its physical Sub/wrapper owner")
	}
	context := &sub.association
	context.source = sub
	context.wrapper = sub.vm.CurrentAnimationWrapper
	index := sub.owner.host.animationAssociations
	if err := index.storeWrapper(context.wrapper, context); err != nil {
		return err
	}
	return index.storeActor(context.wrapper.Actor(), context)
}

func (sub *unitSubRuntime) eraseAnimationAssociation() error {
	wrapper := sub.association.wrapper
	if wrapper == nil {
		return nil
	}
	if sub.owner == nil || sub.owner.host == nil {
		return errors.New("Unit association retirement lost its physical owner")
	}
	index := sub.owner.host.animationAssociations
	if _, err := index.eraseActor(wrapper.Actor()); err != nil {
		return err
	}
	_, err := index.eraseWrapper(wrapper)
	return err
}

func (h *services) associateAnimationEffectSource(actor *nap.CurrentActor, instance *ordinaryEffectInstance) error {
	context, err := h.animationAssociations.lookupActor(actor)
	if err != nil {
		return err
	}
	if instance == nil || context == nil {
		return nil
	}
	source := context.source
	if source == nil {
		return nil
	}
	if instance.model == nil {
		return errors.New("effect: model has not been constructed")
	}

	if instance.projectile != nil {
		if instance.initializeProjectileSource == nil {
			return &nap.UnsupportedCurrent{Operation: "projectile source has no initializer"}
		}
		return instance.initializeProjectileSource(instance, source)
	}

	instance.model.source = source

	if model, known := source.(*ordinaryEffectModel); known && model != nil {
		return nil
	}
	sub, ok := source.(*unitSubRuntime)
	if !ok || sub == nil {
		return &nap.UnsupportedCurrent{Operation: "animation source is not a unit figure"}
	}

	if sub.owner == nil || sub.owner.host != h || sub.owner.binding == nil ||
		sub.owner.binding.Kind != UnitEntity || sub.owner.binding.Serial == 0 || sub.owner.binding.sdk == 0 {
		return errors.New("animation source lost its parent or SDK binding")
	}
	binding := sub.owner.binding
	err = instance.associateUnitMission(&h.visualMissions, missionUnit{sdk: binding.sdk, serial: binding.Serial})
	h.traceMissionAssociation(instance, sub, err)
	return err
}
