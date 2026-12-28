package lsystem

import (
	"fmt"
	"math"
	"strings"
)

type InstanceFootprintInput struct {
	Dimensions DefinitionDimensions
	Transform  DefinitionTransform
}

func InstanceFootprintDimensions(input InstanceFootprintInput, p DefinitionPrecision) (DefinitionDimensions, error) {
	var out DefinitionDimensions
	if !p.valid() {
		return out, fmt.Errorf("explicit instance-footprint precision required")
	}
	tr, d := input.Transform, input.Dimensions
	for _, v := range []float32{d.Width, d.Height, tr.Rotation[0], tr.Rotation[1], tr.Rotation[3], tr.Rotation[4], tr.Scale} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return out, fmt.Errorf("unadmitted instance-footprint input")
		}
	}
	extent := func(a, b float32) (float32, error) {
		sum := p.add(p.mul(float64(d.Width), float64(a)), p.mul(float64(d.Height), float64(b)))

		value := float32(p.mul(sum, float64(tr.Scale)))
		return quantizedExtent(float64(value))
	}
	w, err := extent(tr.Rotation[0], tr.Rotation[1])
	if err != nil {
		return out, err
	}
	h, err := extent(tr.Rotation[3], tr.Rotation[4])
	if err != nil {
		return out, err
	}
	return DefinitionDimensions{w, h}, nil
}

func InstanceFootprintCorners(input InstanceFootprintInput, p DefinitionPrecision) ([4][2]float32, error) {
	var out [4][2]float32
	tr := input.Transform
	if !finiteRegion(tr.Translation[0]) || !finiteRegion(tr.Translation[1]) {
		return out, fmt.Errorf("nonfinite City footprint coordinate")
	}
	dims, err := InstanceFootprintDimensions(input, p)
	if err != nil {
		return out, err
	}
	w, h := dims.Width, dims.Height
	halfW, halfH := float32(p.mul(float64(w), 0.5)), float32(p.mul(float64(h), 0.5))
	loX := float32(p.sub(float64(tr.Translation[0]), float64(halfW)))
	loY := float32(p.sub(float64(tr.Translation[1]), float64(halfH)))
	hiX := float32(p.add(float64(loX), float64(w)))
	hiY := float32(p.add(float64(loY), float64(h)))
	return [4][2]float32{{loX, loY}, {hiX, loY}, {loX, hiY}, {hiX, hiY}}, nil
}

type CityPriorityResult struct {
	Priority, MinRadius, Jitter float32
}

func EvaluateCityPriority(input InstanceFootprintInput, attributes []AttributePayload, draw func(uint16) uint16, p DefinitionPrecision) (CityPriorityResult, error) {
	failure := CityPriorityResult{}
	corners, err := InstanceFootprintCorners(input, p)
	if err != nil {
		return failure, err
	}
	boost := float32(0)
	for _, a := range attributes {
		switch a.Class {
		case "Era", "ArtStyle", "Rotation", "ScalarList":
			continue
		case "Scalar":
			if !ascii(a.Key) {
				return failure, fmt.Errorf("unadmitted City priority key")
			}
			if strings.EqualFold(a.Key, "fPriorityBoost") {
				boost, err = definitionNumber(a.Value)
				if err != nil {
					return failure, fmt.Errorf("City priority boost: %w", err)
				}

				goto found
			}
		default:
			return failure, fmt.Errorf("unadmitted City priority class %q", a.Class)
		}
	}
found:
	epsilon := math.Float32frombits(0x3a83126f)
	minimum := float32(math.MaxFloat32)
	points := [5][2]float32{corners[0], corners[1], corners[2], corners[3], {input.Transform.Translation[0], input.Transform.Translation[1]}}
	for _, point := range points {
		x, y := float64(point[0]), float64(point[1])
		radius := p.sqrt(p.add(p.mul(x, x), p.mul(y, y)))
		candidate := epsilon
		if radius >= float64(epsilon) {
			candidate = float32(radius)
		}
		if candidate < minimum {
			minimum = candidate
		}
	}
	sample := draw(^uint16(0))

	raw := p.mul(float64(sample), float64(math.Float32frombits(0x37800080)))
	jitter := float32(p.mul(raw, float64(epsilon)))
	score := float32(p.add(p.add(p.div(1, float64(minimum)), float64(boost)), float64(jitter)))
	if math.IsNaN(float64(score)) || math.IsInf(float64(score), 0) {
		return failure, fmt.Errorf("unadmitted City priority result")
	}
	return CityPriorityResult{Priority: score, MinRadius: minimum, Jitter: jitter}, nil
}
