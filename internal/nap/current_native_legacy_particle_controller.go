// SPDX-License-Identifier: MIT
package nap

import "fmt"

func (c *nativeInlineCopy) createLegacyParticleController(source *currentTimeController, host currentHostControllerInitialization) (*currentTimeController, error) {
	if c == nil || source == nil || source.legacyParticle == nil || source.life.kind != "NiParticleSystemController" ||
		source.life.terminal || source.life.snapshot || source.legacyParticle.memberRetainPending != 0 || source.legacyParticle.nextRetainPending {
		return nil, unsupportedCurrent("legacy particle copy: controller source is unavailable")
	}
	if c.legacyParticleCopying[source] {
		return nil, unsupportedCurrent("native old ParticleSystemController direct Copy reached a cyclic Next")
	}
	issuer, err := c.legacyParticleIssuer()
	if err != nil {
		return nil, err
	}
	fresh := newCurrentLegacyParticleController(issuer.ConstructionProfile())
	host.applyFresh(fresh)
	frame := &currentLegacyParticleNativeFrame{source: source, copied: fresh, phase: "time-copy"}
	c.legacyParticleFrames[fresh] = frame
	c.legacyParticleCopying[source] = true
	defer delete(c.legacyParticleCopying, source)
	if err := copyNativeCurrentTimeController(source, fresh, c); err != nil {
		return fresh, err
	}
	frame.phase = "controller-scalars"
	from, to := source.legacyParticle, fresh.legacyParticle
	a, b := &from.values, &to.values

	b.Speed, b.SpeedVariation = a.Speed, a.SpeedVariation
	b.Declination, b.DeclinationVariation = a.Declination, a.DeclinationVariation
	b.PlanarAngle, b.PlanarAngleVariation = a.PlanarAngle, a.PlanarAngleVariation
	b.InitialNormal, b.InitialColor = a.InitialNormal, a.InitialColor
	b.InitialSize, b.EmitStart, b.EmitStop = a.InitialSize, a.EmitStart, a.EmitStop
	b.Reset = a.Reset
	b.BirthRate, b.Lifetime, b.LifetimeVariation = a.BirthRate, a.Lifetime, a.LifetimeVariation
	b.UseBirthRate, b.SpawnOnDeath = a.UseBirthRate, a.SpawnOnDeath
	b.EmitterDimensions = a.EmitterDimensions
	b.SpawnGenerations, b.PercentageSpawned = a.SpawnGenerations, a.PercentageSpawned
	b.SpawnMultiplier = a.SpawnMultiplier
	b.SpawnSpeedChaos, b.SpawnDirectionChaos = a.SpawnSpeedChaos, a.SpawnDirectionChaos
	b.NumParticles, b.NumValid, to.runtimeB4 = a.NumParticles, a.NumValid, from.runtimeB4
	to.rows = make([]currentLegacyParticleDescription, int(a.NumParticles))
	to.allocated = true
	for row := 0; row < int(from.values.NumValid); row++ {
		if err := frame.copyDescription(row); err != nil {
			return fresh, err
		}
	}
	for index := range from.modifiers {
		frame.phase = fmt.Sprintf("modifier-%d", index)
		var mapped *currentLegacyParticleModifier
		if from.modifiers[index] != nil {
			mapped, err = c.directLegacyParticleModifier(from.modifiers[index])
			if err != nil {
				return fresh, err
			}
		}
		if err := fresh.setLegacyParticleModifier(index, mapped); err != nil {
			return fresh, err
		}
	}
	frame.phase = "controller-bound"
	b.StaticTargetBound = a.StaticTargetBound
	to.boundCenter, to.boundRadius = from.boundCenter, from.boundRadius

	if err := frame.copyTargetData(issuer, c); err != nil {
		return fresh, err
	}
	fresh.loaded, fresh.linked = true, true
	delete(c.legacyParticleFrames, fresh)
	return fresh, nil
}

func (f *currentLegacyParticleNativeFrame) copyDescription(index int) error {
	from, to := f.source.legacyParticle, f.copied.legacyParticle
	f.descriptionIndex = index

	order := [...]uint16{6, 8, 7, 3, 4, 5, 0, 1, 2, 9, 10}
	for _, bit := range order {
		f.descriptionBit = bit
		f.phase = "description-read"
		if from.bufferDeleteReached || !from.allocated || index >= len(from.rows) || from.rows[index].known&(1<<bit) == 0 {
			return unsupportedCurrent("legacy particle copy: row %d field %d is unknown", index, bit)
		}
		a := &from.rows[index]
		f.phase = "description-store"
		if index >= len(to.rows) {
			return unsupportedCurrent("legacy particle copy: row %d exceeds destination capacity", index)
		}
		b := &to.rows[index]
		switch bit {
		case 6:
			b.description.Age = a.description.Age
		case 8:
			b.description.LastUpdate = a.description.LastUpdate
		case 7:
			b.description.Lifespan = a.description.Lifespan
		case 3:
			b.axis.X = a.axis.X
		case 4:
			b.axis.Y = a.axis.Y
		case 5:
			b.axis.Z = a.axis.Z
		case 0:
			b.description.Velocity.X = a.description.Velocity.X
		case 1:
			b.description.Velocity.Y = a.description.Velocity.Y
		case 2:
			b.description.Velocity.Z = a.description.Velocity.Z
		case 9:
			b.description.Generation = a.description.Generation
		case 10:
			b.description.Code = a.description.Code
		}
		b.known |= 1 << bit
	}
	return nil
}

func (c *nativeInlineCopy) processLegacyParticleController(source *currentTimeController) error {
	p := source.legacyParticle
	if p == nil || source.life.terminal || source.life.snapshot {
		return unsupportedCurrent("native old Particle Process lacks its physical suffix")
	}
	fresh := c.controllerCopies[source]
	if p.emitter != nil {
		mapped, err := c.controllerTarget(p.emitter)
		if err != nil {
			return err
		}
		if fresh == nil || fresh.legacyParticle == nil {
			return unsupportedCurrent("legacy particle copy: controller mapping is missing for the emitter")
		}
		if mapped == nil {
			mapped = p.emitter
		}
		fresh.legacyParticle.emitter = mapped
	}
	return c.processLegacyParticleModifier(p.modifiers[1])
}
