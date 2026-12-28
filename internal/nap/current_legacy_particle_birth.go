// SPDX-License-Identifier: MIT
package nap

import (
	"math"
	"slices"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/particlemath"
)

func legacyParticleRandom(random *graphicscrt.Stream, operation string) (float64, error) {
	return legacyParticleRandomFor(random, operation, "birth")
}

func legacyParticleRandomFor(random *graphicscrt.Stream, operation, kind string) (float64, error) {
	if random == nil {
		return 0, unsupportedCurrent("legacy particle %s: %s requires the shared graphics random stream", kind, operation)
	}
	cursor, known := random.Begin()
	if !known {
		return 0, unsupportedCurrent("legacy particle %s: %s requires initialized graphics random state", kind, operation)
	}
	value := cursor.Draw()
	if !cursor.Commit() {
		return 0, unsupportedCurrent("legacy particle %s: %s lost the graphics random stream position", kind, operation)
	}
	return float64(value), nil
}

func (c *currentTimeController) birthLegacyParticle(at, previous float32, rotation [9]float32, translation NIFVec3, issuer *EffectIssuer, random *graphicscrt.Stream) (*currentLegacyParticleDescription, error) {
	p := c.legacyParticle
	if previous > at {
		previous = float32(currentX87Sub(float64(previous),
			currentX87Mul(currentX87Sub(float64(c.clock.Stop), float64(c.clock.Start)), float64(c.clock.Frequency))))
	}
	data, err := legacyParticleUpdateData(c.target)
	if err != nil {
		return nil, err
	}
	values, err := legacyParticleDataReceiver(data)
	if err != nil {
		return nil, err
	}
	rowIndex := int(p.values.NumValid)
	if !p.allocated || rowIndex >= len(p.rows) {
		return nil, unsupportedCurrent("legacy particle birth: description row is missing")
	}
	row := &p.rows[rowIndex]
	row.description.Code = values.active
	row.known |= 1 << 10
	if err := legacyParticleSetActive(data, values.active+1); err != nil {
		return nil, err
	}
	p.values.NumValid++
	v := data.value
	normals, colors := v.Normals != nil, v.VertexColors != nil
	radii, sizes := values.arrays.Radii != nil, values.arrays.Sizes != nil

	oneRand := float64(math.Float32frombits(0x38000100))
	twoRand := float64(math.Float32frombits(0x38800100))
	draw, err := legacyParticleRandom(random, "emission age")
	if err != nil {
		return nil, err
	}
	age := float32(currentX87Mul(currentX87Mul(draw, currentX87Sub(float64(at), float64(previous))), oneRand))
	draw, err = legacyParticleRandom(random, "emission speed")
	if err != nil {
		return nil, err
	}
	speed := float32(currentX87Add(currentX87Mul(currentX87Sub(currentX87Mul(draw, oneRand), .5),
		float64(p.values.SpeedVariation)), float64(p.values.Speed)))
	draw, err = legacyParticleRandom(random, "emission declination")
	if err != nil {
		return nil, err
	}
	decl := float32(currentX87Add(currentX87Mul(currentX87Sub(currentX87Mul(draw, twoRand), 1),
		float64(p.values.DeclinationVariation)), float64(p.values.Declination)))
	draw, err = legacyParticleRandom(random, "emission planar angle")
	if err != nil {
		return nil, err
	}
	planar := currentX87Add(currentX87Mul(currentX87Sub(currentX87Mul(draw, twoRand), 1),
		float64(p.values.PlanarAngleVariation)), float64(p.values.PlanarAngle))

	if !finite32(speed) || !finite32(decl) || math.IsNaN(planar) || math.IsInf(planar, 0) ||
		math.Abs(float64(decl)) >= 0x1p63 || math.Abs(planar) >= 0x1p63 {
		return nil, unsupportedCurrent("legacy particle birth: invalid angles for x87 velocity calculation")
	}
	x, y, z := particlemath.VelocityPC24(decl, planar, speed)
	if !finite32(x) || !finite32(y) || !finite32(z) {
		return nil, unsupportedCurrent("legacy particle birth: x87 velocity calculation is unavailable")
	}
	row.description.Velocity.X, row.known = x, row.known|1<<0
	row.description.Velocity.Y, row.known = y, row.known|1<<1
	row.description.Age, row.known = age, row.known|1<<6
	row.description.Velocity.Z, row.known = z, row.known|1<<2
	draw, err = legacyParticleRandom(random, "emission lifespan")
	if err != nil {
		return nil, err
	}
	row.description.Lifespan = float32(currentX87Add(currentX87Mul(currentX87Sub(currentX87Mul(draw, oneRand), .5),
		float64(p.values.LifetimeVariation)), float64(p.values.Lifetime)))
	row.known |= 1 << 7
	row.description.Generation, row.known = 0, row.known|1<<9
	if issuer == nil || issuer.next.Load() < 1 {
		return nil, unsupportedCurrent("legacy particle birth: initial axis is missing")
	}
	axis := issuer.ConstructionProfile().PlaneNormal
	row.axis.X, row.known = axis.X, row.known|1<<3
	row.axis.Y, row.known = axis.Y, row.known|1<<4
	row.axis.Z, row.known = axis.Z, row.known|1<<5
	draw, err = legacyParticleRandom(random, "emission offset y")
	if err != nil {
		return nil, err
	}
	u6 := float32(currentX87Mul(draw, oneRand))
	draw, err = legacyParticleRandom(random, "emission offset x")
	if err != nil {
		return nil, err
	}
	u7 := float32(currentX87Mul(draw, oneRand))
	draw, err = legacyParticleRandom(random, "emission offset z")
	if err != nil {
		return nil, err
	}
	zWide := currentX87Mul(currentX87Sub(currentX87Mul(draw, oneRand), .5), float64(p.values.EmitterDimensions.Z))
	x = float32(currentX87Mul(currentX87Sub(float64(u7), .5), float64(p.values.EmitterDimensions.X)))
	y = float32(currentX87Mul(currentX87Sub(float64(u6), .5), float64(p.values.EmitterDimensions.Y)))
	z = float32(zWide)
	index := int(row.description.Code)
	if v.Vertices == nil || index >= len(v.Vertices) || index >= int(v.VertexCount) {
		return nil, unsupportedCurrent("legacy particle birth: particle index exceeds vertex storage")
	}
	if err := data.writeVertices(func(a []NIFVec3) error {
		a[index].X, a[index].Y, a[index].Z = x, y, z
		return nil
	}); err != nil {
		return nil, err
	}
	if p.emitter != nil {
		row.description.Velocity = currentTextureMatrixVector(rotation, row.description.Velocity)
		point := currentTextureMatrixVector(rotation, v.Vertices[index])

		v.Vertices[index].X = float32(currentX87Add(float64(translation.X), float64(point.X)))
		v.Vertices[index].Y = float32(currentX87Add(float64(point.Y), float64(translation.Y)))
		v.Vertices[index].Z = float32(currentX87Add(float64(point.Z), float64(translation.Z)))
	}
	if normals {
		if index >= len(v.Normals) {
			return nil, unsupportedCurrent("legacy particle birth: normal is missing")
		}
		if err := data.writeNormals(func(a []NIFVec3) error {
			a[index] = p.values.InitialNormal
			return nil
		}); err != nil {
			return nil, err
		}
	}
	if colors {
		if index >= len(v.VertexColors) {
			return nil, unsupportedCurrent("legacy particle birth: color is missing")
		}

		if !data.private && data.modified&currentGeometryColors == 0 {
			v.VertexColors = slices.Clone(v.VertexColors)
		}
		data.modified |= currentGeometryColors
		v.VertexColors[index] = p.values.InitialColor
	}
	if radii {
		if index >= len(values.arrays.Radii) {
			return nil, unsupportedCurrent("legacy particle birth: radius is missing")
		}
		values.arrays.Radii[index] = p.values.InitialSize
	}
	if sizes {
		if index >= len(values.arrays.Sizes) {
			return nil, unsupportedCurrent("legacy particle birth: size is missing")
		}
		values.arrays.Sizes[index] = 1
	}

	row.description.LastUpdate = float32(currentX87Sub(float64(at), float64(row.description.Age)))
	row.known |= 1 << 8
	if err := p.modifiers[1].initializeLegacyParticle(row); err != nil {
		return nil, err
	}
	return row, nil
}

func (head *currentLegacyParticleModifier) initializeLegacyParticle(row *currentLegacyParticleDescription) error {
	seen := make(map[*currentLegacyParticleModifier]bool)
	for p := head; p != nil; p = p.next {
		if seen[p] {
			return unsupportedCurrent("old particle Modifier.v48 reached a Next cycle after Birth stores")
		}
		seen[p] = true
		if p.life.terminal || p.life.snapshot && (p.controller == nil || !legacyParticleExecutes(p.controller.target)) || !p.loaded || !p.linked || p.nextRetainPending {
			return unsupportedCurrent("legacy particle birth requires an initialized modifier")
		}
		switch p.life.kind {
		case "NiParticleRotation":
			if p.rotation == nil {
				return unsupportedCurrent("old particle Rotation.v48 lost its physical suffix")
			}
			if err := p.initializeLegacyParticleRotation(row); err != nil {
				return err
			}
		case "NiParticleGrowFade":
			if p.growFade == nil {
				return unsupportedCurrent("old particle GrowFade.v48 lost its physical suffix")
			}
		case "NiParticleColorModifier", "NiGravity", "NiParticleBomb":
		default:
			return unsupportedCurrent("old particle Modifier.v48 reached unqualified receiver %s", p.life.kind)
		}
	}
	return nil
}
