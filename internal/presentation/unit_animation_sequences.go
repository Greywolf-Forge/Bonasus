// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (v *UnitAnimationPath) presence(id uint16) (bool, error) {
	return v.presenceWithEvents(id, true)
}

func (v *UnitAnimationPath) presenceWithEvents(id uint16, registerEvents bool) (bool, error) {
	if v == nil || v.definition == nil {
		return false, errors.New("Unit KF presence has no actual wrapper/cache receiver")
	}
	return v.CurrentAnimationWrapper.presenceWithEvents(id, registerEvents)
}

func (v *UnitAnimationPath) request(id uint16) error {
	present, err := v.presence(id)
	if err != nil {
		return err
	}
	if !present && id != nap.CurrentNoSequence {
		return fmt.Errorf("Unit request lost reached sequence %d", id)
	}
	changed := v.actor.State().Desired != id
	if err := v.actor.RequestSequence(id); err != nil {
		return err
	}
	if changed {
		v.actor.MarkCallbacksDirty()
	}
	return v.rememberSequence(id)
}

func unitCategorySequence(base int32, variant uint32) uint16 {
	return uint16(uint32(base) + variant*1000)
}
func (v *UnitAnimationPath) categoryCount(category int32, s UnitPathServices) (uint32, error) {
	base, err := s.Queries.CategoryBase(category)
	if err != nil || base < 0 {
		return 0, err
	}
	var count uint32
	for i := uint32(1); i <= 32; i++ {
		_, found, err := v.definition.Action(unitCategorySequence(base, i))
		if err != nil {
			return 0, err
		}
		if !found {
			break
		}
		count++
	}
	return count, nil
}

func (v *UnitAnimationPath) resolveCategory(category int32, s UnitPathServices) (int32, uint16, bool, error) {
	original := uint32(v.cas + 1)
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			next, err := s.Queries.CategoryDefault(category)
			if err != nil {
				return -1, 0, false, err
			}
			category = next
		}
		base, err := s.Queries.CategoryBase(category)
		if err != nil {
			return -1, 0, false, err
		}
		if base < 0 {
			return -1, nap.CurrentNoSequence, false, nil
		}
		base, err = s.Queries.CategoryBase(category)
		if err != nil {
			return -1, 0, false, err
		}
		id := unitCategorySequence(base, original)
		present, err := v.presence(id)
		if err != nil {
			return -1, 0, false, err
		}
		if present {
			return category, id, false, nil
		}
		count, err := v.categoryCount(category, s)
		if err != nil {
			return -1, 0, false, err
		}
		if count > 0 {
			if attempt == 0 && count+original > 32 {
				v.setCAS(int32(original%count) - 1)
			}
			base, err = s.Queries.CategoryBase(category)
			if err != nil {
				return -1, 0, false, err
			}
			id = unitCategorySequence(base, (original-1)%count+1)
			present, err = v.presence(id)
			if err != nil {
				return -1, 0, false, err
			}
			if present {
				return category, id, false, nil
			}
		}
	}
	return -1, nap.CurrentNoSequence, true, nil
}

func (v *UnitAnimationPath) ResolveCategory(category int32, s UnitPathServices) (int32, error) {
	if v == nil || v.CurrentAnimationWrapper == nil || v.actor == nil {
		return -1, errors.New("Unit category lookup has no bound CURRENT actor")
	}
	if v.failed != nil {
		return -1, fmt.Errorf("Unit category lookup retains a failed source prefix: %w", v.failed)
	}
	if s.Queries == nil {
		return -1, errors.New("Unit category lookup lacks its reached SDK receiver")
	}
	resolved, _, _, err := v.resolveCategory(category, s)
	if err != nil {
		return -1, v.failure(err)
	}
	return resolved, nil
}

func (v *UnitAnimationPath) resolve(category int32, s UnitPathServices) (uint16, error) {
	if v.override >= 0 {
		return uint16(v.override), nil
	}
	_, id, exhausted, err := v.resolveCategory(category, s)
	if err != nil {
		return 0, err
	}
	if !exhausted {
		return id, nil
	}
	present, err := v.presence(1000)
	if err != nil {
		return 0, err
	}
	if present {
		return 1000, nil
	}

	order, err := v.definition.ActionIDs()
	if err != nil {
		return 0, err
	}
	for _, id := range order {
		present, err := v.presence(id)
		if err != nil {
			return 0, err
		}
		if present {
			return id, nil
		}
	}
	return nap.CurrentNoSequence, nil
}

func (v *UnitAnimationPath) layer(id uint16, paths []int32, fade bool, s UnitPathServices) (bool, error) {
	match := fade && (id == 0 || id == 1)
	for _, path := range paths {
		entries, err := s.Queries.PathEntries(path)
		if err != nil {
			return false, err
		}
		for _, entry := range entries {
			if entry.Code >= 1001 && entry.Code <= 1013 {
				continue
			}
			base, err := s.Queries.CategoryBase(entry.Code)
			if err != nil {
				return false, err
			}
			if base == int32(id%1000) {
				match = true
			}
		}
	}
	return match, nil
}

func (v *UnitAnimationPath) ClearAdditionalLayers(s UnitPathServices) error {
	if err := v.writable(s); err != nil {
		return err
	}
	for index := len(v.actor.State().AdditionalSequences) - 1; index >= 0; index-- {
		ids := v.actor.State().AdditionalSequences
		if index >= len(ids) {
			return v.failure(&nap.UnsupportedCurrent{Operation: "Unit layer cleanup reached retained additional storage after Actor Reset"})
		}
		id := ids[index]
		keep, err := v.layer(id, []int32{9, 16}, true, s)
		if err != nil {
			return v.failure(err)
		}
		if !keep {
			keep, err = v.layer(id, []int32{2}, false, s)
			if err != nil {
				return v.failure(err)
			}
		}
		if keep {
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
