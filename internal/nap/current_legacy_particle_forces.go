// SPDX-License-Identifier: MIT
package nap

import (
	"math"
	"slices"

	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
)

type currentLegacyParticleColor struct {
	data       CurrentKeyDataSlot
	first, end float32
}

func (p *currentLegacyParticleColor) set(data CurrentKeyDataReference) error {
	if !data.IsNull() && data.Kind() != "NiColorData" {
		return unsupportedCurrent("old Color Modifier requires physical ColorData")
	}
	if err := p.data.Set(data); err != nil {
		return err
	}
	p.first, p.end = 0, 0
	track, err := data.Track()
	if err != nil {
		return err
	}
	if track != nil && len(track.Keys) != 0 {
		p.first, p.end = track.Keys[0].Time, track.Keys[len(track.Keys)-1].Time
	}
	return nil
}

func (p *currentLegacyParticleModifier) updateLegacyParticleColor(row *currentLegacyParticleDescription, data *CurrentGeometryData) error {
	if data.value == nil || data.value.VertexColors == nil {
		return nil
	}
	if err := legacyParticleKnown(row, 1<<6|1<<7, "color age and lifespan"); err != nil {
		return err
	}
	at := float32(pc24.X87Div(float64(row.description.Age), float64(row.description.Lifespan)))
	if !(at > p.color.first) {
		at = p.color.first
	}
	if !(at < p.color.end) {
		at = p.color.end
	}
	track, err := p.color.data.Borrow().Track()
	if err != nil {
		return err
	}
	if track == nil || len(track.Keys) == 0 {
		return unsupportedCurrent("legacy particle color keys require loaded color data")
	}
	color, err := sampleLegacyColorKeys(track, at)
	if err != nil {
		return err
	}
	for j, v := range color {
		if v < 0 {
			color[j] = 0
		} else if v > 1 {
			color[j] = 1
		}
	}
	if err := legacyParticleKnown(row, 1<<10, "color index"); err != nil {
		return err
	}
	index := int(row.description.Code)
	if index >= len(data.value.VertexColors) {
		return unsupportedCurrent("legacy particle index exceeds color storage")
	}
	if !data.private && data.modified&currentGeometryColors == 0 {
		data.value.VertexColors = slices.Clone(data.value.VertexColors)
	}
	data.modified |= currentGeometryColors
	data.value.VertexColors[index] = NIFVec4{X: color[0], Y: color[1], Z: color[2], W: color[3]}
	return nil
}

func sampleLegacyColorKeys(track *KFTrack, at float32) (out [4]float32, err error) {
	keys := track.Keys
	value := func(j int) [4]float32 {
		return [4]float32{keys[j].Value[0], keys[j].Value[1], keys[j].Value[2], keys[j].Value[3]}
	}
	if len(keys) == 1 {
		return value(0), nil
	}
	last, next := 0, 1
	for next < len(keys) && at > keys[next].Time {
		last, next = last+1, next+1
	}
	if next == len(keys) {
		return out, unsupportedCurrent("legacy particle time exceeds the last color key")
	}
	factor := float32(pc24.X87Div(currentX87Sub(float64(at), float64(keys[last].Time)),
		currentX87Sub(float64(keys[next].Time), float64(keys[last].Time))))
	switch track.Mode {
	case 1:
		inverse := float32(currentX87Sub(1, float64(factor)))
		left, right := value(last), value(next)
		for j := range out {
			a := float32(currentX87Mul(float64(left[j]), float64(inverse)))
			b := float32(currentX87Mul(float64(right[j]), float64(factor)))
			out[j] = float32(currentX87Add(float64(b), float64(a)))
		}
	case 5:
		if factor < 1 {
			out = value(last)
		} else {
			out = value(next)
		}
	default:
		return out, unsupportedCurrent("old Color Modifier key mode %d has no reached interpolation", track.Mode)
	}
	return out, nil
}

func legacyParticleExp(argument float64) (particlemath.GravityRegister, error) {
	if math.IsNaN(argument) || math.IsInf(argument, 0) || argument > 256 {
		return particlemath.GravityRegister{}, unsupportedCurrent("old particle force decay %g is outside its finite exponent", argument)
	}
	factor := particlemath.GravityExpRegister(argument)
	if !factor.Finite() {
		return factor, unsupportedCurrent("old particle force lacks a finite PC24 exponent")
	}
	return factor, nil
}

func legacyParticleLength(x, y, z float64) float64 {
	return pc24.Sqrt(currentX87Add(currentX87Add(currentX87Mul(z, z), currentX87Mul(y, y)), currentX87Mul(x, x)))
}

func legacyParticlePosition(row *currentLegacyParticleDescription, data *CurrentGeometryData, point string) (NIFVec3, error) {
	if err := legacyParticleKnown(row, 1<<10, point); err != nil {
		return NIFVec3{}, err
	}
	index := int(row.description.Code)
	if data.value == nil || index >= len(data.value.Vertices) {
		return NIFVec3{}, unsupportedCurrent("old particle force Code reached an unavailable vertex at %s", point)
	}
	return data.value.Vertices[index], nil
}

func (p *currentLegacyParticleModifier) updateLegacyParticleGravity(at float32, row *currentLegacyParticleDescription, data *CurrentGeometryData) error {
	const scale = float32(1.6)
	g := p.gravity
	var x, y, z float32
	if g.Type == 1 {
		v, err := legacyParticlePosition(row, data, "force point gravity position")
		if err != nil {
			return err
		}
		dx := currentX87Sub(float64(g.Position.X), float64(v.X))
		dy := currentX87Sub(float64(g.Position.Y), float64(v.Y))
		dz := float64(float32(currentX87Sub(float64(g.Position.Z), float64(v.Z))))
		length := legacyParticleLength(dx, dy, dz)
		if length != 0 {
			inverse := pc24.X87Div(1, length)
			dx, dy = currentX87Mul(dx, inverse), currentX87Mul(dy, inverse)
			dz = float64(float32(currentX87Mul(dz, inverse)))
		}
		factor := float64(1)
		if g.Decay != 0 {
			e, err := legacyParticleExp(-currentX87Mul(length, float64(g.Decay)))
			if err != nil {
				return err
			}
			factor = float64(e.Float32())
		}
		force := float64(g.Force)
		sx := float32(currentX87Mul(float64(float32(currentX87Mul(dx, factor))), force))
		sy := float32(currentX87Mul(currentX87Mul(dy, factor), force))
		x = float32(currentX87Mul(float64(sx), float64(scale)))
		y = float32(currentX87Mul(float64(sy), float64(scale)))
		z = float32(currentX87Mul(currentX87Mul(currentX87Mul(dz, factor), force), float64(scale)))
	} else {
		factor := particlemath.GravityExpRegister(0)
		if g.Decay != 0 {
			v, err := legacyParticlePosition(row, data, "force directional gravity position")
			if err != nil {
				return err
			}
			dot := currentX87Add(currentX87Add(
				currentX87Mul(currentX87Sub(float64(g.Position.Z), float64(v.Z)), float64(g.Direction.Z)),
				currentX87Mul(currentX87Sub(float64(g.Position.Y), float64(v.Y)), float64(g.Direction.Y))),
				currentX87Mul(currentX87Sub(float64(g.Position.X), float64(v.X)), float64(g.Direction.X)))
			argument := currentX87Mul(dot, float64(g.Decay))
			if !(dot < 0) {
				argument = -argument
			}
			if factor, err = legacyParticleExp(argument); err != nil {
				return err
			}
		}
		force := float64(g.Force)
		sx := float32(currentX87Mul(float64(factor.Mul(float64(g.Direction.X)).Float32()), force))
		sy := float32(currentX87Mul(float64(factor.Mul(float64(g.Direction.Y)).Float32()), force))
		x = float32(currentX87Mul(float64(sx), float64(scale)))
		y = float32(currentX87Mul(float64(sy), float64(scale)))
		z = factor.Mul(float64(g.Direction.Z)).Mul(force).Mul(float64(scale)).Float32()
	}
	if err := legacyParticleKnown(row, 1<<8|1<<0|1<<1|1<<2, "gravity time and velocity"); err != nil {
		return err
	}
	dt := float64(float32(currentX87Sub(float64(at), float64(row.description.LastUpdate))))
	row.description.Velocity.addLegacyParticle(
		float32(currentX87Mul(float64(x), dt)), float32(currentX87Mul(float64(y), dt)), float32(currentX87Mul(float64(z), dt)))
	return nil
}

func (v *NIFVec3) addLegacyParticle(x, y, z float32) {
	v.X = float32(currentX87Add(float64(x), float64(v.X)))
	v.Y = float32(currentX87Add(float64(y), float64(v.Y)))
	v.Z = float32(currentX87Add(float64(z), float64(v.Z)))
}

func (p *currentLegacyParticleModifier) updateLegacyParticleBomb(at float32, row *currentLegacyParticleDescription, data *CurrentGeometryData) error {
	b := p.bomb
	if err := legacyParticleKnown(row, 1<<8, "blast time"); err != nil {
		return err
	}
	begin := float64(b.Start)
	if b.Start < row.description.LastUpdate {
		begin = float64(row.description.LastUpdate)
	}
	end := currentX87Add(float64(b.Duration), float64(b.Start))
	if end > float64(at) {
		end = float64(at)
	}
	if !(end > begin) {
		return nil
	}
	v, err := legacyParticlePosition(row, data, "force blast position")
	if err != nil {
		return err
	}
	interval := currentX87Sub(end, begin)
	x := float32(currentX87Sub(float64(v.X), float64(b.Position.X)))
	y := float32(currentX87Sub(float64(v.Y), float64(b.Position.Y)))
	z := float32(currentX87Sub(float64(v.Z), float64(b.Position.Z)))
	distance := legacyParticleLength(float64(x), float64(y), float64(z))
	if b.DecayType != 0 && !(distance <= float64(b.Decay)) {
		return nil
	}
	symmetry := uint32(0)
	if b.Symmetry != nil {
		symmetry = *b.Symmetry
	}
	normalize := func(length float64) {
		inverse := pc24.X87Div(1, length)
		x = float32(currentX87Mul(float64(x), inverse))
		y = float32(currentX87Mul(float64(y), inverse))
		z = float32(currentX87Mul(float64(z), inverse))
	}
	if symmetry == 0 {
		normalize(distance)
	} else {
		d := b.Direction
		dot := currentX87Add(currentX87Add(currentX87Mul(float64(z), float64(d.Z)), currentX87Mul(float64(y), float64(d.Y))),
			currentX87Mul(float64(x), float64(d.X)))
		if symmetry == 2 {
			distance, x, y, z = dot, d.X, d.Y, d.Z
			if dot < 0 {
				distance, x, y, z = -dot, -d.X, -d.Y, -d.Z
			}
		} else {
			ax := currentX87Mul(dot, float64(d.X))
			ay, az := float32(currentX87Mul(dot, float64(d.Y))), float32(currentX87Mul(dot, float64(d.Z)))
			x = float32(currentX87Sub(float64(x), ax))
			y = float32(currentX87Sub(float64(y), float64(ay)))
			z = float32(currentX87Sub(float64(z), float64(az)))
			distance = legacyParticleLength(float64(x), float64(y), float64(z))
			if distance != 0 {
				normalize(distance)
			}
		}
	}
	factor := float32(1)
	switch b.DecayType {
	case 1:
		factor = float32(pc24.X87Div(currentX87Sub(float64(b.Decay), distance), float64(b.Decay)))
	case 2:
		e, err := legacyParticleExp(currentX87Mul(pc24.X87Div(-1, float64(b.Decay)), distance))
		if err != nil {
			return err
		}
		factor = e.Float32()
	}
	if err := legacyParticleKnown(row, 1<<0|1<<1|1<<2, "blast velocity"); err != nil {
		return err
	}
	push := currentX87Mul(currentX87Mul(float64(factor), float64(b.DeltaV)), interval)
	velocity := &row.description.Velocity

	velocity.X = float32(currentX87Add(currentX87Mul(float64(x), push), float64(velocity.X)))
	velocity.Y = float32(currentX87Add(float64(float32(currentX87Mul(float64(y), push))), float64(velocity.Y)))
	velocity.Z = float32(currentX87Add(float64(float32(currentX87Mul(float64(z), push))), float64(velocity.Z)))
	return nil
}
