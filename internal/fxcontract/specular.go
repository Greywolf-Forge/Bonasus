// SPDX-License-Identifier: MIT
package fxcontract

import (
	"errors"
	"fmt"
	"math"
)

var ErrSpecularPowerZero = errors.New("nonblack fixed-function Power=0 requires original-device qualification")

type SpecularDirectionalLight struct {
	Incoming [3]float64
	RGB      [3]float64
}

type FixedFunctionSpecularInput struct {
	Enabled, ColorVertex, LocalViewer bool
	NormalizeNormal                   bool
	SpecularSource                    uint32
	MaterialRGB                       [3]float64
	Power                             float64
	Color0, Color1                    *[4]float64
	Normal, Position, Eye             [3]float64
	InfiniteEye                       [3]float64
	Lights                            []SpecularDirectionalLight
}

func EvaluateFixedFunctionSpecular(in FixedFunctionSpecularInput) ([3]float64, error) {
	zero := [3]float64{}
	if !in.Enabled {
		return zero, nil
	}
	if in.SpecularSource > 2 {
		return zero, fmt.Errorf("unknown SPECULARMATERIALSOURCE %d", in.SpecularSource)
	}
	coefficient := in.MaterialRGB
	if in.ColorVertex {
		var color *[4]float64
		switch in.SpecularSource {
		case 1:
			color = in.Color0
		case 2:
			color = in.Color1
		}
		if color != nil {
			copy(coefficient[:], color[:3])
		}
	}
	if !specularFinite3(coefficient) || !specularFinite(in.Power) || in.Power < 0 {
		return zero, errors.New("nonfinite specular coefficient or invalid Power")
	}
	if coefficient == zero || len(in.Lights) == 0 {
		return zero, nil
	}

	active := false
	for _, light := range in.Lights {
		if !specularFinite3(light.RGB) {
			return zero, errors.New("nonfinite light specular RGB")
		}
		active = active || light.RGB != zero
	}
	if !active {
		return zero, nil
	}
	if in.Power == 0 {
		return zero, ErrSpecularPowerZero
	}
	if !specularFinite3(in.Normal) {
		return zero, errors.New("nonfinite transformed normal")
	}
	n := in.Normal
	if n == zero {
		return zero, nil
	}
	if in.NormalizeNormal {
		var ok bool
		n, ok = specularUnit(n)
		if !ok {
			return zero, errors.New("normal length exceeded finite floating-point range")
		}
	}
	eye := in.InfiniteEye
	if in.LocalViewer {
		if !specularFinite3(in.Eye) || !specularFinite3(in.Position) {
			return zero, errors.New("nonfinite eye or vertex position")
		}
		for i := range eye {
			eye[i] = in.Eye[i] - in.Position[i]
		}
	}
	eye, ok := specularUnit(eye)
	if !ok {
		return zero, errors.New("specular viewer direction is degenerate")
	}
	var sum [3]float64
	for _, light := range in.Lights {
		if light.RGB == zero {
			continue
		}
		incoming, ok := specularUnit(light.Incoming)
		if !ok {
			return zero, errors.New("specular incoming direction is degenerate")
		}
		if specularDot(n, incoming) <= 0 {
			continue
		}
		half, ok := specularUnit([3]float64{incoming[0] + eye[0], incoming[1] + eye[1], incoming[2] + eye[2]})
		if !ok {
			continue
		}
		dot := specularDot(n, half)
		if dot <= 0 {
			continue
		}
		factor := math.Pow(dot, in.Power)
		for i := range sum {
			sum[i] += coefficient[i] * light.RGB[i] * factor
		}
	}
	if !specularFinite3(sum) {
		return zero, errors.New("specular arithmetic exceeded finite floating-point range")
	}
	for i := range sum {
		sum[i] = specularSaturate(sum[i])
	}
	return sum, nil
}

func AddFixedFunctionSecondary(stage [4]float64, secondary [3]float64) ([4]float64, error) {
	if !specularFinite3(secondary) || !specularFinite3([3]float64{stage[0], stage[1], stage[2]}) || !specularFinite(stage[3]) {
		return [4]float64{}, errors.New("nonfinite texture/secondary color")
	}
	for i := range secondary {
		stage[i] = specularSaturate(stage[i] + secondary[i])
	}
	return stage, nil
}

func TransformFixedFunctionNormal(linear [9]float64, normal [3]float64, normalize bool) ([3]float64, error) {
	for _, v := range linear {
		if !specularFinite(v) {
			return [3]float64{}, errors.New("nonfinite normal transform")
		}
	}
	if !specularFinite3(normal) {
		return [3]float64{}, errors.New("nonfinite source normal")
	}
	a, b, c := linear[0], linear[1], linear[2]
	d, e, f := linear[3], linear[4], linear[5]
	g, h, i := linear[6], linear[7], linear[8]
	cofactor := [9]float64{e*i - f*h, f*g - d*i, d*h - e*g, c*h - b*i, a*i - c*g, b*g - a*h, b*f - c*e, c*d - a*f, a*e - b*d}
	det := a*cofactor[0] + b*cofactor[1] + c*cofactor[2]
	if !specularFinite(det) || det == 0 {
		return [3]float64{}, errors.New("singular or nonfinite normal transform")
	}
	var out [3]float64
	for row := range out {
		out[row] = (cofactor[3*row]*normal[0] + cofactor[3*row+1]*normal[1] + cofactor[3*row+2]*normal[2]) / det
	}
	if !specularFinite3(out) {
		return [3]float64{}, errors.New("normal transform exceeded finite floating-point range")
	}
	if normalize && out != ([3]float64{}) {
		var ok bool
		out, ok = specularUnit(out)
		if !ok {
			return [3]float64{}, errors.New("normal length exceeded finite floating-point range")
		}
	}
	return out, nil
}

func specularFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func specularFinite3(v [3]float64) bool {
	return specularFinite(v[0]) && specularFinite(v[1]) && specularFinite(v[2])
}
func specularUnit(v [3]float64) ([3]float64, bool) {
	if !specularFinite3(v) {
		return [3]float64{}, false
	}
	length := math.Hypot(math.Hypot(v[0], v[1]), v[2])
	if !specularFinite(length) || length == 0 {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / length, v[1] / length, v[2] / length}, true
}
func specularDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func specularSaturate(v float64) float64  { return math.Max(0, math.Min(1, v)) }
