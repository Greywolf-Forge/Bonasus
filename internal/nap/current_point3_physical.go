// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func isCurrentPhysicalPoint3Kind(kind string) bool {
	return kind == "NiPoint3Interpolator" || kind == "NiBSplineCompPoint3Interpolator"
}

func newCurrentPoint3Interpolator() *currentPoint3Interpolator {
	value := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	return &currentPoint3Interpolator{
		life: currentAnimationLifetime{kind: "NiPoint3Interpolator"}, record: -1, pointKnown: 0x0fff,
		sampled: &currentPoint3State{source: &currentPoint3Source{record: -1, value: value},
			value: value, last: -math.MaxFloat32},
	}
}

func (p *currentPoint3Interpolator) preparePhysicalPoint3Sampler() error {
	if p == nil || p.life.terminal || p.life.snapshot || !p.loaded || p.pointKnown != 0x0fff ||
		p.sampled == nil || p.sampled.source == nil {
		return unsupportedCurrent("physical Point3 sampler lacks its live completed input")
	}
	if p.compact != nil {
		if p.life.kind != "NiBSplineCompPoint3Interpolator" {
			return unsupportedCurrent("physical Point3 has foreign compact fields")
		}
		return p.preparePhysicalCompactSampler()
	}
	if p.life.kind != "NiPoint3Interpolator" || p.compactData != nil || p.compactBasis != nil || p.sampled.compact != nil {
		return unsupportedCurrent("physical ordinary Point3 has foreign input fields")
	}
	data := p.data.Borrow()
	keys, err := data.Track()
	if err != nil {
		return err
	}
	if !data.IsNull() && data.Kind() != "NiPosData" {
		return unsupportedCurrent("physical Point3 owns foreign key Data")
	}
	if keys != nil && len(keys.Keys) != 0 && data.data.point3Source == nil {
		return unsupportedCurrent("physical PosData has no completed Point3 Fill")
	}
	source := p.sampled.source
	source.record, source.keys = int32(p.record), keys
	source.derived, source.tcb = nil, nil
	if data.data != nil && data.data.point3Source != nil {
		source.derived, source.tcb = data.data.point3Source.derived, data.data.point3Source.tcb
	}
	return nil
}

func (p *currentPoint3Interpolator) bindPoint3Playback(b *InlinePlayback) error {
	if b == nil {
		return errors.New("physical Point3 has no playback view")
	}
	if err := p.preparePhysicalPoint3Sampler(); err != nil {
		return err
	}
	if b.points == nil {
		b.points = make(map[int32]*currentPoint3State)
	}
	b.points[int32(p.record)] = p.sampled
	return nil
}

func (c *nativeInlineCopy) ordinaryPoint3Input(source *currentPoint3Interpolator) (*currentPoint3Interpolator, error) {
	if source.life.kind != "NiPoint3Interpolator" {
		return nil, unsupportedCurrent("native ordinary Point3 lacks its typed receiver")
	}
	fresh := newCurrentPoint3Interpolator()
	c.point3Copies[source] = fresh
	fresh.record = source.record
	fresh.sampled.value, fresh.pointKnown = source.sampled.value, source.pointKnown
	if err := fresh.data.Set(source.data.Borrow()); err != nil {
		return fresh, err
	}
	fresh.sampled.key = source.sampled.key
	prepared := *source.sampled.source
	prepared.record, prepared.value = int32(source.record), fresh.sampled.value
	fresh.sampled.source = &prepared
	fresh.loaded = source.loaded
	return fresh, nil
}
