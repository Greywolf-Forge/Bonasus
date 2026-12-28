// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
)

type currentBlendFloatSample func(*trackBinding, float32) (float32, bool, error)
type currentBlendBoolSample func(*trackBinding, float32) (byte, bool, error)

func (b *currentBlend) inputTime(index int, caller float32) float32 {
	if b.flags&1 == 0 {
		return caller
	}
	if b.count == 1 && int(b.single) == index {
		return b.singleTime
	}
	return b.slots[index].time
}

func (b *currentBlend) sampleFloat(caller float32, sample currentBlendFloatSample) (float32, bool, error) {
	if b == nil || sample == nil {
		return 0, false, errors.New("CURRENT Float blend lacks a sampler")
	}
	if b.count == 0 {
		b.last = caller
		return b.floatValue, false, nil
	}
	if b.count == 1 {
		index := int(b.single)
		if index >= len(b.slots) || b.slots[index].track == nil {
			return 0, false, errors.New("CURRENT Float blend single input is absent")
		}
		at := b.inputTime(index, caller)
		if at == currentBlendUnset {
			b.last = caller
			return b.floatValue, false, nil
		}
		value, valid, err := sample(b.slots[index].track, at)
		if err != nil {
			return 0, false, err
		}
		if valid {
			b.floatValue = value
		} else {
			b.floatValue = currentBlendUnset
		}
		b.last = caller
		return b.floatValue, valid, nil
	}
	if err := b.normalize(); err != nil {
		return 0, false, err
	}
	b.floatValue = 0
	denominator := float32(1)
	any := false
	for index := range b.slots {
		slot := &b.slots[index]
		if slot.track == nil || !(slot.normalized > 0) {
			continue
		}
		at := b.inputTime(index, caller)
		valid := false
		if at != currentBlendUnset {
			value, ok, err := sample(slot.track, at)
			if err != nil {
				return 0, false, err
			}
			valid = ok
			if valid {
				b.floatValue = float32(pc24.Add(pc24.Mul(float64(value), float64(slot.normalized)), float64(b.floatValue)))
				any = true
			}
		}
		if !valid {
			denominator = float32(pc24.Sub(float64(denominator), float64(slot.normalized)))
		}
	}
	b.floatValue = float32(pc24.Div(float64(b.floatValue), float64(denominator)))
	if !any {
		b.floatValue = currentBlendUnset
	}
	b.last = caller
	return b.floatValue, any, nil
}

func (b *currentBlend) sampleBool(caller float32, sample currentBlendBoolSample) (byte, bool, error) {
	if b == nil || sample == nil {
		return 0, false, errors.New("CURRENT Bool blend lacks a sampler")
	}
	if b.count == 0 {
		b.last = caller
		return b.boolValue, false, nil
	}
	if b.count == 1 {
		index := int(b.single)
		if index >= len(b.slots) || b.slots[index].track == nil {
			return 0, false, errors.New("CURRENT Bool blend single input is absent")
		}
		at := b.inputTime(index, caller)
		if at == currentBlendUnset {
			b.last = caller
			return b.boolValue, false, nil
		}
		value, valid, err := sample(b.slots[index].track, at)
		if err != nil {
			return 0, false, err
		}
		if valid {
			b.boolValue = value
		} else {
			b.boolValue = 2
		}
		b.last = caller
		if !valid {
			return 0, false, nil
		}
		return value, true, nil
	}
	if err := b.normalize(); err != nil {
		return 0, false, err
	}
	value, denominator := float32(0), float32(1)
	any := false
	for index := range b.slots {
		slot := &b.slots[index]
		if slot.track == nil || !(slot.normalized > 0) {
			continue
		}
		at := b.inputTime(index, caller)
		valid := false
		if at != currentBlendUnset {
			input, ok, err := sample(slot.track, at)
			if err != nil {
				return 0, false, err
			}
			valid = ok
			if valid {
				value = float32(pc24.Add(pc24.Mul(float64(input), float64(slot.normalized)), float64(value)))
				any = true
			}
		}
		if !valid {
			denominator = float32(pc24.Sub(float64(denominator), float64(slot.normalized)))
		}
	}
	if !any {
		b.boolValue = 2
		b.last = caller
		return 0, false, nil
	}
	b.boolValue = 0

	if !(pc24.Div(float64(value), float64(denominator)) < .5) {
		b.boolValue = 1
	}
	b.last = caller
	return b.boolValue, true, nil
}
