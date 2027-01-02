// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
)

type FixedFunctionSun struct {
	Direction, Ambient, Diffuse, Specular [3]float32
	Enabled                               bool
}

func (s StaticLightRig) FixedFunctionSun() (FixedFunctionSun, error) {
	if !s.DirectionalExclusionsEmpty {
		return FixedFunctionSun{}, errors.New("fixed-function Sun exclusions have not been qualified empty")
	}
	light := FixedFunctionSun{Direction: s.Direction, Enabled: s.Enabled && s.Dimmer >= math.Float32frombits(0x3c23d70a)}
	if !finite32(s.Dimmer) {
		return light, errors.New("invalid fixed-function Sun dimmer")
	}
	for i := range 3 {
		light.Ambient[i] = s.Ambient[i] * s.Dimmer
		light.Diffuse[i] = s.Diffuse[i] * s.Dimmer
		light.Specular[i] = s.Specular[i] * s.Dimmer
		if !finite32(light.Direction[i]) || !finite32(light.Ambient[i]) || !finite32(light.Diffuse[i]) || !finite32(light.Specular[i]) {
			return light, errors.New("nonfinite fixed-function Sun")
		}
	}
	return light, nil
}

func FixedFunctionNormal(world lsystem.DefinitionTransform, normal [3]float32) ([3]float32, error) {
	columns, err := fixedFunctionNormalColumns(world)
	if err != nil {
		return [3]float32{}, err
	}
	var value [3]float64
	for row := range 3 {
		value[row] = columns[row]*float64(normal[0]) + columns[row+3]*float64(normal[1]) + columns[row+6]*float64(normal[2])
	}
	if fixedFunctionNormalize(world.Scale) {
		length := math.Sqrt(value[0]*value[0] + value[1]*value[1] + value[2]*value[2])
		if length > 0 {
			for i := range 3 {
				value[i] /= length
			}
		}
	}
	var result [3]float32
	for i, v := range value {
		result[i] = float32(v)
		if !finite32(result[i]) {
			return result, errors.New("nonfinite fixed-function normal")
		}
	}
	return result, nil
}

func fixedFunctionNormalize(scale float32) bool {
	return scale < math.Float32frombits(0x3f7d70a4) || scale > math.Float32frombits(0x3f8147ae)
}
func fixedFunctionNormalColumns(world lsystem.DefinitionTransform) ([9]float64, error) {
	scale := world.Scale
	if scale == 0 {

		scale = float32(math.Copysign(1, float64(scale)))
	}
	packed := affine{uniform: float64(scale)}

	for i, r := range world.Rotation {
		packed.basis[i] = float64(float32(r * scale))
	}
	columns, det := packed.adjugate()
	if math.IsNaN(det) || math.IsInf(det, 0) {
		return [9]float64{}, errors.New("nonfinite fixed-function World")
	}
	if det == 0 {

		var largest float64
		for _, x := range columns {
			largest = max(largest, math.Abs(x))
		}
		if largest == 0 {
			return [9]float64{}, errors.New("fixed-function World has no surface area")
		}
		if !fixedFunctionNormalize(world.Scale) {
			return columns, nil
		}

		det = largest
	}
	for i := range columns {
		columns[i] /= det
	}
	return columns, nil
}

func FixedFunctionNormalRows(world lsystem.DefinitionTransform) ([3][3]float32, bool, error) {
	columns, err := fixedFunctionNormalColumns(world)
	var rows [3][3]float32
	if err != nil {
		return rows, false, err
	}
	for r := range 3 {
		for c := range 3 {
			v := float32(columns[r+c*3])
			if !finite32(v) {
				return rows, false, errors.New("nonfinite fixed-function normal matrix")
			}
			rows[r][c] = v
		}
	}
	return rows, fixedFunctionNormalize(world.Scale), nil
}

func (s FixedFunctionSun) IncomingDirection() ([3]float32, error) {
	d := s.Direction
	length := math.Sqrt(float64(d[0])*float64(d[0]) + float64(d[1])*float64(d[1]) + float64(d[2])*float64(d[2]))
	if length == 0 || math.IsNaN(length) || math.IsInf(length, 0) {
		return [3]float32{}, errors.New("invalid Sun direction")
	}
	var result [3]float32
	for i := range 3 {
		result[i] = float32(-float64(d[i]) / length)
	}
	return result, nil
}
func (s FixedFunctionSun) DiffuseAmbient(normal [3]float32) ([3]float32, error) {
	var result [3]float32
	if !s.Enabled {
		return result, nil
	}
	d, err := s.IncomingDirection()
	if err != nil {
		return result, err
	}
	dot := float32(0)
	for i := range 3 {
		dot += normal[i] * d[i]
	}
	dot = max(0, dot)
	for i := range 3 {
		result[i] = s.Ambient[i] + s.Diffuse[i]*dot
	}
	return result, nil
}
