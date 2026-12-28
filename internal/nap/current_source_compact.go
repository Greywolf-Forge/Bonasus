// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"io"
)

func isCurrentPhysicalCompactKind(kind string) bool {
	return kind == "NiBSplineCompTransformInterpolator" || kind == "NiBSplineCompPoint3Interpolator" || kind == "NiBSplineCompFloatInterpolator" || kind == "NiBSplineData" || kind == "NiBSplineBasisData"
}

func (s *currentSourceStream) constructCompact(record int, kind string) error {
	entry := &s.records[record]
	var ref currentSourceRootReference
	switch kind {
	case "NiBSplineCompTransformInterpolator":
		p := newCurrentCompactTransformInterpolator()
		p.record = record
		ref.interpolator = p
	case "NiBSplineCompPoint3Interpolator":
		p := newCurrentCompactPoint3Interpolator()
		p.record = record
		p.sampled.source.record = int32(record)
		ref.point3 = p
	case "NiBSplineCompFloatInterpolator":
		p := newCurrentCompactFloatInterpolator()
		p.record = record
		p.floating.source.record = int32(record)
		ref.scalar = p
	case "NiBSplineData":
		d := newCurrentPhysicalCompactData()
		d.record = record
		ref.compactData = d
	case "NiBSplineBasisData":
		b := newCurrentPhysicalCompactBasis()
		b.record = record
		ref.compactBasis = b
	default:
		return errors.New("SOURCE compact factory kind is not qualified")
	}
	if err := ref.retain(); err != nil {
		return err
	}
	entry.interpolator, entry.point3, entry.scalar = ref.interpolator, ref.point3, ref.scalar
	entry.compactData, entry.compactBasis = ref.compactData, ref.compactBasis
	if err := ref.retain(); err != nil {
		return err
	}
	return ref.release()
}

func (s *currentSourceStream) loadCompactTransform(r *kfReader, p *currentTransformInterpolator) (*KFCompact, error) {
	if p == nil || p.compact == nil {
		return nil, errors.New("SOURCE compact Transform lost its factory receiver")
	}
	if r.version < 0x0a01006e {
		return nil, unsupportedCurrent("SOURCE compact Transform legacy pose-validity Load is not qualified")
	}
	raw := p.compact
	for _, field := range []*float32{&raw.Start, &raw.Stop} {
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		*field = value
	}
	id := r.refRole("reference[0]")
	if r.err != nil {
		return nil, r.err
	}
	raw.Data = id
	var data *currentCompactData
	if id >= 0 {
		data = s.records[id].compactData
		if data == nil {
			return nil, unsupportedCurrent("SOURCE compact Data #%d lacks its actual physical receiver", id)
		}
	}
	if err := setCurrentCompactData(p, data); err != nil {
		return nil, err
	}
	id = r.refRole("reference[1]")
	if r.err != nil {
		return nil, r.err
	}
	raw.Basis = id
	var basis *currentCompactBasis
	if id >= 0 {
		basis = s.records[id].compactBasis
		if basis == nil {
			return nil, unsupportedCurrent("SOURCE compact Basis #%d lacks its actual physical receiver", id)
		}
	}
	if err := setCurrentCompactBasis(p, basis); err != nil {
		return nil, err
	}
	for _, fields := range [][]float32{raw.Pose.Translation[:], raw.Pose.Rotation[:]} {
		for j := range fields {
			value := r.f()
			if r.err != nil {
				return nil, r.err
			}
			fields[j] = value
			p.value.Pose = raw.Pose
		}
	}
	value := r.f()
	if r.err != nil {
		return nil, r.err
	}
	raw.Pose.Scale = value
	p.value.Pose = raw.Pose
	for j := range raw.Handles {
		value := r.word()
		if r.err != nil {
			return nil, r.err
		}
		raw.Handles[j] = value
	}
	for j := range raw.Ranges {
		value := r.f()
		if r.err != nil {
			return nil, r.err
		}
		raw.Ranges[j] = value
	}
	p.loaded = true
	view := *raw
	return &view, nil
}

func loadCurrentCompactData(r *kfReader, d *currentCompactData) error {
	if d == nil || !d.physical || d.source == nil {
		return errors.New("SOURCE compact Data lost its factory receiver")
	}
	d.floatCount = r.word()
	if r.err != nil {
		return r.err
	}
	if d.floatCount != 0 {
		d.allocated |= 1
		if uint64(d.floatCount) > uint64(r.remaining()/4) {
			return io.ErrUnexpectedEOF
		}
		d.source.FloatPoints = make([]float32, int(d.floatCount))
		for j := range d.source.FloatPoints {
			value := r.f()
			if r.err != nil {
				return r.err
			}
			d.source.FloatPoints[j] = value
		}
	}
	d.shortCount = r.word()
	if r.err != nil {
		return r.err
	}
	if d.shortCount != 0 {
		d.allocated |= 2
		if uint64(d.shortCount) > uint64(r.remaining()/2) {
			return io.ErrUnexpectedEOF
		}
		d.source.ShortPoints = make([]int16, int(d.shortCount))
		for j := range d.source.ShortPoints {
			value := r.half()
			if r.err != nil {
				return r.err
			}
			d.source.ShortPoints[j] = int16(value)
		}
	}
	d.loaded = true
	return nil
}

func loadCurrentCompactBasis(r *kfReader, b *currentCompactBasis) error {
	if b == nil || !b.physical {
		return errors.New("SOURCE compact Basis lost its factory receiver")
	}
	count := r.word()
	if r.err != nil {
		return r.err
	}
	b.store(0, count)
	b.loaded = true
	return nil
}
