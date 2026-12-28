// SPDX-License-Identifier: MIT
package lsystem

import "fmt"

func InverseInstanceTransform(tr DefinitionTransform, p DefinitionPrecision) (DefinitionTransform, error) {
	if !p.valid() || tr.Scale == 0 {
		return DefinitionTransform{}, fmt.Errorf("singular scale or missing transform precision")
	}
	if err := ValidateInstanceTransform(tr); err != nil {
		return DefinitionTransform{}, err
	}
	var out DefinitionTransform
	out.Scale = float32(p.div(1, float64(tr.Scale)))
	for i := range 3 {
		for j := range 3 {
			out.Rotation[i*3+j] = tr.Rotation[j*3+i]
		}
	}
	out.Translation = nativeRotateVector(out.Rotation, [3]float32{-tr.Translation[0], -tr.Translation[1], -tr.Translation[2]}, p)
	for i, v := range out.Translation {
		out.Translation[i] = float32(p.mul(float64(out.Scale), float64(v)))
	}
	return out, ValidateInstanceTransform(out)
}

func RadiansZRotation(radians float32) [9]float32 {
	return nativeRadiansZRotation(radians)
}

func RadiansXRotation(radians float32) [9]float32 {
	return nativeRadiansXRotation(radians)
}

func RotateInstanceVector(r [9]float32, v [3]float32, p DefinitionPrecision) [3]float32 {
	return nativeRotateVector(r, v, p)
}

func MultiplyInstanceRotations(left, right [9]float32, p DefinitionPrecision) [9]float32 {
	return nativeMultiplyRotation(left, right, p)
}

func InstancePoint(tr DefinitionTransform, v [3]float32, p DefinitionPrecision) [3]float32 {
	if p == DefinitionPrecision24 {
		return pointPC24(tr, v)
	}
	return nativeScaleTranslateVector(nativeRotateVector(tr.Rotation, v, p), tr.Scale, tr.Translation, [3]bool{true, true, false}, p)
}
