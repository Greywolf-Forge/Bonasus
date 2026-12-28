// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentKFFloats map[currentKFInputIdentity]*currentFloatState

func (p *currentKFFloats) bind(track *trackBinding) error {
	if track == nil || track.scalar == nil || track.scalar.spline != nil {
		return nil
	}
	return p.bindIdentity(track.sourceInput)
}

func (p *currentKFFloats) bindIdentity(id currentKFInputIdentity) error {
	if id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return errors.New("managed Float lacks its loaded physical input identity")
	}
	if input := id.scalar; input != nil && input.compact != nil {
		if input.life.snapshot || id.record != int32(input.record) {
			return unsupportedCurrent("managed compact Float lacks its actual physical identity")
		}
		if err := input.prepare(); err != nil {
			return err
		}
		if *p == nil {
			*p = make(currentKFFloats)
		}
		if old := (*p)[id]; old != nil && old != input.floating {
			return unsupportedCurrent("managed compact Float bank lost its actual physical state")
		}
		(*p)[id] = input.floating
		return nil
	}
	if (*p)[id] != nil {
		return nil
	}
	record := &id.file.Records[id.record]
	if id.constructed && record.Type == "NiMorphData" {

		return errors.New("managed Morph Float requires its retained physical Data Load")
	}
	if !id.constructed && record.Type == "NiBSplineCompFloatInterpolator" {
		input := record.Interpolator
		if input == nil || input.Spline == nil || input.Spline.Handle != 0xffff {
			return unsupportedCurrent("managed compact Float requires its active spline operator")
		}

		source := &currentFloatSource{record: id.record, value: input.Scalar, compactPose: true, compact: input.Spline}
		if *p == nil {
			*p = make(currentKFFloats)
		}
		(*p)[id] = &currentFloatState{source: source, value: source.value, last: -math.MaxFloat32}
		return nil
	}
	value := float32(-math.MaxFloat32)
	data := int32(-1)
	if id.constructed {

		if (record.Type != "NiAlphaController" && record.Type != "NiTextureTransformController") || record.Controller == nil || record.Controller.Interpolator != -1 {
			return errors.New("managed legacy Float identity does not select its constructor")
		}
		data = record.Controller.Data
	} else {
		if record.Type != "NiFloatInterpolator" || record.Interpolator == nil {
			return errors.New("managed Float identity does not select its interpolator")
		}
		value, data = record.Interpolator.Scalar, record.Interpolator.Data
	}
	if data < -1 || int(data) >= len(id.file.Records) {
		return errors.New("invalid managed Float Data reference")
	}
	var keys *KFTrack
	if data >= 0 {
		raw := &id.file.Records[data]
		if raw.Type != "NiFloatData" || raw.Track == nil {
			return errors.New("managed Float lacks physical FloatData")
		}

		keys = raw.Track
		if id.constructed && legacyConstantKeys(*keys, 1) {
			value, keys = keys.Keys[0].Value[0], nil
		}
	}
	source, err := prepareCurrentFloat(id.record, value, keys)
	if err != nil {
		return err
	}
	if *p == nil {
		*p = make(currentKFFloats)
	}
	(*p)[id] = &currentFloatState{source: source, value: source.value, last: -math.MaxFloat32}
	return nil
}

func (p currentKFFloats) sample(track *trackBinding, at float32) (float32, bool, error) {
	if track != nil && track.physicalInput.scalar != nil {
		return p.samplePhysical(track, at)
	}
	if track == nil || track.scalar == nil {
		return 0, false, errors.New("managed Float has no bound source")
	}
	state := p[track.sourceInput]
	if state == nil {
		return 0, false, errors.New("managed Float lacks its physical retained state")
	}
	return state.sample(at)
}

func (p currentKFFloats) clone(memos ...*currentCompactCopies) currentKFFloats {
	if p == nil {
		return nil
	}
	out := make(currentKFFloats, len(p))
	for id, state := range p {
		copy := *state
		copy.compact = state.compact.snapshot(currentCompactCopyMemo(memos))
		out[id] = &copy
	}
	return out
}
