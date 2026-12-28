// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (head *currentLegacyParticleModifier) updateLegacyParticleModifier(at float32, row *currentLegacyParticleDescription) (bool, error) {
	seen := make(map[*currentLegacyParticleModifier]bool)
	for p := head; p != nil; p = p.next {
		if seen[p] {
			return false, unsupportedCurrent("old particle Modifier.v44 reached a Next cycle after its prior stores")
		}
		seen[p] = true
		if p.life.terminal || p.life.snapshot && (p.controller == nil || !legacyParticleExecutes(p.controller.target)) || !p.loaded || !p.linked || p.nextRetainPending {
			return false, unsupportedCurrent("old particle Modifier.v44 requires its live completed receiver")
		}
		if p.life.kind == "NiParticleRotation" {
			if p.rotation == nil {
				return false, unsupportedCurrent("old particle Rotation.v44 lost its physical suffix")
			}
			if err := p.updateLegacyParticleRotation(at, row); err != nil {
				return false, err
			}
			continue
		}
		if p.growFade == nil && p.color == nil && p.gravity == nil && p.bomb == nil {
			return false, unsupportedCurrent("old particle Modifier.v44 requires its live qualified receiver")
		}
		c := p.controller
		if err := c.legacyParticleUpdateReceiver(); err != nil {
			return false, err
		}
		data, err := legacyParticleUpdateData(c.target)
		if err != nil {
			return false, err
		}
		if data == nil {
			continue
		}
		switch {
		case p.color != nil:
			err = p.updateLegacyParticleColor(row, data)
		case p.gravity != nil:
			err = p.updateLegacyParticleGravity(at, row, data)
		case p.bomb != nil:
			err = p.updateLegacyParticleBomb(at, row, data)
		}
		if err != nil {
			return false, err
		}
		if p.growFade == nil {
			continue
		}
		values, err := legacyParticleDataReceiver(data)
		if err != nil {
			return false, err
		}
		if values.arrays.Sizes == nil {
			continue
		}
		if err := legacyParticleKnown(row, 1<<9, "size generation"); err != nil {
			return false, err
		}
		grow := float32(1)
		if row.description.Generation == 0 {
			if err := legacyParticleKnown(row, 1<<6, "growth age"); err != nil {
				return false, err
			}
			if row.description.Age < p.growFade.Grow {
				grow = float32(pc24.X87Div(float64(row.description.Age), float64(p.growFade.Grow)))
			}
		}
		if err := legacyParticleKnown(row, 1<<7|1<<6, "fade interval"); err != nil {
			return false, err
		}
		remaining := float32(currentX87Sub(float64(row.description.Lifespan), float64(row.description.Age)))
		fade := float64(1)
		if row.description.Generation == c.legacyParticle.values.SpawnGenerations && remaining < p.growFade.Fade {
			fade = pc24.X87Div(float64(remaining), float64(p.growFade.Fade))
		}
		if fade > float64(grow) {
			fade = float64(grow)
		}
		minimum := float64(math.Float32frombits(0x38d1b717))
		if fade < minimum {
			fade = minimum
		}
		if err := legacyParticleKnown(row, 1<<10, "size index"); err != nil {
			return false, err
		}
		index := int(row.description.Code)
		if index >= len(values.arrays.Sizes) {
			return false, unsupportedCurrent("legacy particle index exceeds size storage")
		}
		values.arrays.Sizes[index] = float32(fade)

	}
	return true, nil
}
