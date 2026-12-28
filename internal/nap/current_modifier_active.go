// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentParticleModifierActive interface {
	GetCurrentParticleModifierActive(record int32) (uint8, error)
	SetCurrentParticleModifierActive(record int32, word uint32) error
}

func (c *currentNamedModifier) activeOwner() (CurrentParticleModifierActive, int32, error) {
	if c != nil && c.ownerIssue != nil {
		return nil, 0, c.ownerIssue
	}
	if c == nil || c.cached == nil {
		return nil, 0, unsupportedCurrent("CURRENT ModifierActive reaches a NULL cached Modifier")
	}
	owner, ok := c.cached.owner.(CurrentParticleModifierActive)
	if !ok {
		return nil, 0, unsupportedCurrent("CURRENT ModifierActive lacks its physical Active owner")
	}
	return owner, c.cached.record, nil
}

func (c *currentNamedModifier) activeWord(word uint32) (uint32, error) {
	owner, record, err := c.activeOwner()
	if err != nil {
		return word, err
	}
	value, err := owner.GetCurrentParticleModifierActive(record)
	if err != nil {
		return word, err
	}
	return word&0xffffff00 | uint32(value), nil
}

func (c *currentNamedModifier) setActiveWord(word uint32) error {
	owner, record, err := c.activeOwner()
	if err != nil {
		return err
	}
	current, err := owner.GetCurrentParticleModifierActive(record)
	if err != nil || current == byte(word) {
		return err
	}
	return owner.SetCurrentParticleModifierActive(record, word)
}

func (c *currentNamedModifier) updateActive(state *inlineState, clock KFController, caller float32, cache *InlineTimeCache,
	sample func(float32) (byte, bool, error)) error {
	if c == nil || state == nil {
		return errors.New("CURRENT ModifierActive lacks its physical controller state")
	}
	if clock.Flags&0x20 != 0 {
		state.scaled = -math.MaxFloat32
	} else {
		_, changed, err := state.checkTime(clock, caller, cache)
		if err != nil || !changed {
			return err
		}
	}
	if sample == nil {
		return nil
	}
	value, valid, err := sample(state.scaled)
	if err != nil || !valid {
		return err
	}

	word := math.Float32bits(caller)&0xffffff00 | uint32(value)
	return c.setActiveWord(word)
}
