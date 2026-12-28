// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
)

func (b *volumeBirth) spherePosition(c *graphicscrt.Cursor, radius, reciprocal float32) (x, y, z float32, err error) {
	b.draws++
	r := float32(pc24.Mul(pc24.Mul(float64(c.Draw()), float64(radius)), float64(reciprocal)))
	angle := func() (float32, error) {
		b.draws++
		draw := c.Draw()
		globals, ok := b.process.Globals()
		if !ok {
			return 0, errors.New("sphere birth has no process globals")
		}
		return float32(pc24.Mul(pc24.Mul(float64(draw), float64(globals.TwoPi)), float64(reciprocal))), nil
	}
	azimuth, err := angle()
	if err != nil {
		return 0, 0, 0, err
	}
	polar, err := angle()
	if err != nil {
		return 0, 0, 0, err
	}
	if !finiteBirth(r) || !finiteBirth(azimuth) || !finiteBirth(polar) || math.Abs(float64(azimuth)) >= 0x1p63 || math.Abs(float64(polar)) >= 0x1p63 {
		return 0, 0, 0, errors.New("sphere birth outside finite radius/x87 FSINCOS argument domain")
	}

	sinA, cosA := particlemath.SinCos(azimuth)
	sinP, cosP := particlemath.SinCos(polar)
	x = float32(pc24.Mul(pc24.Mul(float64(sinP), float64(cosA)), float64(r)))
	y = float32(pc24.Mul(pc24.Mul(float64(sinP), float64(sinA)), float64(r)))
	z = float32(pc24.Mul(float64(cosP), float64(r)))
	return x, y, z, nil
}
