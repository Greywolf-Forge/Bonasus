// SPDX-License-Identifier: MIT
package pc24

import (
	"errors"
	"math"
)

func LegacyParticleAngleAxisFinite(q [4]float32, loadPi func() (float32, error)) ([4]float32, error) {
	x, y, z := float64(q[1]), float64(q[2]), float64(q[3])
	length := Sqrt(Add(Add(Mul(x, x), Mul(y, y)), Mul(z, z)))
	if length < float64(math.Float32frombits(0x3a83126f)) {
		return [4]float32{}, nil
	}
	for _, v := range q {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return [4]float32{}, errors.New("nonzero particle quaternion must be finite")
		}
	}
	if !LegacyParticleAngleAxisAvailable {
		return [4]float32{}, errors.New("particle angle extraction requires x87 support")
	}
	var pi float32
	if !(q[0] > -1) {
		if loadPi == nil {
			return [4]float32{}, errors.New("particle angle conversion requires initialized process constants")
		}
		var err error
		pi, err = loadPi()
		if err != nil {
			return [4]float32{}, err
		}
		if math.IsNaN(float64(pi)) || math.IsInf(float64(pi), 0) {
			return [4]float32{}, errors.New("particle angle conversion requires finite pi")
		}
	}
	return LegacyParticleAngleAxis(q, pi), nil
}
