// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/pc24"
)

type currentBlendTransformSample func(*trackBinding, float32) (KFTransform, bool, error)
type currentBlendTransformSampleInto func(*trackBinding, float32, *KFTransform) (bool, error)

func currentBlendInvalidTransform() KFTransform {
	return KFTransform{Translation: [3]float32{currentBlendUnset}, Rotation: [4]float32{0, currentBlendUnset}, Scale: currentBlendUnset}
}

func (b *currentBlend) sampleTransform(caller float32, sample currentBlendTransformSample) (KFTransform, bool, error) {
	out := currentBlendInvalidTransform()
	if sample == nil {
		return out, false, errors.New("CURRENT Transform blend lacks a sampler")
	}
	valid, err := b.updateTransform(caller, &out, func(track *trackBinding, at float32, out *KFTransform) (bool, error) {
		value, valid, err := sample(track, at)
		if err == nil && valid {
			*out = value
		}
		return valid, err
	})
	return out, valid, err
}

func invalidateCurrentBlendTransform(out *KFTransform) {
	out.Translation[0], out.Rotation[1], out.Scale = currentBlendUnset, currentBlendUnset, currentBlendUnset
}

func (b *currentBlend) updateTransform(caller float32, out *KFTransform, sample currentBlendTransformSampleInto) (bool, error) {
	if b == nil || out == nil || sample == nil {
		return false, errors.New("CURRENT Transform blend lacks its caller output or sampler")
	}
	if b.count == 0 {
		b.last = caller
		return false, nil
	}
	if b.count == 1 {
		index := int(b.single)
		if index >= len(b.slots) || b.slots[index].track == nil {
			return false, errors.New("CURRENT Transform blend single input is absent")
		}
		at := b.inputTime(index, caller)
		if at == currentBlendUnset {
			invalidateCurrentBlendTransform(out)
			b.last = caller
			return false, nil
		}
		valid, err := sample(b.slots[index].track, at, out)
		if err != nil {
			return false, err
		}
		if !valid {
			invalidateCurrentBlendTransform(out)
		}
		b.last = caller
		return valid, nil
	}
	if err := b.normalize(); err != nil {
		return false, err
	}
	var translation [3]float32
	var rotation [4]float32
	scale := float32(0)
	translationDenominator, scaleDenominator := float32(1), float32(1)
	hasTranslation, hasRotation, hasScale := false, false, false
	for index := range b.slots {
		slot := &b.slots[index]
		if slot.track == nil || !(slot.normalized > 0) {
			continue
		}
		at := b.inputTime(index, caller)
		value, valid := currentLegacyUnsetTransform(), false
		if at != currentBlendUnset {
			var err error
			valid, err = sample(slot.track, at, &value)
			if err != nil {
				return false, err
			}
		}
		weight := float64(slot.normalized)
		if !valid {
			translationDenominator = float32(pc24.Sub(float64(translationDenominator), weight))
			scaleDenominator = float32(pc24.Sub(float64(scaleDenominator), weight))
			continue
		}
		if value.Translation[0] != currentBlendUnset {

			translation[0] = float32(pc24.Add(pc24.Mul(float64(value.Translation[0]), weight), float64(translation[0])))
			for component := 1; component < 3; component++ {
				product := float32(pc24.Mul(float64(value.Translation[component]), weight))
				translation[component] = float32(pc24.Add(float64(translation[component]), float64(product)))
			}
			hasTranslation = true
		} else {
			translationDenominator = float32(pc24.Sub(float64(translationDenominator), weight))
		}
		if value.Rotation[1] != currentBlendUnset {
			q := value.Rotation
			if hasRotation {

				dot := pc24.Mul(float64(q[3]), float64(rotation[3]))
				for component := 2; component >= 0; component-- {
					dot = pc24.Add(dot, pc24.Mul(float64(q[component]), float64(rotation[component])))
				}
				if dot < 0 {
					for component := range q {
						q[component] = -q[component]
					}
				}
			}
			for component := range rotation {
				product := float32(pc24.Mul(float64(q[component]), weight))
				rotation[component] = float32(pc24.Add(float64(rotation[component]), float64(product)))
			}
			hasRotation = true
		}
		if value.Scale != currentBlendUnset {
			scale = float32(pc24.Add(pc24.Mul(float64(value.Scale), weight), float64(scale)))
			hasScale = true
		} else {
			scaleDenominator = float32(pc24.Sub(float64(scaleDenominator), weight))
		}
	}

	invalidateCurrentBlendTransform(out)
	if hasTranslation {
		inverse := pc24.Div(1, float64(translationDenominator))
		for component := range translation {
			out.Translation[component] = float32(pc24.Mul(float64(translation[component]), inverse))
		}
	}
	if hasRotation {

		lengthSquared := pc24.Mul(float64(rotation[0]), float64(rotation[0]))
		for component := 1; component < 4; component++ {
			lengthSquared = pc24.Add(lengthSquared, pc24.Mul(float64(rotation[component]), float64(rotation[component])))
		}
		inverse := float32(pc24.Div(1, pc24.Sqrt(lengthSquared)))
		for component := range rotation {
			out.Rotation[component] = float32(pc24.Mul(float64(rotation[component]), float64(inverse)))
		}
	}
	if hasScale {
		out.Scale = float32(pc24.Div(float64(scale), float64(scaleDenominator)))
	}
	b.last = caller
	return out.Translation[0] != currentBlendUnset || out.Rotation[1] != currentBlendUnset || out.Scale != currentBlendUnset, nil
}
