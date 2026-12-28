// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (v *UnitAnimationPath) Retreat(s UnitPathServices) error {
	return v.activateFade(s, 1, "retreat")
}

func (v *UnitAnimationPath) ClearFadeLayers(s UnitPathServices) error {
	return v.clearFadeLayers(s, "fade")
}

func (v *UnitAnimationPath) activateFade(s UnitPathServices, id uint16, op string) error {
	if v == nil {
		return nil
	}
	if err := v.clearFadeLayers(s, op); err != nil {
		return err
	}
	if _, err := v.presenceWithEvents(id, v.registerWrapperText); err != nil {
		return v.failure(err)
	}
	_, err := v.actor.ActivateAdditionalSequence(id, nap.CurrentActivation{Priority: 100, Weight: 1})
	return v.failure(err)
}

func (v *UnitAnimationPath) clearFadeLayers(s UnitPathServices, op string) error {
	if v == nil {
		return nil
	}
	if v.CurrentAnimationWrapper == nil || v.actor == nil {
		return fmt.Errorf("Unit %s wrapper has no physical CURRENT actor", op)
	}
	if v.failed != nil {
		return fmt.Errorf("Unit %s retains a failed source prefix: %w", op, v.failed)
	}

	for index := len(v.actor.State().AdditionalSequences) - 1; index >= 0; index-- {
		ids := v.actor.State().AdditionalSequences
		if index >= len(ids) {
			return v.failure(&nap.UnsupportedCurrent{Operation: "Unit " + op + " reached retained additional storage after Actor Reset"})
		}
		id := ids[index]
		if s.Queries == nil {
			return v.failure(errors.New("Unit " + op + " reached an absent layer catalog receiver"))
		}
		fade, err := v.layer(id, []int32{9, 16}, true, s)
		if err != nil {
			return v.failure(err)
		}
		if !fade {
			continue
		}

		if _, err = v.actor.StopAdditionalSequence(id, 0); err != nil {
			return v.failure(err)
		}
		if err = v.unload(id, false); err != nil {
			return v.failure(err)
		}
	}

	return nil
}
