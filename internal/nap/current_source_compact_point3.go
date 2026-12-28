// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
)

func currentCompactSourceBytes(r *kfReader, source *nifRecordReader, n uint64, store func([]byte) error) {
	if r.err != nil {
		return
	}
	source.cursor.offset = r.offset
	fields := nifFields{r: source}
	fields.sourceBytes(n, store)
	r.offset, r.err = source.cursor.offset, fields.err
}

func storeCurrentCompactFloat(target *float32, raw []byte) {
	var bits [4]byte
	binary.LittleEndian.PutUint32(bits[:], math.Float32bits(*target))
	copy(bits[:], raw)
	*target = math.Float32frombits(binary.LittleEndian.Uint32(bits[:]))
}

func (s *currentSourceStream) loadCompactPoint3(r *kfReader, source *nifRecordReader, p *currentPoint3Interpolator) (*KFInterpolator, error) {
	if p == nil || p.compact == nil || p.sampled == nil || p.sampled.source == nil {
		return nil, errors.New("SOURCE compact Point3 lost its factory receiver")
	}
	raw := p.compact
	for _, target := range []*float32{&raw.Start, &raw.Stop} {
		currentCompactSourceBytes(r, source, 4, func(bytes []byte) error {
			storeCurrentCompactFloat(target, bytes)
			return nil
		})
		if r.err != nil {
			return nil, r.err
		}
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
	if err := setCurrentCompactDataOwner(&p.compactData, &p.compactDataPending, data); err != nil {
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
	if err := setCurrentCompactBasisOwner(&p.compactBasis, &p.compactBasisPending, basis); err != nil {
		return nil, err
	}

	for axis := range p.sampled.value {
		currentCompactSourceBytes(r, source, 4, func(bytes []byte) error {
			storeCurrentCompactFloat(&p.sampled.value[axis], bytes)
			p.pointKnown |= uint16((1<<len(bytes))-1) << (4 * axis)
			return nil
		})
		if r.err != nil {
			return nil, r.err
		}
	}
	currentCompactSourceBytes(r, source, 4, func(bytes []byte) error {
		var bits [4]byte
		binary.LittleEndian.PutUint32(bits[:], raw.Handle)
		copy(bits[:], bytes)
		raw.Handle = binary.LittleEndian.Uint32(bits[:])
		return nil
	})
	if r.err != nil {
		return nil, r.err
	}

	currentCompactSourceBytes(r, source, 8, func(bytes []byte) error {
		var bits [8]byte
		binary.LittleEndian.PutUint32(bits[:4], math.Float32bits(raw.Bias))
		binary.LittleEndian.PutUint32(bits[4:], math.Float32bits(raw.Multiplier))
		copy(bits[:], bytes)
		raw.Bias = math.Float32frombits(binary.LittleEndian.Uint32(bits[:4]))
		raw.Multiplier = math.Float32frombits(binary.LittleEndian.Uint32(bits[4:]))
		return nil
	})
	if r.err != nil {
		return nil, r.err
	}
	p.sampled.source.record, p.sampled.source.value = int32(p.record), p.sampled.value
	p.loaded = true
	wire := *raw
	return &KFInterpolator{Data: -1, Point: p.sampled.value, Spline: &wire}, nil
}
