// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func newCurrentCompactFloatInterpolator() *currentScalarInterpolator {
	raw := &KFCompactChannel{
		KFSplineSource: KFSplineSource{Start: math.MaxFloat32, Stop: -math.MaxFloat32, Data: -1, Basis: -1},
		Handle:         0xffff, Bias: math.MaxFloat32, Multiplier: math.MaxFloat32,
	}
	return &currentScalarInterpolator{
		life: currentAnimationLifetime{kind: "NiBSplineCompFloatInterpolator"}, record: -1,
		wire: KFInterpolator{Data: -1, Spline: raw}, compact: raw,
		floating: &currentFloatState{source: &currentFloatSource{record: -1, compact: raw}, last: -math.MaxFloat32},
	}
}

func (p *currentScalarInterpolator) preparePhysicalCompactFloatSampler() error {
	if p == nil || p.compact == nil || p.floating == nil || p.floating.source == nil {
		return errors.New("physical compact Float lost its typed state")
	}
	if p.scalarKnown != 0x0f || p.life.kind != "NiBSplineCompFloatInterpolator" {
		return unsupportedCurrent("physical compact Float lacks its completed scalar receiver")
	}
	if p.floating.source.compact != p.compact || p.wire.Spline != p.compact {
		return unsupportedCurrent("physical compact Float sampler lost its actual fields")
	}
	if p.floating.compact != nil {
		if p.floating.compact.data != p.compactData || p.floating.compact.basis != p.compactBasis {
			return unsupportedCurrent("physical compact Float sampler lost its actual Data/Basis aliases")
		}
		return nil
	}
	p.floating.source.record = int32(p.record)
	p.floating.compact = &currentCompactInput{dataRecord: p.compact.Data, basisRecord: p.compact.Basis,
		data: p.compactData, basis: p.compactBasis}
	return nil
}

func createNativeCurrentCompactFloatInterpolator(source *currentScalarInterpolator, c *nativeInlineCopy) (*currentScalarInterpolator, error) {
	if c == nil || source == nil || source.life.terminal || source.life.snapshot ||
		source.compact == nil || source.floating == nil || source.floating.source == nil {
		return nil, unsupportedCurrent("native compact Float lacks its live source/clone context")
	}
	fresh := newCurrentCompactFloatInterpolator()
	c.scalarCopies[source] = fresh
	fresh.record = source.record
	fresh.floating.source.record = int32(source.record)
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
	fresh.floating.value, fresh.scalarKnown = source.floating.value, source.scalarKnown
	fresh.floating.source.value, fresh.wire.Scalar = fresh.floating.value, fresh.floating.value
	fresh.compact.Handle = source.compact.Handle
	fresh.compact.Bias, fresh.compact.Multiplier = source.compact.Bias, source.compact.Multiplier
	fresh.loaded = source.loaded
	if source.floating.compact != nil {
		if err := fresh.preparePhysicalCompactFloatSampler(); err != nil {
			return fresh, err
		}
	}
	return fresh, nil
}
