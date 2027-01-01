package nap

import (
	"errors"
	"fmt"
	"math"
)

type materialColor struct {
	spline *splineChannel
	id     string
	posed  [3]float32
	track  *KFTrack
}

func bindMaterialColorInputs(id string, input *KFInterpolator, f *KFFile, currentInputs bool) (*materialColor, error) {
	switch id {
	case "AMB", "DIFF", "SPEC", "SELF_ILLUM":
	default:
		return nil, fmt.Errorf("unbound material colour channel %q", id)
	}
	result := &materialColor{id: id, posed: input.Point}
	if currentInputs && input.Spline != nil {
		return result, nil
	}
	if input.Spline != nil {
		var e error
		result.spline, e = input.Spline.prepare(f.Records, 3)
		if e != nil {
			return nil, e
		}
	} else if input.Data >= 0 {
		if int(input.Data) >= len(f.Records) || f.Records[input.Data].Type != "NiPosData" || f.Records[input.Data].Track == nil {
			return nil, errors.New("missing material point3 keys")
		}
		keys := tcbChannel(*f.Records[input.Data].Track)
		if len(keys.Keys) != 0 {
			if e := validateTrack(keys); e != nil {
				return nil, e
			}
			result.track = &keys
		}
	}
	if result.spline == nil && result.track == nil {
		for _, v := range result.posed {
			if !finite32(v) || math.Float32bits(v) == 0xff7fffff {
				return nil, errors.New("unposed material colour")
			}
		}
	}
	return result, nil
}
func (m *materialColor) apply(property *NIFMaterialPropertyRaw, t float32) error {
	color, err := m.sample(t)
	if err != nil {
		return err
	}
	m.store(property, color)
	return nil
}

func (m *materialColor) sample(t float32) ([3]float32, error) {
	color := m.posed
	if m.spline != nil {
		v := m.spline.at(t)
		copy(color[:], v[:3])
	}
	for i := range color {
		if m.track != nil {
			color[i] = channel(*m.track, t, i)
		}
		if !finite32(color[i]) {
			return color, errors.New("nonfinite material colour")
		}
	}
	return color, nil
}

func (m *materialColor) store(property *NIFMaterialPropertyRaw, color [3]float32) {
	for i := range color {
		color[i] = max(float32(0), min(float32(1), color[i]))
	}
	v := NIFVec3{color[0], color[1], color[2]}
	switch m.id {
	case "AMB":
		property.Ambient = v
	case "DIFF":
		property.Diffuse = v
	case "SPEC":
		property.Specular = v
	case "SELF_ILLUM":
		property.Emissive = v
	}
}
