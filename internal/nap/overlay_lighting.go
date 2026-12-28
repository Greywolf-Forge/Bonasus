// SPDX-License-Identifier: MIT
package nap

import "math"

type OverlayLighting struct {
	part     *RiverPart
	quarter  int
	sun      StaticLightRig
	inverse  [9]float64
	scale    float64
	prepared bool
}

func (p *RiverPart) OverlayLighting(quarter int, sun StaticLightRig) OverlayLighting {
	return OverlayLighting{part: p, quarter: quarter, sun: sun}
}

func (l *OverlayLighting) prepare() error {
	if l.prepared {
		return nil
	}

	angle := float64(float32(float64(l.quarter) * math.Pi / 2))
	sin, cos := math.Sincos(angle)
	sn, cs := float64(float32(sin)), float64(float32(cos))
	turn := affine{uniform: 1, basis: [9]float64{cs, sn, 0, -sn, cs, 0, 0, 0, 1}}
	world := turn.compose(l.part.source)
	inv, err := world.inverse()
	if err != nil {
		return err
	}
	l.inverse = inv.basis
	a := world.basis
	l.scale = math.Sqrt(a[0]*a[0] + a[3]*a[3] + a[6]*a[6])
	l.prepared = true
	return nil
}
