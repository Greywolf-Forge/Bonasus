// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (v *UnitAnimationPath) Restore(s UnitPathServices) error {
	return v.activateFade(s, 0, "restore")
}

func (v *UnitAnimationPath) ClearAllAdditionalLayers() error {
	if v == nil {
		return nil
	}
	if v.CurrentAnimationWrapper == nil || v.actor == nil {
		return errors.New("Unit layer reset wrapper has no physical CURRENT actor")
	}
	if v.failed != nil {
		return fmt.Errorf("Unit layer reset retains a failed source prefix: %w", v.failed)
	}
	for index := len(v.actor.State().AdditionalSequences) - 1; index >= 0; index-- {
		ids := v.actor.State().AdditionalSequences
		if index >= len(ids) {
			return v.failure(&nap.UnsupportedCurrent{Operation: "Unit layer reset reached retained additional storage after Actor Reset"})
		}
		id := ids[index]
		if _, err := v.actor.StopAdditionalSequence(id, 0); err != nil {
			return v.failure(err)
		}
		if err := v.unload(id, false); err != nil {
			return v.failure(err)
		}
	}
	return nil
}
