// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
)

type currentLegacyParticleRotationProcess interface {
	CurrentLegacyParticlePi() (float32, error)
	CurrentLegacyParticleTwoPi() (float32, error)
	CurrentLegacyParticleRotationAngle(at, last, speed, decoded float32) (float32, error)
	Random() *graphicscrt.Stream
}

func (p *currentLegacyParticleModifier) legacyRotationProcess() (currentLegacyParticleRotationProcess, error) {
	if p.controller == nil || p.controller.target == nil {
		return nil, unsupportedCurrent("old Rotation has no executing particle process")
	}
	tree := currentAVNamespace(p.controller.target)
	if tree != nil {
		if process, ok := tree.pathBankProcess.(currentLegacyParticleRotationProcess); ok {
			return process, nil
		}
	}
	return nil, unsupportedCurrent("old Rotation has no executing particle process capability")
}

func (p *currentLegacyParticleModifier) legacyRotationStorage() (*currentLegacyParticleData, error) {
	if err := p.controller.legacyParticleUpdateReceiver(); err != nil {
		return nil, err
	}
	data, err := legacyParticleUpdateData(p.controller.target)
	if err != nil || data == nil {
		return nil, err
	}
	values, err := legacyParticleDataReceiver(data)
	if err != nil || values.arrays.Rotations == nil {
		return nil, err
	}
	return values, nil
}

func (p *currentLegacyParticleModifier) updateLegacyParticleRotation(at float32, row *currentLegacyParticleDescription) error {
	values, err := p.legacyRotationStorage()
	if err != nil || values == nil {
		return err
	}
	rotations := values.arrays.Rotations
	if err := legacyParticleKnown(row, 1<<10, "rotation index"); err != nil {
		return err
	}
	index := int(row.description.Code)
	if index >= len(rotations) || index*4+3 >= values.rotationWords {
		return unsupportedCurrent("legacy particle rotation has no quaternion storage")
	}
	decoded, err := pc24.LegacyParticleAngleAxisFinite(rotations[index], func() (float32, error) {
		process, err := p.legacyRotationProcess()
		if err != nil {
			return 0, err
		}
		return process.CurrentLegacyParticlePi()
	})
	if err != nil {
		return err
	}

	process, err := p.legacyRotationProcess()
	if err != nil {
		return err
	}
	if err := legacyParticleKnown(row, 1<<8, "rotation time"); err != nil {
		return err
	}
	angle, err := process.CurrentLegacyParticleRotationAngle(at, row.description.LastUpdate, p.rotation.Speed, decoded[0])
	if err != nil {
		return err
	}
	if err := legacyParticleKnown(row, 1<<10, "updated rotation index"); err != nil {
		return err
	}
	return writeLegacyParticleRotation(rotations, int(row.description.Code), angle, row)
}

func (p *currentLegacyParticleModifier) initializeLegacyParticleRotation(row *currentLegacyParticleDescription) error {
	values, err := p.legacyRotationStorage()
	if err != nil || values == nil {
		return err
	}
	rotations := values.arrays.Rotations
	if row == nil {
		return unsupportedCurrent("legacy particle rotation has no description")
	}
	if p.rotation.RandomAxis == 0 {
		row.axis.X, row.known = p.rotation.Axis.X, row.known|1<<3
		row.axis.Y, row.known = p.rotation.Axis.Y, row.known|1<<4
		row.axis.Z, row.known = p.rotation.Axis.Z, row.known|1<<5
	} else {
		process, err := p.legacyRotationProcess()
		if err != nil {
			return err
		}
		random := process.Random()
		draw, err := legacyParticleRandomFor(random, "random axis polar angle", "rotation")
		if err != nil {
			return err
		}
		pi, err := process.CurrentLegacyParticlePi()
		if err != nil {
			return err
		}
		if !finite32(pi) {
			return unsupportedCurrent("legacy particle rotation: pi must be finite")
		}
		reciprocal := float64(math.Float32frombits(0x38000100))
		polar := currentX87Mul(currentX87Mul(draw, float64(pi)), reciprocal)
		if math.IsNaN(polar) || math.IsInf(polar, 0) || math.Abs(polar) >= 0x1p63 {
			return unsupportedCurrent("legacy particle rotation: polar angle exceeds x87 range")
		}
		z, radius := particlemath.RotationPolar(polar)
		if !finite32(z) || !finite32(radius) {
			return unsupportedCurrent("legacy particle rotation: invalid polar components")
		}
		draw, err = legacyParticleRandomFor(random, "random axis azimuth", "rotation")
		if err != nil {
			return err
		}
		twoPi, err := process.CurrentLegacyParticleTwoPi()
		if err != nil {
			return err
		}
		if !finite32(twoPi) {
			return unsupportedCurrent("legacy particle rotation: two pi must be finite")
		}
		azimuth := currentX87Mul(draw, float64(twoPi))
		row.axis.Z, row.known = z, row.known|1<<5
		azimuth = currentX87Mul(azimuth, reciprocal)
		if math.IsNaN(azimuth) || math.IsInf(azimuth, 0) || math.Abs(azimuth) >= 0x1p63 {
			return unsupportedCurrent("legacy particle rotation: azimuth exceeds x87 range")
		}
		x := particlemath.RotationAzimuthCos(azimuth, radius)
		if !finite32(x) {
			return unsupportedCurrent("legacy particle rotation: invalid axis X")
		}
		row.axis.X, row.known = x, row.known|1<<3
		y := particlemath.RotationAzimuthSin(azimuth, radius)
		if !finite32(y) {
			return unsupportedCurrent("legacy particle rotation: invalid axis Y")
		}
		row.axis.Y, row.known = y, row.known|1<<4
	}
	if err := legacyParticleKnown(row, 1<<10, "legacy particle rotation: missing rotation index"); err != nil {
		return err
	}
	return writeLegacyParticleRotation(rotations, int(row.description.Code), 0, row)
}

func writeLegacyParticleRotation(rotations [][4]float32, index int, angle float32, row *currentLegacyParticleDescription) error {
	half := float32(currentX87Mul(float64(angle), .5))
	if !finite32(half) || math.Abs(float64(half)) >= 0x1p63 {
		return unsupportedCurrent("legacy particle rotation: quaternion angle exceeds x87 range")
	}
	sin, cos := pc24.SinCos(float64(half))
	if !finite32(sin) || !finite32(cos) {
		return unsupportedCurrent("legacy particle rotation: quaternion requires x87 support")
	}
	if index < 0 || index >= len(rotations) {
		return unsupportedCurrent("legacy particle rotation: quaternion destination is missing")
	}
	q := &rotations[index]
	q[0] = cos
	axes := [...]string{"axis X", "axis Y", "axis Z"}
	for component := 0; component < 3; component++ {
		if err := legacyParticleKnown(row, 1<<uint(component+3), axes[component]); err != nil {
			return err
		}
		var value float32
		switch component {
		case 0:
			value = row.axis.X
		case 1:
			value = row.axis.Y
		case 2:
			value = row.axis.Z
		}
		if !finite32(value) {
			return unsupportedCurrent("old Rotation %s exceeds its qualified finite domain", axes[component])
		}
		q[component+1] = float32(currentX87Mul(float64(sin), float64(value)))
	}
	return nil
}
