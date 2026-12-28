// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentKFPoints map[currentKFInputIdentity]*currentPoint3State

func (p *currentKFPoints) bind(track *trackBinding) error {
	if track == nil || track.point == nil && (track.color == nil || track.color.spline != nil) {
		return nil
	}
	return p.bindIdentity(track.sourceInput)
}

func (p *currentKFPoints) bindIdentity(id currentKFInputIdentity) error {
	if id.file == nil || id.record < 0 || int(id.record) >= len(id.file.Records) {
		return errors.New("managed Point3 lacks its loaded physical input identity")
	}
	if id.point3 != nil {
		input := id.point3
		if input.life.terminal || input.life.snapshot || !input.loaded || input.pointKnown != 0x0fff ||
			id.record != int32(input.record) {
			return unsupportedCurrent("managed Point3 lacks its live completed physical input")
		}
		if err := input.preparePhysicalPoint3Sampler(); err != nil {
			return err
		}
		if *p == nil {
			*p = make(currentKFPoints)
		}
		if old := (*p)[id]; old != nil && old != input.sampled {
			return unsupportedCurrent("managed Point3 bank lost its actual physical state")
		}
		(*p)[id] = input.sampled
		return nil
	}
	if (*p)[id] != nil {
		return nil
	}
	if id.constructed {
		source, err := currentLegacyKFMaterialColorInput(id)
		if err != nil {
			return err
		}
		if *p == nil {
			*p = make(currentKFPoints)
		}
		(*p)[id] = &currentPoint3State{source: source, value: source.value, last: -math.MaxFloat32}
		return nil
	}
	record := &id.file.Records[id.record]
	if record.Type == "NiBSplineCompPoint3Interpolator" {
		input := record.Interpolator
		if input == nil || input.Spline == nil || input.Spline.Handle != 0xffff {
			return unsupportedCurrent("managed compact Point3 requires its active spline operator")
		}
		source := &currentPoint3Source{record: id.record, value: input.Point, compactPose: true, compact: input.Spline}
		if *p == nil {
			*p = make(currentKFPoints)
		}
		(*p)[id] = &currentPoint3State{source: source, value: source.value, last: -math.MaxFloat32}
		return nil
	}
	input := record.Interpolator
	if record.Type != "NiPoint3Interpolator" || input == nil || input.Data < -1 || int(input.Data) >= len(id.file.Records) {
		return errors.New("managed Point3 identity does not select its interpolator")
	}
	var keys *KFTrack
	if input.Data >= 0 {
		data := &id.file.Records[input.Data]
		if data.Type != "NiPosData" || data.Track == nil {
			return errors.New("managed Point3 lacks physical PosData")
		}
		keys = data.Track
	}
	source, err := prepareCurrentPoint3(id.record, input.Point, keys)
	if err != nil {
		return err
	}
	if *p == nil {
		*p = make(currentKFPoints)
	}
	(*p)[id] = &currentPoint3State{source: source, value: source.value, last: -math.MaxFloat32}
	return nil
}

func (p currentKFPoints) sample(track *trackBinding, at float32) ([3]float32, bool, error) {
	if track == nil || track.sourceInput.point3 == nil && track.point == nil && track.color == nil {
		return [3]float32{}, false, errors.New("managed Point3 has no bound source")
	}
	state := p[track.sourceInput]
	if input := track.sourceInput.point3; input != nil {
		if input.life.terminal || !input.loaded || input.pointKnown != 0x0fff || state != input.sampled {
			return [3]float32{}, false, unsupportedCurrent("physical Point3 sample lacks its live owning receiver")
		}
	}
	if state == nil {
		return [3]float32{}, false, errors.New("managed Point3 lacks its physical retained state")
	}
	return state.sample(at)
}

func (p currentKFPoints) clone(memos ...*currentCompactCopies) currentKFPoints {
	if p == nil {
		return nil
	}
	copy := make(currentKFPoints, len(p))
	for id, state := range p {
		value := *state
		value.compact = state.compact.snapshot(currentCompactCopyMemo(memos))
		copy[id] = &value
	}
	return copy
}
