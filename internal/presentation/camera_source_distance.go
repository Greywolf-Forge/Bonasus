// SPDX-License-Identifier: MIT
package presentation

import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"math"
)

func cameraSourceSign(value float64) float64 {
	if value < 0 {
		return -1
	}
	if value > 0 {
		return 1
	}
	return 0
}

func cameraSourcePower(base, exponent float64) (float64, error) {
	value, ok := pc24.MSVCR71CameraPower(base, exponent)
	if !ok {
		return 0, &nap.UnsupportedCurrent{Operation: "source camera CRT power reached an operand or branch outside its finite SSE2 profile"}
	}
	return value, nil
}

func cameraSourceDistance(zoom float32, maximum *float32, readMinimum func() (float32, error)) (float64, error) {
	power, err := cameraSourcePower(math.Abs(float64(zoom)), 2)
	if err != nil {
		return 0, err
	}
	capturedMaximum := *maximum
	weight := float32(pc24.MulWide(power, cameraSourceSign(float64(zoom))))
	minimum, err := readMinimum()
	if err != nil {
		return 0, err
	}
	return pc24.Add(
		pc24.Mul(pc24.Sub(1, float64(weight)), float64(minimum)),
		pc24.Mul(float64(capturedMaximum), float64(weight)),
	), nil
}

func cameraSourceInverse(distance float32, maximum *float32, readMinimum func() (float32, error)) (float64, error) {
	capturedMaximum := *maximum
	minimum, err := readMinimum()
	if err != nil {
		return 0, err
	}
	width := pc24.Sub(float64(capturedMaximum), float64(minimum))
	fraction := float64(0)
	if width != 0 || distance != capturedMaximum {
		fraction = pc24.Div(pc24.Sub(float64(distance), float64(minimum)), width)
	}
	magnitude := float32(math.Abs(fraction))
	power, err := cameraSourcePower(float64(magnitude), 0.5)
	if err != nil {
		return 0, err
	}
	return pc24.MulWide(power, cameraSourceSign(fraction)), nil
}

func cameraSourceEye(target [3]float32, basis [9]float32, distance float32) (out [3]float32) {
	for axis := range out {
		product := pc24.Mul(float64(basis[axis*3]), float64(distance))
		if axis == 2 {
			product = float64(float32(product))
		}
		out[axis] = float32(pc24.Sub(float64(target[axis]), product))
	}
	return out
}
