// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type ordinaryEffectAnimation struct {
	wrapper             *presentation.CurrentAnimationWrapper
	constructingWrapper *presentation.CurrentAnimationWrapper
	context             *ordinaryEffectAnimationContext
	index               *animationAssociations
	calls               presentation.UnitPathServices
	kfmOutput           *nap.CurrentKFMSource
	bodyOutput          *nap.CurrentAsset
	actorOutput         *nap.CurrentActor
	incarnation         uint32
	retireAudioDebt     func() error
}

type ordinaryEffectAnimationContext struct {
	association animationAssociation
	vm          *presentation.UnitAnimationPath
}

func (a *ordinaryEffectAnimation) bindContext(model *ordinaryEffectModel) error {
	if a == nil || a.wrapper == nil || a.context != nil {
		return errors.New("effect: animation has no pending context")
	}
	a.context = new(ordinaryEffectAnimationContext)
	var err error
	a.context.vm, err = presentation.NewAnimationPathContext(a.wrapper)
	if err != nil {
		return err
	}
	a.context.association.source = model
	a.context.association.wrapper = a.wrapper
	if err := a.index.storeWrapper(a.wrapper, &a.context.association); err != nil {
		return err
	}
	return a.index.storeActor(a.wrapper.Actor(), &a.context.association)
}

func (a *ordinaryEffectAnimation) start(path int32) error {
	if a == nil || a.context == nil {
		return nil
	}
	if a.wrapper == nil || a.context.vm == nil || a.context.association.wrapper != a.wrapper || a.context.vm.CurrentAnimationWrapper != a.wrapper {
		return errors.New("ordinary path lost its single physical wrapper/context")
	}
	if err := a.context.vm.Start(path, a.calls); err != nil {
		return err
	}
	a.wrapper.Actor().MarkCallbacksDirty()
	return nil
}

func (a *ordinaryEffectAnimation) advance(wrapper *presentation.CurrentAnimationWrapper, at float32) error {
	if a == nil || a.context == nil || a.context.vm == nil || wrapper == nil || a.context.association.wrapper != wrapper || a.context.vm.CurrentAnimationWrapper != wrapper {
		return errors.New("ordinary POSE lost its actual animation context")
	}
	return a.context.vm.Advance(at, a.calls)
}

func (a *ordinaryEffectAnimation) retire() error {
	if a == nil {
		return nil
	}
	if a.retireAudioDebt != nil {
		if err := a.retireAudioDebt(); err != nil {
			return err
		}
		a.retireAudioDebt = nil
	}
	if context := a.context; context != nil {
		wrapper := context.association.wrapper

		if wrapper != nil {
			if _, err := a.index.eraseActor(wrapper.Actor()); err != nil {
				return err
			}
			if _, err := a.index.eraseWrapper(wrapper); err != nil {
				return err
			}
		}
		a.context = nil
	}
	if a.wrapper != nil {
		if err := a.wrapper.Destroy(); err != nil {
			return err
		}
		a.wrapper = nil
	}
	return nil
}
