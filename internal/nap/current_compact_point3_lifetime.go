// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentPoint3Interpolator struct {
	life                                    currentAnimationLifetime
	record                                  int
	data                                    CurrentKeyDataSlot
	compact                                 *KFCompactChannel
	compactData                             *currentCompactData
	compactBasis                            *currentCompactBasis
	compactDataPending, compactBasisPending bool
	sampled                                 *currentPoint3State
	pointKnown                              uint16
	loaded                                  bool
}

func newCurrentCompactPoint3Interpolator() *currentPoint3Interpolator {
	raw := &KFCompactChannel{
		KFSplineSource: KFSplineSource{Start: math.MaxFloat32, Stop: -math.MaxFloat32, Data: -1, Basis: -1},
		Handle:         0xffff, Bias: math.MaxFloat32, Multiplier: math.MaxFloat32,
	}
	return &currentPoint3Interpolator{
		life: currentAnimationLifetime{kind: "NiBSplineCompPoint3Interpolator"}, record: -1, compact: raw,
		sampled: &currentPoint3State{source: &currentPoint3Source{record: -1, compact: raw}, last: -math.MaxFloat32},
	}
}

func (p *currentPoint3Interpolator) retain() error {
	if p == nil {
		return nil
	}
	return p.life.retain()
}
func (p *currentPoint3Interpolator) release() error {
	if p == nil {
		return nil
	}
	return p.life.release(func() error {
		if p.compact != nil {
			return destroyCurrentCompactOwners(&p.life, p.compactData, p.compactBasis, &p.compactDataPending, &p.compactBasisPending)
		}
		if p.life.phase == 0 {
			if err := p.data.Release(); err != nil {
				return err
			}
			p.life.phase = 1
		}

		p.life.retired = true
		return nil
	})
}

func (p *currentPoint3Interpolator) preparePhysicalCompactSampler() error {
	if p == nil || p.compact == nil || p.sampled == nil || p.sampled.source == nil {
		return errors.New("physical compact Point3 lost its typed state")
	}
	if p.sampled.source.compact != p.compact {
		return unsupportedCurrent("physical compact Point3 sampler lost its actual fields")
	}
	if p.sampled.compact != nil {
		if p.sampled.compact.data != p.compactData || p.sampled.compact.basis != p.compactBasis {
			return unsupportedCurrent("physical compact Point3 sampler lost its actual Data/Basis aliases")
		}
		return nil
	}
	p.sampled.source.record = int32(p.record)
	p.sampled.compact = &currentCompactInput{dataRecord: p.compact.Data, basisRecord: p.compact.Basis,
		data: p.compactData, basis: p.compactBasis}
	return nil
}

func (c *nativeInlineCopy) point3Input(source *currentPoint3Interpolator) (*currentPoint3Interpolator, error) {
	if source == nil {
		return nil, nil
	}
	if c == nil {
		return nil, errors.New("native Point3 has no clone context")
	}
	if value := c.point3Copies[source]; value != nil {
		return value, nil
	}
	if source.life.terminal || source.life.snapshot || source.sampled == nil || source.sampled.source == nil {
		return nil, unsupportedCurrent("native Point3 lacks its live physical receiver")
	}
	if source.compact == nil {
		return c.ordinaryPoint3Input(source)
	}
	fresh := newCurrentCompactPoint3Interpolator()
	c.point3Copies[source] = fresh
	fresh.record = source.record
	fresh.sampled.source.record = int32(source.record)
	fresh.compact.Stop, fresh.compact.Start = source.compact.Stop, source.compact.Start
	if err := setCurrentCompactDataOwner(&fresh.compactData, &fresh.compactDataPending, source.compactData); err != nil {
		return fresh, err
	}
	fresh.compact.Data = source.compact.Data
	basis, err := c.compactBasis(source.compactBasis)
	if err != nil {
		return fresh, err
	}
	if err := setCurrentCompactBasisOwner(&fresh.compactBasis, &fresh.compactBasisPending, basis); err != nil {
		return fresh, err
	}
	fresh.compact.Basis = source.compact.Basis
	fresh.sampled.value, fresh.pointKnown = source.sampled.value, source.pointKnown
	fresh.sampled.source.value = fresh.sampled.value
	fresh.compact.Handle = source.compact.Handle
	fresh.compact.Bias, fresh.compact.Multiplier = source.compact.Bias, source.compact.Multiplier
	fresh.loaded = source.loaded
	if source.sampled.compact != nil {
		if err := fresh.preparePhysicalCompactSampler(); err != nil {
			return fresh, err
		}
	}
	return fresh, nil
}

func (m *currentAnimationSnapshot) point3(p *currentPoint3Interpolator) *currentPoint3Interpolator {
	if p == nil {
		return nil
	}
	if v := m.point3Inputs[p]; v != nil {
		return v
	}
	v := *p
	m.point3Inputs[p] = &v
	v.life.references, v.life.snapshot = 0, true
	v.data.data = m.keyData.Reference(p.data.Borrow()).data
	v.compactData, v.compactBasis = m.compacts.cloneData(p.compactData), m.compacts.cloneBasis(p.compactBasis)
	if p.compact != nil {
		raw := *p.compact
		v.compact = &raw
	}
	if p.sampled != nil {
		state := *p.sampled
		v.sampled = &state
		if p.sampled.source != nil {
			source := *p.sampled.source
			source.compact = v.compact
			if p.compact == nil && source.keys != nil {
				if p.data.data == nil || source.keys != &p.data.data.track || v.data.data == nil {
					if m.issue == nil {
						m.issue = unsupportedCurrent("Point3 snapshot lost its actual PosData alias")
					}
				} else {
					source.keys = &v.data.data.track
					if data := v.data.data.point3Source; data != nil {
						source.derived, source.tcb = data.derived, data.tcb
					}
				}
			}
			state.source = &source
		}
		state.compact = p.sampled.compact.snapshot(m.compacts)
	}
	return &v
}
