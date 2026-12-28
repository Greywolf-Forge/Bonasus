// SPDX-License-Identifier: MIT

package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type particleModifier struct {
	source *nap.NIFRecordRange
	frame  particleWorldPair
	issue  string
	color  *nap.KFTrack
	spawn  int32
}
type particleBoundary struct {
	index   int
	buckets []lsystem.SceneBound
}

func lowerWord(current, value float32) float32 {
	if current >= value {
		return value
	}
	return current
}
func upperWord(current, value float32) float32 {
	if current <= value {
		return value
	}
	return current
}

func (s *particleBoundary) update(p *ParticleData, skip uint16) error {
	if p.Active == 0 {
		p.Bound = nap.NIFBoundingSphere{}
		s.index = 0
		return nil
	}
	if p.Sizes == nil || p.Radii == nil || p.Positions == nil {
		return errors.New("active particle bound lacks position, radius or size storage")
	}
	if skip == 0xffff {
		skip = p.Source.Geometry.VertexCount/50 + 1
	}
	count := max(1, int(int16(skip)))
	if len(s.buckets) == 0 {
		s.buckets = make([]lsystem.SceneBound, count)
	}
	step := max(1, min(count, int(p.Active)/50+1))
	first := p.Positions[0]
	lo := [3]float32{first.X, first.Y, first.Z}
	hi := lo
	for i := s.index; i < int(p.Active); i += step {
		v := p.Positions[i]
		r := float32(p.Sizes[i] * p.Radii[i])
		for j, x := range [3]float32{v.X, v.Y, v.Z} {
			lo[j] = lowerWord(lo[j], float32(x-r))
			hi[j] = upperWord(hi[j], float32(r+x))
		}
	}
	b := lsystem.SceneBound{}
	var square [3]float32
	for i := range 3 {
		b.Center[i] = float32(float32(hi[i]+lo[i]) * .5)
		d := float32(hi[i] - lo[i])
		square[i] = float32(d * d)
	}
	b.Radius = float32(float32(math.Sqrt(float64(float32(float32(square[2]+square[1])+square[0])))) * .5)
	s.buckets[s.index] = b
	clear(s.buckets[step:])
	for i := 1; i < step; i++ {
		if q := s.buckets[i]; q.Radius != 0 {
			var err error
			b, err = lsystem.MergeSceneBounds(b, q, lsystem.DefinitionPrecision24)
			if err != nil {
				return err
			}
		}
	}
	if b.Radius == 0 {
		b.Radius = float32(p.Radii[0] * p.Sizes[0])
	}
	if !finiteBirth(b.Radius) || !finiteBirth(b.Center[0]) || !finiteBirth(b.Center[1]) || !finiteBirth(b.Center[2]) {
		return errors.New("nonfinite particle bound")
	}
	p.Bound = nap.NIFBoundingSphere{Center: nap.NIFVec3{X: b.Center[0], Y: b.Center[1], Z: b.Center[2]}, Radius: b.Radius}
	s.index++
	if s.index >= step {
		s.index = 0
	}
	return nil
}
func updateParticleColor(p *ParticleData, curve *nap.KFTrack) error {
	if p.Colors == nil || p.Active == 0 {
		return nil
	}
	if curve == nil || len(curve.Keys) == 0 {
		return errors.New("active color modifier lacks keys")
	}
	keys := curve.Keys
	for i := range int(p.Active) {
		s := p.Descriptions[i]
		t := float32(s.Age / s.Lifespan)
		if !(t > keys[0].Time) {
			t = keys[0].Time
		}
		if !(t < keys[len(keys)-1].Time) {
			t = keys[len(keys)-1].Time
		}
		value := keys[0].Value
		if len(keys) > 1 {
			from := 0
			for from+1 < len(keys) && t > keys[from+1].Time {
				from++
			}
			if from+1 >= len(keys) || curve.Mode != 1 {
				return errors.New("particle color requires a qualified interpolation segment")
			}
			a, b := keys[from], keys[from+1]
			if b.Time <= a.Time {
				return errors.New("particle color times do not increase")
			}
			part := float32(float32(t-a.Time) / float32(b.Time-a.Time))
			inverse := float32(1 - part)
			for c := range 4 {
				value[c] = float32(float32(part*b.Value[c]) + float32(inverse*a.Value[c]))
			}
		}
		for _, x := range value {
			if !finiteBirth(x) {
				return errors.New("nonfinite particle color")
			}
		}
		p.Colors[i] = nap.NIFVec4{X: value[0], Y: value[1], Z: value[2], W: value[3]}
	}
	return nil
}

func (s *particleEmitter) update(t float32, reset bool) error {
	p := s.data
	if err := p.Publish(); err != nil {
		return err
	}
	if s.system == nil {
		return errors.New("particle update lacks its physical System clock owner")
	}
	if reset || t < s.system.previous {
		p.Active, p.Base, p.Added = 0, 0, 0
		s.system.previous = -math.MaxFloat32
	}

	if s.system.previous == -math.MaxFloat32 {
		s.system.previous = t
	}
	for i, m := range s.template.updates {
		r := m.source
		if r == nil || s.parent == nil {
			return errors.New("particle Update lacks its physical Modifier owner")
		}
		active, err := s.parent.GetCurrentParticleModifierActive(int32(r.Index))
		if err != nil {
			return err
		}
		if active == 0 {
			continue
		}
		switch r.Type {
		case "NiPSysBoxEmitter", "NiPSysCylinderEmitter", "NiPSysSphereEmitter", "NiPSysMeshEmitter", "NiPSysSpawnModifier":
		case "NiPSysAgeDeathModifier":
			for j := int(p.Active) - 1; j >= 0; j-- {
				d := &p.Descriptions[j]
				d.Age = float32(float32(t-d.LastUpdate) + d.Age)
				if !finiteBirth(d.Age) {
					return errors.New("nonfinite particle age")
				}
				if d.Age > d.Lifespan {
					if r.Modifier.SpawnOnDeath && m.spawn >= 0 {
						return errors.New("reached spawn-on-death requires its linked emitter")
					}
					if err := p.Remove(uint16(j)); err != nil {
						return err
					}
				}
			}
		case "NiPSysColorModifier":
			if err := updateParticleColor(p, m.color); err != nil {
				return err
			}
		case "NiPSysGrowFadeModifier":
			g := r.Modifier.Grow
			if p.Active == 0 {
				continue
			}
			if g == nil || p.Sizes == nil {
				return errors.New("active grow/fade lacks size storage or source")
			}
			for j := range int(p.Active) {
				d := &p.Descriptions[j]
				grow, fade := float32(1), float32(1)
				if d.Generation == g.GrowGeneration && d.Age < g.GrowTime && g.GrowTime != 0 {
					grow = float32(d.Age / g.GrowTime)
				}
				remaining := float32(d.Lifespan - d.Age)
				if d.Generation == g.FadeGeneration && remaining < g.FadeTime && g.FadeTime != 0 {
					fade = float32(remaining / g.FadeTime)
				}
				if fade > grow {
					fade = grow
				}
				if minimum := math.Float32frombits(0x38d1b717); fade < minimum {
					fade = minimum
				}
				if !finiteBirth(fade) {
					return errors.New("nonfinite particle grow/fade size")
				}
				p.Sizes[j] = fade
			}
		case "NiPSysPositionModifier":
			if err := p.Publish(); err != nil {
				return err
			}
			for j := range int(p.Active) {
				d := &p.Descriptions[j]
				v := &p.Positions[j]
				delta := float32(t - d.LastUpdate)
				v.X = float32(float32(delta*d.Velocity.X) + v.X)
				v.Y = float32(float32(delta*d.Velocity.Y) + v.Y)
				v.Z = float32(float32(delta*d.Velocity.Z) + v.Z)
				d.LastUpdate = t
				if !finiteBirth(v.X) || !finiteBirth(v.Y) || !finiteBirth(v.Z) {
					return errors.New("nonfinite particle position")
				}
			}
		case "NiPSysDragModifier":
			if err := s.drag(&s.template.updates[i], t); err != nil {
				return err
			}
		case "NiPSysGravityModifier":
			if err := s.gravity(&s.template.updates[i], t); err != nil {
				return err
			}
		case "NiPSysRotationModifier":
			if err := s.rotation(t); err != nil {
				return err
			}
		case "NiPSysMeshUpdateModifier":
			if p.Active != 0 {
				return errors.New("active MeshUpdate requires its owned particle Node update operator")
			}
		case "NiPSysColliderManager":
			if err := s.parent.updateCurrentColliderManager(int32(r.Index), p, t); err != nil {
				return err
			}
		case "NiPSysBoundUpdateModifier":
			if s.bounds == nil {
				s.bounds = make(map[int]*particleBoundary)
			}
			b := s.bounds[i]
			if b == nil {
				b = &particleBoundary{}
				s.bounds[i] = b
			}
			if err := b.update(p, r.Modifier.BoundSkip); err != nil {
				return err
			}
		default:
			if p.Active != 0 {
				return fmt.Errorf("particle system %d needs current %s %d", s.template.System, r.Type, r.Index)
			}
		}
	}
	s.system.previous = t
	return nil
}
