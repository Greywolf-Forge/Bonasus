package lsystem

import (
	"fmt"
	"math"
	"strings"
)

type RotationAttribute struct {
	Precision DefinitionPrecision
	Angles    []float32
}

func compileRotationAttribute(text string, precision DefinitionPrecision) (*RotationAttribute, error) {
	if !precision.valid() {
		return nil, fmt.Errorf("Rotation requires explicit admitted definition precision")
	}
	out := &RotationAttribute{Precision: precision}
	for _, token := range strings.Split(text, ",") {
		degrees, err := definitionNumber(token)
		if err != nil {
			return nil, fmt.Errorf("unadmitted Rotation token %q", token)
		}
		out.Angles = append(out.Angles, float32(precision.mul(float64(degrees), math.Float64frombits(0x3f91df46a2529d39))))
	}
	return out, nil
}

func (r RotationAttribute) Matches(angle, tolerance float32) (bool, error) {
	return r.MatchesAtPrecision(angle, tolerance, r.Precision)
}

func (r RotationAttribute) MatchesAtPrecision(angle, tolerance float32, precision DefinitionPrecision) (bool, error) {
	if !r.Precision.valid() || !precision.valid() || !rotationFinite(angle) || !rotationFinite(tolerance) {
		return false, fmt.Errorf("rotation match requires explicit precision and bounded finite inputs")
	}
	for _, candidate := range r.Angles {
		if !rotationFinite(candidate) {
			return false, fmt.Errorf("unadmitted rotation candidate")
		}
	}
	if len(r.Angles) == 0 {
		return true, nil
	}
	for _, candidate := range r.Angles {
		lo := precision.sub(float64(candidate), float64(tolerance))
		if lo < float64(angle) && float64(angle) < precision.add(float64(candidate), float64(tolerance)) {
			return true, nil
		}
	}
	return false, nil
}

func rotationFinite(value float32) bool {
	v := float64(value)
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}
