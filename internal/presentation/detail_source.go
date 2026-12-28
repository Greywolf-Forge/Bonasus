// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (c DetailCurve) SourceAt(input float32) (float64, error) {
	if len(c) == 0 {
		return 0, errors.New("Detail fader has no physical keys")
	}
	if input < c[0].At {
		return float64(c[0].Value), nil
	}
	for i := 0; i < len(c)-1; i++ {
		a, b := c[i], c[i+1]
		if a.At <= input && input < b.At {

			offset := pc24.Sub(float64(input), float64(a.At))
			width := pc24.Sub(float64(b.At), float64(a.At))
			fraction := pc24.Div(offset, width)
			change := pc24.Sub(float64(b.Value), float64(a.Value))
			return pc24.Add(pc24.Mul(change, fraction), float64(a.Value)), nil
		}
	}

	return float64(c[len(c)-1].Value), nil
}

func (f WorldFrame) DetailModeDistance() (float32, error) {
	var d [3]float64
	for axis := range d {
		eye, target := float32(f.Eye[axis]), float32(f.Target[axis])
		if math.IsNaN(float64(eye)) || math.IsInf(float64(eye), 0) ||
			math.IsNaN(float64(target)) || math.IsInf(float64(target), 0) {
			return 0, errors.New("Detail mode camera coordinate outside finite F32 admission")
		}
		d[axis] = pc24.Sub(float64(eye), float64(target))
	}
	squared := pc24.Add(pc24.Add(pc24.Mul(d[2], d[2]), pc24.Mul(d[1], d[1])), pc24.Mul(d[0], d[0]))
	distance := float32(pc24.Sqrt(squared))
	if math.IsNaN(float64(distance)) || math.IsInf(float64(distance), 0) {
		return 0, errors.New("Detail mode camera distance exceeds finite F32 admission")
	}
	return distance, nil
}
