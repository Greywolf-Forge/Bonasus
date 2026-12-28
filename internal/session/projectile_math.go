// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/pc24"
	"math"
)

func projectileDuration(start, target [3]float32, speed float32) float32 {
	var d [3]float64
	for i := range d {
		d[i] = pc24.Sub(float64(start[i]), float64(target[i]))
	}
	squared := pc24.Add(pc24.Add(pc24.Mul(d[2], d[2]), pc24.Mul(d[1], d[1])), pc24.Mul(d[0], d[0]))
	return float32(pc24.Div(pc24.Sqrt(squared), float64(speed)))
}

func projectileDirection(target, current [3]float32) (d [3]float32, distance float32) {
	for i := range d {
		d[i] = float32(pc24.Sub(float64(target[i]), float64(current[i])))
	}
	square := func(i int) float64 { return pc24.Mul(float64(d[i]), float64(d[i])) }
	return d, float32(pc24.Sqrt(pc24.Add(pc24.Add(square(2), square(0)), square(1))))
}

func projectileNormalizeHeading(angle float32) float32 {
	tau := float64(math.Float32frombits(0x40c90fdb))
	if !(angle < 0) {

		return float32(math.Mod(float64(angle), tau))
	}
	quotient := pc24.Mul(float64(angle), float64(math.Float32frombits(0xbe22f983)))
	n := int32(math.MinInt32)
	if quotient >= math.MinInt32 && quotient < 2147483648 {
		n = int32(quotient)
	}
	n = 1 - n
	return float32(pc24.Add(pc24.MulWide(float64(n), tau), float64(angle)))
}

func projectileHeading(delta, current, target float32) float32 {
	rate := float64(math.Float32frombits(0x3f490fdb))
	epsilon := float64(math.Float32frombits(0x3ba3d70a))
	tau := float64(math.Float32frombits(0x40c90fdb))
	current, target = projectileNormalizeHeading(current), projectileNormalizeHeading(target)
	c, t := float64(current), float64(target)
	if pc24.Sub(c, epsilon) < t && t < pc24.Add(c, epsilon) {
		return current
	}
	if c < t {
		target = float32(pc24.Sub(t, tau))
		t = float64(target)
	}
	distance := pc24.Sub(c, t)
	step := pc24.Mul(float64(delta), rate)
	if !(distance < math.Abs(pc24.Sub(distance, tau))) {
		current = float32(pc24.Sub(c, tau))
		c = float64(current)
		next := pc24.Add(step, c)
		if next < c {
			return current
		}
		if !(next > t) {
			return float32(next)
		}
	} else {
		next := pc24.Sub(c, step)
		if !(next < t) {
			if !(next > c) {
				return float32(next)
			}
			return current
		}
	}
	return target
}

func projectileArcEpsilon() float32 { return math.Float32frombits(0x3ba3d70a) }

func projectileScatterTarget(origin, direction, offset [3]float32, plotSize float32) (target [3]float32) {
	scale := pc24.Add(float64(plotSize), float64(plotSize))
	dx := pc24.Mul(float64(direction[0]), scale)
	dy := float32(pc24.Mul(float64(direction[1]), scale))
	dz := float32(pc24.Mul(float64(direction[2]), scale))
	displacement := [3]float32{
		float32(pc24.Add(dx, float64(offset[0]))),
		float32(pc24.Add(float64(dy), float64(offset[1]))),
		float32(pc24.Add(float64(dz), float64(offset[2]))),
	}
	for i := range target {
		target[i] = float32(pc24.Add(float64(origin[i]), float64(displacement[i])))
	}
	return
}
