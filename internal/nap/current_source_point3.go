// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *currentSourceStream) loadPoint3Interpolator(r *kfReader, source *nifRecordReader, p *currentPoint3Interpolator) (*KFInterpolator, error) {
	if p == nil || p.life.kind != "NiPoint3Interpolator" || p.sampled == nil || p.sampled.source == nil {
		return nil, errors.New("SOURCE Point3 lost its factory receiver")
	}
	for axis := range p.sampled.value {
		currentCompactSourceBytes(r, source, 4, func(bytes []byte) error {
			storeCurrentCompactFloat(&p.sampled.value[axis], bytes)
			return nil
		})
		if r.err != nil {
			return nil, r.err
		}
	}
	id := r.refRole("point3-data")
	if r.err != nil {
		return nil, r.err
	}
	data, err := s.keyDataForRecord(id)
	if err != nil {
		return nil, err
	}
	if !data.IsNull() && data.Kind() != "NiPosData" {
		return nil, unsupportedCurrent("SOURCE Point3 requires actual NiPosData")
	}
	if err := p.data.Set(data); err != nil {
		return nil, err
	}
	p.sampled.source.record, p.sampled.source.value = int32(p.record), p.sampled.value
	p.loaded = true
	return &KFInterpolator{Data: id, Point: p.sampled.value}, nil
}
