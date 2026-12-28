// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type UnitTextCommandKind uint8

const (
	UnitTextSound UnitTextCommandKind = iota + 1
	UnitTextEffect
)

type UnitTextCommand struct {
	Kind            UnitTextCommandKind
	Payload, Source string
	Event           nap.CurrentAnimationEvent
}

func (v *UnitAnimationPath) Advance(seconds float32, s UnitPathServices) error {
	if err := v.writable(s); err != nil {
		return err
	}
	return v.failure(v.actor.AdvanceWithReceiver(float64(seconds), func(event nap.CurrentAnimationEvent) error {
		if event.Kind != nap.CurrentTextEvent {
			return nil
		}

		if v.resources == nil {
			return errors.New("Unit TextKey lost its KFM query receiver")
		}
		if _, _, err := v.resources.CurrentKFResource(event.Sequence); err != nil {
			return err
		}
		return v.text(event, s)
	}))
}

func (v *UnitAnimationPath) text(event nap.CurrentAnimationEvent, s UnitPathServices) error {
	return DispatchAnimationText(event, AnimationTextServices{
		End: func(event nap.CurrentAnimationEvent) error {

			if event.Sequence == v.selected {
				return v.continuePath(false, s)
			}
			return nil
		},
		Disabled: func() (bool, error) {
			if s.Queries == nil {
				return false, errors.New("Unit TextKey lacks its actual callback-disabled receiver")
			}
			return s.Queries.TextCallbackDisabled()
		},
		Command: func(command UnitTextCommand) error {
			if s.Command == nil {
				return errors.New("Unit TextKey reached an unavailable SOUND/EFFECT receiver")
			}
			return s.Command(command)
		},
	})
}
