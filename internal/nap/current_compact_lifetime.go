// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func newCurrentCompactTransformInterpolator() *currentTransformInterpolator {
	p := newCurrentTransformInterpolator()
	p.life.kind = "NiBSplineCompTransformInterpolator"
	p.compact = &KFCompact{
		KFSplineSource: KFSplineSource{Start: math.MaxFloat32, Stop: -math.MaxFloat32, Data: -1, Basis: -1},
		Pose:           p.value.Pose, Handles: [3]uint32{0xffff, 0xffff, 0xffff},
		Ranges: [6]float32{math.MaxFloat32, math.MaxFloat32, math.MaxFloat32, math.MaxFloat32, math.MaxFloat32, math.MaxFloat32},
	}
	return p
}

func newCurrentPhysicalCompactData() *currentCompactData {
	return &currentCompactData{source: &KFRecord{Type: "NiBSplineData"},
		life: currentAnimationLifetime{kind: "NiBSplineData"}, record: -1, physical: true}
}
func newCurrentPhysicalCompactBasis() *currentCompactBasis {
	b := newCurrentCompactBasis(0)
	b.life = currentAnimationLifetime{kind: "NiBSplineBasisData"}
	b.record, b.physical = -1, true
	return b
}
func (d *currentCompactData) retain() error {
	if d == nil {
		return nil
	}
	if !d.physical {
		return unsupportedCurrent("compact Data ownership requires its physical receiver")
	}
	return d.life.retain()
}
func (d *currentCompactData) release() error {
	if d == nil {
		return nil
	}
	if !d.physical {
		return unsupportedCurrent("compact Data terminal requires its physical receiver")
	}
	return d.life.release(func() error {

		for d.life.phase < 2 {
			d.freed |= 1 << d.life.phase
			d.life.phase++
		}
		d.life.retired = true
		return nil
	})
}
func (b *currentCompactBasis) retain() error {
	if b == nil {
		return nil
	}
	if !b.physical {
		return unsupportedCurrent("compact Basis ownership requires its physical receiver")
	}
	return b.life.retain()
}
func (b *currentCompactBasis) release() error {
	if b == nil {
		return nil
	}
	if !b.physical {
		return unsupportedCurrent("compact Basis terminal requires its physical receiver")
	}
	return b.life.release(func() error {

		b.life.retired = true
		return nil
	})
}

func setCurrentCompactData(p *currentTransformInterpolator, value *currentCompactData) error {
	return setCurrentCompactDataOwner(&p.compactData, &p.compactDataPending, value)
}

func setCurrentCompactDataOwner(slot **currentCompactData, pending *bool, value *currentCompactData) error {
	if *pending {
		if err := (*slot).retain(); err != nil {
			return err
		}
		*pending = false
	}
	if (*slot) == value {
		return nil
	}
	if value != nil && (!value.physical || value.life.terminal || value.life.snapshot) {
		return unsupportedCurrent("compact Data store requires a live physical receiver")
	}
	if err := (*slot).release(); err != nil {
		return err
	}
	(*slot) = value
	if value != nil {
		*pending = true
		if err := value.retain(); err != nil {
			return err
		}
		*pending = false
	}
	return nil
}
func setCurrentCompactBasis(p *currentTransformInterpolator, value *currentCompactBasis) error {
	return setCurrentCompactBasisOwner(&p.compactBasis, &p.compactBasisPending, value)
}

func setCurrentCompactBasisOwner(slot **currentCompactBasis, pending *bool, value *currentCompactBasis) error {
	if *pending {
		if err := (*slot).retain(); err != nil {
			return err
		}
		*pending = false
	}
	if (*slot) == value {
		return nil
	}
	if value != nil && (!value.physical || value.life.terminal || value.life.snapshot) {
		return unsupportedCurrent("compact Basis store requires a live physical receiver")
	}
	if err := (*slot).release(); err != nil {
		return err
	}
	(*slot) = value
	if value != nil {
		*pending = true
		if err := value.retain(); err != nil {
			return err
		}
		*pending = false
	}
	return nil
}

func (p *currentTransformInterpolator) destroyCompact() error {
	return destroyCurrentCompactOwners(&p.life, p.compactData, p.compactBasis, &p.compactDataPending, &p.compactBasisPending)
}

func destroyCurrentCompactOwners(life *currentAnimationLifetime, data *currentCompactData, basis *currentCompactBasis, dataPending, basisPending *bool) error {
	if life.phase == 0 {
		if *basisPending {
			if err := basis.retain(); err != nil {
				return err
			}
			*basisPending = false
		}
		if err := basis.release(); err != nil {
			return err
		}
		life.phase = 1
	}
	if life.phase == 1 {
		if *dataPending {
			if err := data.retain(); err != nil {
				return err
			}
			*dataPending = false
		}
		if err := data.release(); err != nil {
			return err
		}
		life.phase = 2
	}
	life.retired = true
	return nil
}

func (c *nativeInlineCopy) compactBasis(source *currentCompactBasis) (*currentCompactBasis, error) {
	if source == nil {
		return nil, nil
	}
	if value := c.compactBasisCopies[source]; value != nil {
		return value, nil
	}
	if !source.physical || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native compact Basis requires its live physical receiver")
	}
	fresh := newCurrentPhysicalCompactBasis()
	c.compactBasisCopies[source] = fresh
	fresh.record = source.record
	fresh.words, fresh.known = source.words, source.known
	fresh.loaded = source.loaded
	return fresh, nil
}

func createNativeCurrentCompactTransformInterpolator(source *currentTransformInterpolator, c *nativeInlineCopy) (*currentTransformInterpolator, error) {
	if c == nil || source == nil || source.compact == nil || source.life.terminal || source.life.snapshot {
		return nil, unsupportedCurrent("native compact Transform lacks live source/clone context")
	}
	fresh := newCurrentCompactTransformInterpolator()
	c.transformCopies[source] = fresh
	fresh.record = source.record
	fresh.compact.Stop, fresh.compact.Start = source.compact.Stop, source.compact.Start
	if err := setCurrentCompactData(fresh, source.compactData); err != nil {
		return fresh, err
	}
	fresh.compact.Data = source.compact.Data
	basis, err := c.compactBasis(source.compactBasis)
	if err != nil {
		return fresh, err
	}
	if err := setCurrentCompactBasis(fresh, basis); err != nil {
		return fresh, err
	}
	fresh.compact.Basis = source.compact.Basis
	fresh.value.Pose = source.retainedTransformPose()
	fresh.compact.Pose = fresh.value.Pose
	fresh.compact.Handles = source.compact.Handles
	fresh.compact.Ranges = source.compact.Ranges
	fresh.loaded = source.loaded
	if source.sampled != nil {
		if err := fresh.preparePhysicalCompactSampler(); err != nil {
			return fresh, err
		}
	}
	return fresh, nil
}

func (p *currentTransformInterpolator) preparePhysicalCompactSampler() error {
	if p == nil || p.compact == nil {
		return errors.New("physical compact sampler lacks its typed input")
	}
	if p.sampled != nil {
		if p.sampled.compact == nil || p.sampled.compact.data != p.compactData ||
			p.sampled.compact.basis != p.compactBasis || p.sampled.source == nil || p.sampled.source.compact != p.compact {
			return unsupportedCurrent("physical compact sampler lost its actual Data/Basis aliases")
		}
		return nil
	}
	source := &currentTransformSource{record: int32(p.record), pose: p.value.Pose, compact: p.compact}
	p.sampled = &currentTransformState{source: source, value: p.value.Pose, last: p.last,
		compact: &currentCompactInput{dataRecord: p.compact.Data, basisRecord: p.compact.Basis,
			data: p.compactData, basis: p.compactBasis}}
	return nil
}
