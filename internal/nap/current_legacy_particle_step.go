// SPDX-License-Identifier: MIT
package nap

import "math"

func legacyParticleKnown(row *currentLegacyParticleDescription, bits uint16, point string) error {
	if row == nil || row.known&bits != bits {
		return unsupportedCurrent("old particle row reached unknown fields at %s (requires %#x)", point, bits)
	}
	return nil
}

func (c *currentTimeController) stepLegacyParticle(at, offset float32, row *currentLegacyParticleDescription, data *CurrentGeometryData, born bool) error {
	p := c.legacyParticle
	start := math.Float32frombits(p.runtime34)
	if err := legacyParticleKnown(row, 1<<6, "particle age"); err != nil {
		return err
	}
	if born {
		start = float32(currentX87Sub(float64(at), float64(row.description.Age)))
	} else {
		row.description.Age = float32(currentX87Add(currentX87Sub(float64(at), float64(start)), float64(row.description.Age)))
	}
	if err := legacyParticleKnown(row, 1<<7, "particle lifespan"); err != nil {
		return err
	}
	if row.description.Age > row.description.Lifespan {
		if p.values.SpawnOnDeath != 0 {

			if err := legacyParticleKnown(row, 1<<9, "spawn generation"); err != nil {
				return err
			}
			if row.description.Generation < p.values.SpawnGenerations {
				return unsupportedCurrent("legacy particle spawn requires the shared graphics random stream")
			}
		}
		return c.removeLegacyParticle(row)
	}
	if modifier := p.modifiers[1]; modifier != nil {
		when := float32(currentX87Add(float64(at), float64(offset)))
		if _, err := modifier.updateLegacyParticleModifier(when, row); err != nil {
			return err
		}
	}
	if p.modifiers[2] != nil {
		return unsupportedCurrent("legacy particle collider has no supported collision callback")
	}
	delta := currentX87Sub(float64(at), float64(start))
	if err := legacyParticleKnown(row, 1<<10, "motion index"); err != nil {
		return err
	}
	if data == nil || !data.snapshot || !data.legacyParticles.updatable() {
		if err := data.live(); err != nil {
			return err
		}
	}
	if data.value == nil {
		return unsupportedCurrent("legacy particle motion has no captured data")
	}
	index := int(row.description.Code)

	if err := legacyParticleKnown(row, 1<<0, "motion velocity X"); err != nil {
		return err
	}
	x := currentX87Mul(delta, float64(row.description.Velocity.X))
	if err := legacyParticleKnown(row, 1<<1, "motion velocity Y"); err != nil {
		return err
	}
	y := float32(currentX87Mul(delta, float64(row.description.Velocity.Y)))
	if err := legacyParticleKnown(row, 1<<2, "motion velocity Z"); err != nil {
		return err
	}
	z := float32(currentX87Mul(delta, float64(row.description.Velocity.Z)))
	if data.value.Vertices == nil || index >= len(data.value.Vertices) || index >= int(data.value.VertexCount) {
		return unsupportedCurrent("legacy particle index exceeds captured vertex storage")
	}
	if err := data.writeVertices(func(vertices []NIFVec3) error {
		v := &vertices[index]
		v.X = float32(currentX87Add(x, float64(v.X)))
		v.Y = float32(currentX87Add(float64(y), float64(v.Y)))
		v.Z = float32(currentX87Add(float64(z), float64(v.Z)))
		return nil
	}); err != nil {
		return err
	}
	row.description.LastUpdate = at
	row.known |= 1 << 8
	return nil
}

func (c *currentTimeController) removeLegacyParticle(row *currentLegacyParticleDescription) error {
	p := c.legacyParticle
	if p.values.NumValid == 0 {
		return nil
	}
	p.values.NumValid--
	d, err := legacyParticleUpdateData(c.target)
	if err != nil {
		return err
	}

	if d == nil {
		return unsupportedCurrent("legacy particle removal has no data handler")
	}
	if err := legacyParticleKnown(row, 1<<10, "removal index"); err != nil {
		return err
	}
	if err := d.removeLegacyParticleData(row.description.Code); err != nil {
		return err
	}
	index := int(p.values.NumValid)
	if !p.allocated || index >= len(p.rows) {
		return unsupportedCurrent("legacy particle removal cannot read the last row")
	}
	last := &p.rows[index]
	if last != row {
		for _, field := range []struct {
			bit      uint16
			to, from *float32
		}{
			{1 << 0, &row.description.Velocity.X, &last.description.Velocity.X},
			{1 << 1, &row.description.Velocity.Y, &last.description.Velocity.Y},
			{1 << 2, &row.description.Velocity.Z, &last.description.Velocity.Z},
			{1 << 6, &row.description.Age, &last.description.Age},
			{1 << 7, &row.description.Lifespan, &last.description.Lifespan},
		} {
			if err := legacyParticleKnown(last, field.bit, "copy last particle"); err != nil {
				return err
			}
			*field.to = *field.from
			row.known |= field.bit
		}
		if err := legacyParticleKnown(last, 1<<9, "removal generation"); err != nil {
			return err
		}
		row.description.Generation = last.description.Generation
		row.known |= 1 << 9
	}
	p.runtimeB4--
	return nil
}
