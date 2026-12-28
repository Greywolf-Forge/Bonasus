// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
	"slices"
)

type currentBlend struct {
	life                                              *currentAnimationLifetime
	cached                                            *currentTransformInterpolator
	cachedScalar                                      *currentScalarInterpolator
	cachedPoint3                                      *currentPoint3Interpolator
	slots                                             []currentBlendSlot
	flags                                             uint8
	count, single                                     uint8
	high, next                                        int8
	threshold, singleTime, highSum, nextSum, highEase float32
	growBy                                            uint8

	last, floatValue     float32
	boolValue            byte
	pointValue           [3]float32
	colorValue           [4]float32
	pointHas, colorHas   bool
	attachment           *currentBlendAttachment
	removal              *currentBlendRemoval
	deletingInputs       bool
	deleteInputRemaining int
	inputsFreed          bool
}

type currentBlendAttachment struct {
	index        int
	track        *trackBinding
	weight, ease float32
	priority     int8
}
type currentBlendRemoval struct {
	index         uint8
	priority      int8
	phase         uint8
	local, result currentSourceRootSlot
}

type currentBlendSlot struct {
	track                          *trackBinding
	physicalInput                  currentSequenceSlot
	weight, normalized, ease, time float32
	priority                       int8
}

const currentBlendUnset = -math.MaxFloat32
const currentBlendNoSlot = uint8(0xff)

func newCurrentBlend(capacity uint8) *currentBlend {
	return newCurrentBlendBase(capacity, 1)
}

func newCurrentBlendBase(capacity, flags uint8) *currentBlend {
	b := &currentBlend{slots: make([]currentBlendSlot, int(capacity)), flags: flags,
		single: currentBlendNoSlot, high: -128, next: -128,
		singleTime: currentBlendUnset, highSum: currentBlendUnset,
		nextSum: currentBlendUnset, highEase: currentBlendUnset, growBy: 2,
		last: currentBlendUnset, floatValue: currentBlendUnset, boolValue: 2}
	for i := range b.pointValue {
		b.pointValue[i] = currentBlendUnset
	}
	for i := range b.colorValue {
		b.colorValue[i] = currentBlendUnset
	}
	for i := range b.slots {
		b.slots[i].time = currentBlendUnset
	}
	return b
}

func (b *currentBlend) invalidate() {
	b.highSum, b.nextSum, b.highEase = currentBlendUnset, currentBlendUnset, currentBlendUnset
	b.flags |= 4
}

func (b *currentBlend) includePriority(priority int8) {
	if priority > b.next {
		if priority > b.high {
			b.next, b.high = b.high, priority
		} else if priority != b.high {
			b.next = priority
		}
	}
}

func (b *currentBlend) attach(track *trackBinding, weight float32, priority int8, ease float32) (uint8, error) {
	if b == nil || track == nil {
		return currentBlendNoSlot, errors.New("CURRENT blend requires an actual input")
	}
	if b.deletingInputs || b.life != nil && b.life.terminal {
		return currentBlendNoSlot, unsupportedCurrent("CURRENT blend attach reached a terminal owner")
	}
	if b.removal != nil {
		return currentBlendNoSlot, unsupportedCurrent("CURRENT blend attach precedes its incomplete removal")
	}
	physical := b.life != nil && !b.life.snapshot
	ref := track.physicalInput.root()
	if physical {

		if ref.isNull() ||
			ref != (currentSourceRootReference{interpolator: ref.interpolator}) &&
				ref != (currentSourceRootReference{scalar: ref.scalar}) &&
				ref != (currentSourceRootReference{point3: ref.point3}) {
			return currentBlendNoSlot, unsupportedCurrent("CURRENT physical Blend input lacks its actual KF interpolator")
		}
	} else if b.life == nil && !ref.isNull() {
		return currentBlendNoSlot, unsupportedCurrent("CURRENT physical input has no constructed Blend owner")
	}
	index := 0
	if pending := b.attachment; pending != nil {
		if pending.track != track || pending.priority != priority ||
			math.Float32bits(pending.weight) != math.Float32bits(weight) ||
			math.Float32bits(pending.ease) != math.Float32bits(ease) {
			return currentBlendNoSlot, unsupportedCurrent("CURRENT blend requires continuation of its reached attachment")
		}
		index = pending.index
	} else {
		for index < len(b.slots) && b.slots[index].track != nil {
			index++
		}
		if index == len(b.slots) {
			if b.growBy == 0 {
				return currentBlendNoSlot, errors.New("CURRENT blend source growth is disabled")
			}
			capacity := len(b.slots) + int(b.growBy)
			if capacity > math.MaxUint8 {
				return currentBlendNoSlot, errors.New("CURRENT blend growth overflows source uint8 capacity")
			}
			for len(b.slots) < capacity {
				b.slots = append(b.slots, currentBlendSlot{time: currentBlendUnset})
			}
		}
		if physical {
			b.attachment = &currentBlendAttachment{index: index, track: track, weight: weight, priority: priority, ease: ease}
		}
	}
	slot := &b.slots[index]
	if physical {

		if err := slot.physicalInput.Set(ref); err != nil {
			if slot.physicalInput.value.root() == ref {
				slot.track = track
			}
			return currentBlendNoSlot, err
		}
	} else if b.life != nil && b.life.snapshot {

		slot.physicalInput = currentSequenceSlot{value: track.physicalInput}
	}
	slot.track, slot.weight, slot.priority, slot.ease = track, weight, priority, ease
	b.includePriority(priority)
	b.count++
	if b.count == 1 {
		b.single = uint8(index)
		b.cached, b.cachedScalar, b.cachedPoint3 = ref.interpolator, ref.scalar, ref.point3
	} else {
		b.single, b.singleTime, b.cached, b.cachedScalar, b.cachedPoint3 = currentBlendNoSlot, currentBlendUnset, nil, nil, nil
	}
	b.invalidate()
	b.attachment = nil
	return uint8(index), nil
}

func (b *currentBlend) detach(index uint8) error {
	if b == nil {
		return errors.New("CURRENT blend detach requires an attached physical slot")
	}
	if b.deletingInputs || b.life != nil && b.life.terminal {
		return unsupportedCurrent("CURRENT blend detach reached a terminal owner")
	}
	if b.attachment != nil {
		return unsupportedCurrent("CURRENT blend detach precedes its incomplete attachment")
	}
	if pending := b.removal; pending != nil {
		if b.life != nil && b.life.snapshot {
			return unsupportedCurrent("CURRENT snapshot cannot resume a native Blend removal")
		}
		if pending.index != index {
			return unsupportedCurrent("CURRENT blend requires continuation of its reached removal")
		}
		return b.resumePhysicalRemoval()
	}
	if int(index) >= len(b.slots) || b.slots[index].track == nil {
		return errors.New("CURRENT blend detach requires an attached physical slot")
	}
	priority := b.slots[index].priority
	if b.life == nil || b.life.snapshot {
		b.finishRemoval(index, priority)
		return nil
	}
	if b.slots[index].physicalInput.value.isNull() {
		return unsupportedCurrent("CURRENT physical Blend removal lacks its owning input slot")
	}
	b.removal = &currentBlendRemoval{index: index, priority: priority}
	return b.resumePhysicalRemoval()
}

func (b *currentBlend) resumePhysicalRemoval() error {
	p := b.removal
	slot := &b.slots[p.index]
	if p.phase == 0 {
		if err := p.local.Set(slot.physicalInput.value.root()); err != nil {
			return err
		}
		p.phase = 1
	}
	if p.phase == 1 {
		if err := slot.physicalInput.Clear(); err != nil {
			return err
		}
		slot.track = nil
		p.phase = 2
	}
	if p.phase == 2 {
		b.finishRemoval(p.index, p.priority)
		p.phase = 3
	}
	if p.phase == 3 {
		if err := p.result.Set(p.local.value); err != nil {
			return err
		}
		p.phase = 4
	}
	if p.phase == 4 {
		if err := p.local.Clear(); err != nil {
			return err
		}
		p.phase = 5
	}
	if err := p.result.Clear(); err != nil {
		return err
	}
	b.removal = nil
	return nil
}

func (b *currentBlend) finishRemoval(index uint8, priority int8) {
	b.slots[index] = currentBlendSlot{time: currentBlendUnset}
	if priority == b.high || priority == b.next {
		b.high, b.next = -128, -128
		for _, slot := range b.slots {
			if slot.track != nil {
				b.includePriority(slot.priority)
			}
		}
	}
	b.count--
	if b.count == 1 {
		for i, slot := range b.slots {
			if slot.track != nil {
				b.single = uint8(i)
			}
		}
		b.singleTime = b.slots[b.single].time
		b.cached = b.slots[b.single].physicalInput.value.interpolator
		b.cachedScalar = b.slots[b.single].physicalInput.value.scalar
		b.cachedPoint3 = b.slots[b.single].physicalInput.value.point3
	} else if b.count == 0 {
		b.single, b.singleTime, b.cached, b.cachedScalar, b.cachedPoint3 = currentBlendNoSlot, currentBlendUnset, nil, nil, nil
	}
	b.invalidate()
}

func (b *currentBlend) destroyPhysicalInputs() error {
	if b == nil {
		return nil
	}
	if b.life == nil || b.life.snapshot || !b.life.terminal {
		return unsupportedCurrent("CURRENT Blend input delete requires its physical terminal owner")
	}
	if b.attachment != nil || b.removal != nil {
		return unsupportedCurrent("CURRENT Blend input delete precedes its incomplete source operation")
	}
	if b.inputsFreed {
		return nil
	}
	if !b.deletingInputs {
		b.deletingInputs, b.deleteInputRemaining = true, len(b.slots)
	}
	for b.deleteInputRemaining > 0 {
		slot := &b.slots[b.deleteInputRemaining-1]
		if slot.track != nil && slot.physicalInput.value.isNull() {
			return unsupportedCurrent("CURRENT embedded Blend input delete lacks its physical KF owner")
		}
		if err := slot.physicalInput.releaseMember(); err != nil {
			return err
		}
		b.deleteInputRemaining--
	}
	b.inputsFreed = true
	return nil
}

func (b *currentBlend) publish(index uint8, weight, ease, at float32) error {
	if b == nil || int(index) >= len(b.slots) || b.slots[index].track == nil {
		return errors.New("CURRENT blend publication requires an attached physical slot")
	}
	if b.deletingInputs || b.life != nil && b.life.terminal || b.attachment != nil || b.removal != nil {
		return unsupportedCurrent("CURRENT blend publication requires its completed live source operation")
	}
	if b.count == 1 && b.single == index {
		b.singleTime = at
		return nil
	}
	slot := &b.slots[index]
	if slot.weight != weight {
		slot.weight = weight
		b.invalidate()
	}
	if slot.ease != ease {
		slot.ease = ease
		b.invalidate()
	}
	slot.time = at
	return nil
}

func (b *currentBlend) clone() *currentBlend {
	if b == nil {
		return nil
	}
	c := *b
	c.slots = slices.Clone(b.slots)
	if b.attachment != nil {
		pending := *b.attachment
		c.attachment = &pending
	}
	if b.removal != nil {
		pending := *b.removal
		c.removal = &pending
	}
	if b.life != nil {
		life := *b.life
		life.references, life.snapshot = 0, true
		c.life = &life
	}
	return &c
}
