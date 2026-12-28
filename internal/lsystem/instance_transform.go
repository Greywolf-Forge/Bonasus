package lsystem

import (
	"fmt"
)

func ComposeInstanceTransform(parent, local DefinitionTransform, p DefinitionPrecision) (DefinitionTransform, error) {
	if !p.valid() {
		return DefinitionTransform{}, fmt.Errorf("explicit admitted instance-transform precision required")
	}

	if p == DefinitionPrecision24 {
		if out, ok := composeOrderedPC24(&parent, &local, false); ok {
			return out, nil
		}
	}
	if err := ValidateInstanceTransform(parent); err != nil {
		return DefinitionTransform{}, err
	}
	if err := ValidateInstanceTransform(local); err != nil {
		return DefinitionTransform{}, err
	}
	var out DefinitionTransform
	out.Scale = float32(p.mul(float64(local.Scale), float64(parent.Scale)))
	out.Rotation = nativeMultiplyRotation(parent.Rotation, local.Rotation, p)
	rotated := nativeRotateVector(parent.Rotation, local.Translation, p)

	out.Translation = nativeScaleTranslateVector(rotated, parent.Scale, parent.Translation, [3]bool{false, true, true}, p)
	return out, nil
}

func nativeMultiplyRotation(parent, local [9]float32, p DefinitionPrecision) (out [9]float32) {

	return nativeMultiplyRotationOrdered(parent, local, instanceOrders, p)
}

func nativeMultiplyRotationOrdered(parent, local [9]float32, orders [9][3]int, p DefinitionPrecision) (out [9]float32) {
	for index, order := range orders {
		row, col := index/3, index%3
		term := func(k int) float64 {
			return p.mul(float64(parent[3*row+k]), float64(local[3*k+col]))
		}
		out[index] = float32(p.add(p.add(term(order[0]), term(order[1])), term(order[2])))
	}
	return out
}

func nativeScaleTranslateVector(rotated [3]float32, scale float32, translation [3]float32, spill [3]bool, p DefinitionPrecision) (out [3]float32) {
	for axis := range rotated {
		scaled := p.mul(float64(scale), float64(rotated[axis]))
		if spill[axis] {
			scaled = float64(float32(scaled))
		}
		out[axis] = float32(p.add(scaled, float64(translation[axis])))
	}
	return out
}

func nativeRotateVector(rotation [9]float32, vector [3]float32, p DefinitionPrecision) [3]float32 {
	return nativeRotateVectorOrdered(rotation, vector, [3][3]int{{2, 1, 0}, {2, 0, 1}, {2, 0, 1}}, p)
}

func nativeRotateVectorOrdered(rotation [9]float32, vector [3]float32, orders [3][3]int, p DefinitionPrecision) (out [3]float32) {
	for row, order := range orders {
		term := func(k int) float64 {
			return p.mul(float64(rotation[3*row+k]), float64(vector[k]))
		}
		out[row] = float32(p.add(p.add(term(order[0]), term(order[1])), term(order[2])))
	}
	return out
}

func ValidateInstanceTransform(tr DefinitionTransform) error {
	for _, v := range tr.Rotation {
		if !finiteRegion(v) {
			return fmt.Errorf("nonfinite scene rotation")
		}
	}
	for _, v := range tr.Translation {
		if !finiteRegion(v) {
			return fmt.Errorf("nonfinite scene translation")
		}
	}
	if !finiteRegion(tr.Scale) {
		return fmt.Errorf("nonfinite scene scale")
	}
	return nil
}
