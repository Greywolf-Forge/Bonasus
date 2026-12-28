// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/pc24"
)

type currentBlendPoint3Sample func(*trackBinding, float32) ([3]float32, bool, error)
type currentBlendColorSample func(*trackBinding, float32) ([4]float32, bool, error)

func (b *currentBlend) samplePoint3(caller float32, sample currentBlendPoint3Sample) ([3]float32, bool, error) {
	if b == nil || sample == nil {
		return [3]float32{}, false, errors.New("CURRENT Point3 blend lacks a sampler")
	}
	valid, err := b.sampleVector(caller, b.pointValue[:], &b.pointHas, func(track *trackBinding, at float32) ([4]float32, bool, error) {
		value, valid, err := sample(track, at)
		return [4]float32{value[0], value[1], value[2]}, valid, err
	})
	return b.pointValue, valid, err
}

func (b *currentBlend) sampleColor(caller float32, sample currentBlendColorSample) ([4]float32, bool, error) {
	if b == nil || sample == nil {
		return [4]float32{}, false, errors.New("CURRENT ColorA blend lacks a sampler")
	}
	valid, err := b.sampleVector(caller, b.colorValue[:], &b.colorHas, sample)
	return b.colorValue, valid, err
}

func (b *currentBlend) sampleVector(caller float32, value []float32, has *bool, sample currentBlendColorSample) (bool, error) {
	if b.count == 0 {
		b.last = caller
		return false, nil
	}
	if b.count == 1 {
		index := int(b.single)
		if index >= len(b.slots) || b.slots[index].track == nil {
			return false, errors.New("CURRENT vector blend single input is absent")
		}
		at := b.inputTime(index, caller)
		if at == currentBlendUnset {
			b.last = caller
			return false, nil
		}
		input, valid, err := sample(b.slots[index].track, at)
		if err != nil {
			return false, err
		}
		for component := range value {
			value[component] = currentBlendUnset
			if valid {
				value[component] = input[component]
			}
		}

		b.last = caller
		return valid, nil
	}
	if err := b.normalize(); err != nil {
		return false, err
	}
	*has = false
	for component := range value {
		value[component] = 0
	}
	if len(value) == 4 {

		value[3] = 1
	}
	denominator := float32(1)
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
				return false, err
			}
			valid = ok
			if valid {
				for component := range value {
					product := pc24.Mul(float64(input[component]), float64(slot.normalized))

					if len(value) == 4 || component != 0 {
						product = float64(float32(product))
					}
					value[component] = float32(pc24.Add(product, float64(value[component])))
				}
				*has = true
			}
		}
		if !valid {
			denominator = float32(pc24.Sub(float64(denominator), float64(slot.normalized)))
		}
	}
	if *has {
		inverse := pc24.Div(1, float64(denominator))
		for component := range value {
			value[component] = float32(pc24.Mul(inverse, float64(value[component])))
		}
	} else {
		for component := range value {
			value[component] = currentBlendUnset
		}
	}
	b.last = caller
	return *has, nil
}
