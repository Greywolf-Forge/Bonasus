// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentParticleEmitterDeclination interface {
	GetCurrentParticleEmitterDeclination(record int32) (float32, error)
	SetCurrentParticleEmitterDeclination(record int32, value float32) error
}

type CurrentParticleEmitterPlanarAngle interface {
	GetCurrentParticleEmitterPlanarAngle(record int32) (float32, error)
	SetCurrentParticleEmitterPlanarAngle(record int32, value float32) error
}

func (c *currentNamedModifier) setDeclination(value float32) error {
	if c == nil {
		return errors.New("CURRENT Declination has no named controller body")
	}
	if c.ownerIssue != nil {
		return c.ownerIssue
	}
	if c.cachedController != nil {
		return unsupportedCurrent("Declination cached +3C contains a controller after native clone-map miss")
	}
	if c.cached == nil {
		return unsupportedCurrent("Declination reaches NULL cached Modifier +3C")
	}
	owner, ok := c.cached.owner.(CurrentParticleEmitterDeclination)
	if !ok {
		return unsupportedCurrent("Declination lacks its physical Emitter+20 owner")
	}
	return owner.SetCurrentParticleEmitterDeclination(c.cached.record, value)
}

func (c *currentNamedModifier) setPlanarAngle(value float32) error {
	if c == nil {
		return errors.New("CURRENT PlanarAngle has no named controller body")
	}
	if c.ownerIssue != nil {
		return c.ownerIssue
	}
	if c.cachedController != nil {
		return unsupportedCurrent("PlanarAngle cached +3C contains a controller after native clone-map miss")
	}
	if c.cached == nil {
		return unsupportedCurrent("PlanarAngle reaches NULL cached Modifier +3C")
	}
	owner, ok := c.cached.owner.(CurrentParticleEmitterPlanarAngle)
	if !ok {
		return unsupportedCurrent("PlanarAngle lacks its physical Emitter+28 owner")
	}
	return owner.SetCurrentParticleEmitterPlanarAngle(c.cached.record, value)
}
