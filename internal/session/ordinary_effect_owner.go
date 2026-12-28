// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type ordinaryEffectSlot struct {
	owner      *triggeredEffectOwner
	incomplete *ordinaryEffectInstance
	failure    error
}

func (s *ordinaryEffectSlot) initialize() error {
	if err := s.clear(); err != nil {
		return err
	}
	s.owner = new(triggeredEffectOwner)
	return nil
}

func (s *ordinaryEffectSlot) construct(request TriggeredEffect, calls ordinaryEffectConstruction) (bool, error) {
	if s.failure != nil {
		return false, s.failure
	}
	calls.isolation = s.bindPreparationIsolation(calls.isolation)
	instance, err := constructTriggeredOrdinaryEffect(request, calls)
	instance, err = s.appendConstructed(instance, err)
	return instance != nil, err
}

func (s *ordinaryEffectSlot) constructAt(request TriggeredEffect, world lsystem.DefinitionTransform, calls ordinaryEffectConstruction) (*ordinaryEffectInstance, error) {
	if s.failure != nil {
		return nil, s.failure
	}
	calls.isolation = s.bindPreparationIsolation(calls.isolation)
	instance, err := constructOrdinaryEffectAt(request, world, calls)
	return s.appendConstructed(instance, err)
}

func (s *ordinaryEffectSlot) appendConstructed(instance *ordinaryEffectInstance, err error) (*ordinaryEffectInstance, error) {
	if err == nil && instance == nil {
		return nil, nil
	}
	if err == nil {
		if s.owner == nil {
			err = errors.New("effect: effect list is not initialized")
		} else {
			err = s.owner.append(instance)
		}
	}
	if err != nil {
		s.incomplete, s.failure = instance, err
		return nil, err
	}
	return instance, nil
}

func (s *ordinaryEffectSlot) advance(delta float32) error {
	if s.failure != nil {
		return s.failure
	}
	if s.owner == nil {
		return nil
	}
	return s.owner.update(delta)
}

func (s *ordinaryEffectSlot) clear() error {
	if s.owner != nil {

		if err := s.owner.clear(); err != nil {
			return err
		}
		s.owner = nil
	}
	if s.incomplete != nil {

		return errors.Join(errors.New("ordinary constructor retained an unpublished physical prefix"), s.failure)
	}
	s.failure = nil
	return nil
}
