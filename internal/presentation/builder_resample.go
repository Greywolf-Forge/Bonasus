// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func builderDelta(a, b [2]float32) [2]float32 {
	return [2]float32{a[0] - b[0], a[1] - b[1]}
}

func builderSpan(a, b [2]float32) float64 {
	d := builderDelta(a, b)
	x, y := float64(d[0]), float64(d[1])
	return pc24.Sqrt(pc24.Add(pc24.Mul(y, y), pc24.Mul(x, x)))
}

func pathLength(p [][2]float32) float64 {
	var length float64
	for j := 1; j < len(p); j++ {
		length = pc24.Add(length, builderSpan(p[j-1], p[j]))
	}
	return length
}

func pathInterval(table []float32, d float32) int {
	lo, hi := 0, len(table)-1
	for lo <= hi {
		mid := (lo + hi) / 2
		switch {
		case d < table[mid]:
			hi = mid - 1
		case d > table[mid]:
			lo = mid + 1
		default:
			return mid
		}
	}
	return lo - 1
}

func pathInterpolate(a, b [2]float32, t float64) (v [2]float32) {
	r := pc24.Sub(1, t)
	for i := range v {
		x := float32(pc24.Mul(float64(b[i]), t))
		y := float32(pc24.Mul(float64(a[i]), r))
		v[i] = x + y
	}
	return
}

func resamplePath(points [][2]float32, step float32) ([][2]float32, error) {
	if len(points) < 2 || !builderFinite(step) || step <= 0 {
		return nil, errors.New("resampling requires an edge and a positive step")
	}
	total := float32(pathLength(points))
	ratio := pc24.Div(float64(total), float64(step))
	n, f := math.Modf(ratio)
	if f > .5 {
		n++
	}
	if !builderFinite(total) || n < 1 || n > math.MaxInt32 {
		return nil, errors.New("invalid segment count in builder resample")
	}
	step = float32(pc24.Div(float64(total), n))
	if !(step > 0) {
		return nil, errors.New("builder resample has no progress")
	}
	prefix := make([]float32, len(points))
	for i := 1; i < len(points); i++ {
		prefix[i] = float32(pc24.Add(float64(prefix[i-1]), builderSpan(points[i-1], points[i])))
	}
	var out [][2]float32
	for d := float32(0); ; {
		j := pathInterval(prefix, d)
		if j >= len(points)-1 {
			break
		}
		if j < 0 || prefix[j+1] == prefix[j] {
			return nil, errors.New("invalid builder interpolation interval")
		}
		t := pc24.Div(pc24.Sub(float64(d), float64(prefix[j])), pc24.Sub(float64(prefix[j+1]), float64(prefix[j])))
		v := pathInterpolate(points[j], points[j+1], t)
		if !builderFinite(v[0]) || !builderFinite(v[1]) {
			return nil, errors.New("nonfinite builder interpolation")
		}
		out = append(out, v)
		next := pc24.Add(float64(d), float64(step))
		if next >= float64(total) {
			break
		}
		if float32(next) <= d {
			return nil, errors.New("builder resample stalled")
		}
		d = float32(next)
	}
	last := points[len(points)-1]
	if len(out) == 0 || builderSpan(last, out[len(out)-1]) >= .1 {
		out = append(out, last)
	}
	return out, nil
}
