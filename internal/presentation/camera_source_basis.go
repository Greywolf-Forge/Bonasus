// SPDX-License-Identifier: MIT
package presentation

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type cameraSourceBasisCalls struct {
	GlobeFirst, Minimum                            func() (float32, error)
	MaximumTurn, SpecialPitch                      func() (float32, error)
	UpperPitch, LowerPitch, MaximumYaw, MinimumYaw func() (float32, error)
	CurrentCorrection                              func() ([9]float32, error)
}

func cameraSourceReadFloat(read func() (float32, error), at string) (float32, error) {
	if read == nil {
		return 0, &nap.UnsupportedCurrent{Operation: at + " reached an unbound scalar getter"}
	}
	return read()
}

func cameraSourceBasisFraction(distance, first, minimum float32) float32 {
	width := pc24.Sub(float64(first), float64(minimum))
	if width == 0 && distance == first {
		return 0
	}
	return float32(pc24.Div(pc24.Sub(float64(distance), float64(minimum)), width))
}

func cameraSourceClampFraction(value float32) float32 {
	if value < 0 {
		return 0
	}
	if value > 1 {
		return 1
	}
	return value
}

func cameraSourceBasisPitch(in cameraSourceBasisOperands, c cameraSourceBasisCalls) (float64, error) {
	if in.SpecialPitch != 0 {
		v, err := cameraSourceReadFloat(c.SpecialPitch, "camera basis: special pitch")
		return float64(v), err
	}
	first, err := cameraSourceReadFloat(c.GlobeFirst, "camera basis: pitch globe threshold")
	if err != nil {
		return 0, err
	}
	minimum, err := cameraSourceReadFloat(c.Minimum, "camera basis: pitch minimum distance")
	if err != nil {
		return 0, err
	}
	fraction := cameraSourceClampFraction(cameraSourceBasisFraction(in.Distance, first, minimum))
	power, err := cameraSourcePower(float64(fraction), 2)
	if err != nil {
		return 0, err
	}
	weight := float32(power)
	upper, err := cameraSourceReadFloat(c.UpperPitch, "camera basis: upper pitch")
	if err != nil {
		return 0, err
	}
	lower, err := cameraSourceReadFloat(c.LowerPitch, "camera basis: lower pitch")
	if err != nil {
		return 0, err
	}
	pitch := pc24.Add(
		pc24.Mul(pc24.Sub(1, float64(weight)), float64(lower)),
		pc24.Mul(float64(upper), float64(weight)),
	)
	return pc24.Add(pitch, float64(in.BasePitch)), nil
}

func cameraSourceAngleSinCos(angle float32) (float32, float32, error) {
	v := float64(angle)
	if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) >= 0x1p63 {
		return 0, 0, &nap.UnsupportedCurrent{Operation: "source camera angle is outside the finite FSINCOS profile"}
	}
	sin, cos := pc24.SinCos(v)
	return sin, cos, nil
}

func cameraSourceBasis(in cameraSourceBasisOperands, c cameraSourceBasisCalls) ([9]float32, error) {
	smooth := in.SmoothTurn
	if in.AutoTurn != 0 {
		first, err := cameraSourceReadFloat(c.GlobeFirst, "camera basis: turn globe threshold")
		if err != nil {
			return [9]float32{}, err
		}
		minimum, err := cameraSourceReadFloat(c.Minimum, "camera basis: turn minimum distance")
		if err != nil {
			return [9]float32{}, err
		}
		fraction := cameraSourceBasisFraction(in.Distance, first, minimum)
		maximum, err := cameraSourceReadFloat(c.MaximumTurn, "camera basis: maximum turn")
		if err != nil {
			return [9]float32{}, err
		}
		fraction = cameraSourceClampFraction(fraction)
		complement := pc24.Sub(1, float64(fraction))
		offset := pc24.Mul(pc24.Mul(complement, complement), float64(maximum))
		smooth = float32(pc24.Add(offset, float64(smooth)))
	}
	pitch, err := cameraSourceBasisPitch(in, c)
	if err != nil {
		return [9]float32{}, err
	}
	radians := math.Float64frombits(0x3f91df46a2529d39)
	pitchArgument := float32(-pc24.MulWide(pitch, radians))
	sx, cx, err := cameraSourceAngleSinCos(pitchArgument)
	if err != nil {
		return [9]float32{}, err
	}
	rx := [9]float32{1, 0, 0, 0, cx, sx, 0, -sx, cx}

	weight := float32(pc24.Mul(pc24.Sub(float64(smooth), -1), 0.5))
	maximumYaw, err := cameraSourceReadFloat(c.MaximumYaw, "camera basis: maximum yaw")
	if err != nil {
		return [9]float32{}, err
	}
	minimumYaw, err := cameraSourceReadFloat(c.MinimumYaw, "camera basis: minimum yaw")
	if err != nil {
		return [9]float32{}, err
	}
	yaw := pc24.Add(
		pc24.Mul(pc24.Sub(1, float64(weight)), float64(minimumYaw)),
		pc24.Mul(float64(maximumYaw), float64(weight)),
	)
	yaw = pc24.Add(yaw, float64(in.BaseTurn))
	yawArgument := float32(-pc24.MulWide(yaw, radians))
	sz, cz, err := cameraSourceAngleSinCos(yawArgument)
	if err != nil {
		return [9]float32{}, err
	}
	rz := [9]float32{cz, sz, 0, -sz, cz, 0, 0, 0, 1}
	matrix := lsystem.MultiplyInstanceRotations(rz, rx, lsystem.DefinitionPrecision24)
	if c.CurrentCorrection == nil {
		return [9]float32{}, &nap.UnsupportedCurrent{Operation: "camera basis: current orientation matrix is unavailable"}
	}
	correction, err := c.CurrentCorrection()
	if err != nil {
		return [9]float32{}, err
	}
	return lsystem.MultiplyInstanceRotations(matrix, correction, lsystem.DefinitionPrecision24), nil
}
