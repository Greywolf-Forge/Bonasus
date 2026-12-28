// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type CurrentParticleEmitterDeclinationVariation interface {
	GetCurrentParticleEmitterDeclinationVariation(record int32) (float32, error)
	SetCurrentParticleEmitterDeclinationVariation(record int32, value float32) error
}

type CurrentParticleEmitterInitialRadius interface {
	GetCurrentParticleEmitterInitialRadius(record int32) (float32, error)
	SetCurrentParticleEmitterInitialRadius(record int32, value float32) error
}

type CurrentParticleEmitterField uint32

const (
	CurrentParticleEmitterSpeed                CurrentParticleEmitterField = 0x18
	CurrentParticleEmitterPlanarAngleVariation CurrentParticleEmitterField = 0x2c
	CurrentParticleEmitterLifespan             CurrentParticleEmitterField = 0x48
)

var currentEmitterFloatFields = map[string]CurrentParticleEmitterField{
	"NiPSysEmitterSpeedCtlr":          CurrentParticleEmitterSpeed,
	"NiPSysEmitterPlanarAngleVarCtlr": CurrentParticleEmitterPlanarAngleVariation,
	"NiPSysEmitterLifeSpanCtlr":       CurrentParticleEmitterLifespan,
}

type CurrentParticleEmitterFloats interface {
	SetCurrentParticleEmitterFloat(record int32, field CurrentParticleEmitterField, value float32) error
}

func (c *currentNamedModifier) setEmitterFloat(field CurrentParticleEmitterField, value float32) error {
	if c == nil {
		return errors.New("CURRENT Emitter Float has no named controller body")
	}
	if c.ownerIssue != nil {
		return c.ownerIssue
	}
	if c.cachedController != nil {
		return unsupportedCurrent("Emitter Float cached +3C contains a controller after native clone-map miss")
	}
	if c.cached == nil {
		return unsupportedCurrent("Emitter Float reaches NULL cached Modifier +3C")
	}
	owner, ok := c.cached.owner.(CurrentParticleEmitterFloats)
	if !ok {
		return unsupportedCurrent("Emitter Float lacks its physical Emitter+%X owner", uint32(field))
	}
	return owner.SetCurrentParticleEmitterFloat(c.cached.record, field, value)
}

func isCurrentPhysicalEmitterFloatController(kind string) bool {
	switch kind {
	case "NiPSysEmitterDeclinationCtlr", "NiPSysEmitterDeclinationVarCtlr", "NiPSysEmitterInitialRadiusCtlr", "NiPSysEmitterPlanarAngleCtlr", "NiPSysEmitterPlanarAngleVarCtlr", "NiPSysEmitterSpeedCtlr", "NiPSysEmitterLifeSpanCtlr":
		return true
	}
	return false
}

func (c *currentNamedModifier) setInitialRadius(value float32) error {
	if c == nil {
		return errors.New("CURRENT InitialRadius has no named controller body")
	}
	if c.ownerIssue != nil {
		return c.ownerIssue
	}
	if c.cachedController != nil {
		return unsupportedCurrent("InitialRadius cached +3C contains a controller after native clone-map miss")
	}
	if c.cached == nil {
		return unsupportedCurrent("InitialRadius reaches NULL cached Modifier +3C")
	}
	owner, ok := c.cached.owner.(CurrentParticleEmitterInitialRadius)
	if !ok {
		return unsupportedCurrent("InitialRadius lacks its physical Emitter+40 owner")
	}
	return owner.SetCurrentParticleEmitterInitialRadius(c.cached.record, value)
}

func (c *currentNamedModifier) setDeclinationVariation(value float32) error {
	if c == nil {
		return errors.New("CURRENT DeclinationVar has no named controller body")
	}
	if c.ownerIssue != nil {
		return c.ownerIssue
	}
	if c.cachedController != nil {
		return unsupportedCurrent("DeclinationVar cached +3C contains a controller after native clone-map miss")
	}
	if c.cached == nil {
		return unsupportedCurrent("DeclinationVar reaches NULL cached Modifier +3C")
	}
	owner, ok := c.cached.owner.(CurrentParticleEmitterDeclinationVariation)
	if !ok {
		return unsupportedCurrent("DeclinationVar lacks its physical Emitter+24 owner")
	}
	return owner.SetCurrentParticleEmitterDeclinationVariation(c.cached.record, value)
}

func (b *EmissionPlayback) updatePhysicalEmitterFloat(s *emissionState, caller float32, cache *InlineTimeCache) error {
	if b == nil || s == nil || s.physical == nil || !isCurrentPhysicalEmitterFloatController(s.physical.life.kind) {
		return errors.New("Emitter Float lacks its physical controller operation")
	}
	c := s.physical
	if c.state != &s.clock {
		return errors.New("Emitter Float clock does not alias its physical body")
	}
	changed := true
	if c.clock.Flags&0x20 != 0 {
		c.state.scaled = -math.MaxFloat32
	} else {
		var err error
		_, changed, err = c.state.checkTime(c.clock, caller, cache)
		if err != nil {
			return err
		}
	}
	if c.singleBlend != nil {
		return unsupportedCurrent("Emitter Float requires its reached physical Blend Update/virtual84 receiver")
	}
	input := c.scalar
	if input == nil {
		return nil
	}
	if input.life.terminal || !input.loaded || input.life.kind != "NiFloatInterpolator" || input.floating == nil {
		return unsupportedCurrent("Emitter Float requires a live loaded physical Float input")
	}
	if !changed {
		return nil
	}
	if b.inputs == nil || b.inputs.floats[int32(input.record)] != input.floating || b.inputs.namedModifiers[int32(c.record)] != &c.named {
		return errors.New("Emitter Float input/name does not alias its physical playback bank")
	}
	keys, err := input.data.Borrow().Track()
	if err != nil {
		return err
	}
	if source := input.floating.source; source == nil || source.keys != keys {
		if err := input.prepare(); err != nil {
			return err
		}
	}
	value, valid, err := input.floating.sample(c.state.scaled)
	if err != nil || !valid {
		return err
	}
	switch c.life.kind {
	case "NiPSysEmitterDeclinationCtlr":
		return c.named.setDeclination(value)
	case "NiPSysEmitterDeclinationVarCtlr":
		return c.named.setDeclinationVariation(value)
	case "NiPSysEmitterInitialRadiusCtlr":
		return c.named.setInitialRadius(value)
	case "NiPSysEmitterPlanarAngleCtlr":
		return c.named.setPlanarAngle(value)
	}
	if field, ok := currentEmitterFloatFields[c.life.kind]; ok {
		return c.named.setEmitterFloat(field, value)
	}
	return unsupportedCurrent("Emitter Float has no qualified raw setter for %s", c.life.kind)
}
