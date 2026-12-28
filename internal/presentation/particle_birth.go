// SPDX-License-Identifier: MIT

package presentation

import (
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
	"errors"
	"math"
)

type birthSlot struct {
	at                  uint16
	position            nap.NIFVec3
	description         nap.NIFParticleDescription
	radius, angle, spin float32
	axis                nap.NIFVec3
}

type volumeBirth struct {
	slots       []birthSlot
	base, added uint16
	draws       int
	rotations   []*nap.NIFParticleRotation
	kind        string
	process     *ParticleProcess
}

func finiteBirth(x float32) bool { return !math.IsInf(float64(x), 0) && !math.IsNaN(float64(x)) }
func (b *volumeBirth) vary(c *graphicscrt.Cursor, reciprocal, center, variation, base float32) float32 {
	b.draws++
	return particleBirthVary(c.Draw(), reciprocal, center, variation, base)
}
func particleBirthVary(draw uint16, reciprocal, center, variation, base float32) float32 {
	n := float32(draw)
	return float32(float32(float32(float32(n*reciprocal)-center)*variation) + base)
}
func (b *volumeBirth) coordinate(c *graphicscrt.Cursor, reciprocal, dimension float32) float32 {
	b.draws++
	return float32(float32(float32(float32(c.Draw())*reciprocal)-.5) * dimension)
}

func (b *volumeBirth) position(c *graphicscrt.Cursor, p *nap.NIFVolumeEmitter, reciprocal float32) (x, y, z float32, err error) {
	switch b.kind {
	case "NiPSysBoxEmitter":
		y = b.coordinate(c, reciprocal, p.Dimensions.Y)
		x = b.coordinate(c, reciprocal, p.Dimensions.X)
		z = b.coordinate(c, reciprocal, p.Dimensions.Z)
	case "NiPSysSphereEmitter":
		x, y, z, err = b.spherePosition(c, p.Dimensions.X, reciprocal)
		if err != nil {
			return 0, 0, 0, err
		}
	case "NiPSysCylinderEmitter":

		b.draws++
		radius := float32(float32(float32(c.Draw())*p.Dimensions.X) * reciprocal)
		b.draws++
		angleDraw := float32(c.Draw())
		globals, ok := b.process.Globals()
		if !ok {
			return 0, 0, 0, errors.New("cylinder birth has no process globals")
		}
		angle := float32(float32(angleDraw*globals.TwoPi) * reciprocal)
		if !finiteBirth(angle) || math.Abs(float64(angle)) >= 0x1p63 {
			return 0, 0, 0, errors.New("cylinder angle outside the x87 FSINCOS argument domain")
		}
		sin, cos := particlemath.SinCos(angle)
		x, y = float32(cos*radius), float32(sin*radius)
		z = b.coordinate(c, reciprocal, p.Dimensions.Y)
	default:
		return 0, 0, 0, errors.New("unqualified concrete emission volume " + b.kind)
	}
	if !finiteBirth(x) || !finiteBirth(y) || !finiteBirth(z) {
		return 0, 0, 0, errors.New("nonfinite particle volume coordinates")
	}
	return x, y, z, nil
}

func (b *volumeBirth) prepare(data *ParticleData, p *nap.NIFVolumeEmitter, at float32, offsets []float32, frame lsystem.DefinitionTransform, c *graphicscrt.Cursor) error {
	return b.prepareEmitter(data, &p.NIFEmitterParameters, at, offsets, c, func(position, velocity *[3]float32) error {
		return b.volumePosition(c, p, frame, position, velocity)
	})
}

func (b *volumeBirth) volumePosition(c *graphicscrt.Cursor, p *nap.NIFVolumeEmitter, frame lsystem.DefinitionTransform, position, velocity *[3]float32) error {
	x, y, z, err := b.position(c, p, math.Float32frombits(0x38000100))
	if err != nil {
		return err
	}
	if err := lsystem.ValidateInstanceTransform(frame); err != nil {
		return err
	}
	*position = lsystem.InstancePoint(frame, [3]float32{x, y, z}, lsystem.DefinitionPrecision24)
	*velocity = lsystem.RotateInstanceVector(frame.Rotation, *velocity, lsystem.DefinitionPrecision24)
	for i := range 3 {
		if !finiteBirth(position[i]) || !finiteBirth(velocity[i]) {
			return errors.New("nonfinite current emitter frame output")
		}
	}
	return nil
}

func (b *volumeBirth) prepareEmitter(data *ParticleData, p *nap.NIFEmitterParameters, at float32, offsets []float32, c *graphicscrt.Cursor, positionVelocity func(*[3]float32, *[3]float32) error) error {
	b.slots = b.slots[:0]
	b.base, b.added, b.draws = data.Base, data.Added, 0
	one, two := math.Float32frombits(0x38000100), math.Float32frombits(0x38800100)
	for _, off := range offsets {
		life := b.vary(c, one, .5, p.LifespanVariation, p.Lifespan)
		if !finiteBirth(off) || !finiteBirth(life) {
			return errors.New("nonfinite particle life or offset")
		}
		if off > life {
			continue
		}
		if b.added == 0 {
			b.base = data.Active
		}
		n := uint32(b.base) + uint32(b.added)
		if n >= uint32(data.Source.Geometry.VertexCount) {
			return nil
		}
		if int(n) >= len(data.Positions) || int(n) >= len(data.Descriptions) {
			return errors.New("volume birth lacks native position or description storage")
		}
		if !finiteBirth(at) {
			return errors.New("nonfinite particle system clock")
		}
		slot := birthSlot{at: uint16(n), position: data.Positions[n], description: data.Descriptions[n]}
		speed := b.vary(c, one, .5, p.SpeedVariation, p.Speed)
		decl := b.vary(c, two, 1, p.DeclinationVariation, p.Declination)
		planar := b.vary(c, two, 1, p.PlanarAngleVariation, p.PlanarAngle)
		if !finiteBirth(speed) || !finiteBirth(decl) || !finiteBirth(planar) || math.Abs(float64(decl)) >= 0x1p63 || math.Abs(float64(planar)) >= 0x1p63 {
			return errors.New("particle velocity outside the x87 FSIN/FCOS argument domain")
		}
		vx, vy, vz := particlemath.Velocity(decl, planar, speed)
		if !finiteBirth(vx) || !finiteBirth(vy) || !finiteBirth(vz) {
			return errors.New("particle velocity backend or finite result unavailable")
		}
		slot.description.Generation = 0
		slot.description.Age = off
		slot.description.Lifespan = life
		point := [3]float32{slot.position.X, slot.position.Y, slot.position.Z}
		velocity := [3]float32{vx, vy, vz}
		if err := positionVelocity(&point, &velocity); err != nil {
			return err
		}
		slot.position = nap.NIFVec3{X: point[0], Y: point[1], Z: point[2]}
		slot.description.Velocity = nap.NIFVec3{X: velocity[0], Y: velocity[1], Z: velocity[2]}
		if data.Radii != nil {
			slot.radius = b.vary(c, two, 1, p.RadiusVariation, p.InitialRadius)
			if !finiteBirth(slot.radius) {
				return errors.New("nonfinite particle radius")
			}
		}
		slot.description.LastUpdate = float32(at - off)
		for _, r := range b.rotations {
			if data.Axes != nil {
				slot.axis = r.Axis
				if r.RandomAxis {
					globals, ok := b.process.Globals()
					if !ok {
						return errors.New("particle rotation birth has no process globals")
					}
					b.draws += 2
					polar := float32(float32(float32(c.Draw())*globals.Pi) * one)
					azimuth := float32(float32(float32(c.Draw())*globals.TwoPi) * one)
					slot.axis.X, slot.axis.Y, slot.axis.Z = particlemath.PolarAxis(polar, azimuth)
					if !finiteBirth(slot.axis.X) || !finiteBirth(slot.axis.Y) || !finiteBirth(slot.axis.Z) {
						return errors.New("particle rotation axis backend or finite result unavailable")
					}
				}
			}
			if data.Angles != nil {
				if data.RotationSpeeds == nil {
					return errors.New("rotation angle present without its native speed storage")
				}
				slot.angle = b.vary(c, two, 1, r.AngleVariation, r.InitialAngle)
				slot.spin = b.vary(c, two, 1, r.SpeedVariation, r.InitialSpeed)
				if r.RandomSpeedSign {
					b.draws++
					if float32(float32(c.Draw())*one) <= .5 {
						slot.spin = -slot.spin
					}
				}
			}
		}
		b.slots = append(b.slots, slot)
		b.added++
	}
	return nil
}
func (b *volumeBirth) apply(data *ParticleData, p *nap.NIFVolumeEmitter) {
	b.applyEmitter(data, &p.NIFEmitterParameters)
}

func (b *volumeBirth) applyEmitter(data *ParticleData, p *nap.NIFEmitterParameters) {
	for _, s := range b.slots {
		data.Positions[s.at] = s.position
		data.Descriptions[s.at] = s.description
		if len(b.rotations) != 0 {
			if data.Axes != nil {
				data.Axes[s.at] = s.axis
			}
			if data.Angles != nil {
				data.Angles[s.at], data.RotationSpeeds[s.at] = s.angle, s.spin
			}
		}
		if data.Colors != nil {
			data.Colors[s.at] = p.InitialColor
		}
		if data.Radii != nil {
			data.Radii[s.at] = s.radius
		}
		if data.Sizes != nil {
			data.Sizes[s.at] = 1
		}
	}
	data.Base, data.Added = b.base, b.added
}
