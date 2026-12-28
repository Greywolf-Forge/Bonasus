// SPDX-License-Identifier: MIT

package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

func normalizeParticle(v *[3]float32) float32 {
	length := float32(math.Sqrt(float64(float32(float32(float32(v[0]*v[0])+float32(v[1]*v[1])) + float32(v[2]*v[2])))))
	if length <= math.Float32frombits(0x358637bd) {
		*v = [3]float32{}
		return 0
	}
	inverse := float32(1 / length)
	for j := range v {
		v[j] = float32(v[j] * inverse)
	}
	return length
}

func (s *particleEmitter) gravity(mod *particleModifier, t float32) error {
	p := s.data
	if p.Active == 0 {
		return nil
	}
	g := mod.source.Modifier.Gravity
	if g == nil {
		return errors.New("active gravity lacks source")
	}
	if g.Object < 0 {
		return nil
	}
	if mod.issue != "" {
		return errors.New(mod.issue)
	}
	world, err := s.current(&mod.frame)
	if err != nil {
		return err
	}
	axis := lsystem.RotateInstanceVector(world.Rotation, [3]float32{g.Axis.X, g.Axis.Y, g.Axis.Z}, lsystem.DefinitionPrecision24)
	normalizeParticle(&axis)
	if g.ForceType > 1 {
		return fmt.Errorf("unsupported particle gravity type %d", g.ForceType)
	}
	force := float32(g.Strength * math.Float32frombits(0x3fcccccd))
	noiseScale := float32(float32(g.TurbulenceScale*g.Turbulence) * 500)
	planar, decay, noise := g.ForceType == 0, g.Decay != 0, g.Turbulence != 0
	if cap(s.velocities) < int(p.Active) {
		s.velocities = make([]nap.NIFVec3, p.Active)
	} else {
		s.velocities = s.velocities[:p.Active]
	}
	for {
		var cursor graphicscrt.Cursor
		if noise {
			if s.parent == nil || s.parent.process.Random() == nil {
				return errors.New("gravity turbulence requires established process CRT")
			}
			var ok bool
			if cursor, ok = s.parent.process.Random().Begin(); !ok {
				return errors.New("gravity turbulence requires established process CRT")
			}
		}
		for i := range int(p.Active) {
			d := &p.Descriptions[i]
			v := p.Positions[i]
			direction := axis
			attenuation := float32(1)
			var random [3]float32
			if noise {
				for j := range random {
					signed := float32(float32(float32(cursor.Draw())*math.Float32frombits(0x38800100)) - 1)
					random[j] = float32(signed * noiseScale)
				}
			}
			if planar {
				if decay {
					dot := float32(float32(v.X-world.Translation[0]) * axis[0])
					dot = float32(dot + float32(float32(v.Y-world.Translation[1])*axis[1]))
					dot = float32(dot + float32(float32(v.Z-world.Translation[2])*axis[2]))
					arg := float32(dot * g.Decay)
					if !(dot < 0) {
						arg = -arg
					}
					attenuation = particlemath.GravityExp(arg)
				}
			} else {
				direction = [3]float32{float32(world.Translation[0] - v.X), float32(world.Translation[1] - v.Y), float32(world.Translation[2] - v.Z)}
				if decay || !noise {
					distance := normalizeParticle(&direction)
					if decay {
						attenuation = particlemath.GravityExp(-float32(distance * g.Decay))
					}
				} else {
					normalizeParticle(&axis)
				}
				if decay && noise {
					direction = axis
				}
			}
			old := [3]float32{d.Velocity.X, d.Velocity.Y, d.Velocity.Z}
			elapsed := float32(t - d.LastUpdate)
			for j := range 3 {
				var impulse float32
				if noise {
					component := float32(direction[j] * force)
					if decay {
						component = float32(component * attenuation)
					}
					impulse = float32(float32(component+random[j]) * elapsed)
				} else {
					factor := elapsed
					if decay {
						factor = float32(attenuation * elapsed)
					}
					impulse = float32(float32(factor*force) * direction[j])
				}
				old[j] = float32(old[j] + impulse)
				if !finiteBirth(old[j]) {
					return errors.New("nonfinite current particle gravity")
				}
			}
			s.velocities[i] = nap.NIFVec3{X: old[0], Y: old[1], Z: old[2]}
		}
		if noise && !cursor.Commit() {
			continue
		}
		if noise {
			s.gravityDraws += uint64(p.Active) * 3
		}
		for i, v := range s.velocities {
			p.Descriptions[i].Velocity = v
		}
		return nil
	}
}
