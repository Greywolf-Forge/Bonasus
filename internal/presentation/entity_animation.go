// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

func (f *UnitEntityFields) PlayAnimation(wrapper *CurrentAnimationWrapper, key uint32, speed float32, _ bool, layer int32, start float32, _ float32) error {
	f.Flags |= 4
	f.Rate = speed
	if wrapper == nil {
		return nil
	}
	if layer == 0 {
		_, err := wrapper.SelectSequenceKey(key, true)
		return err
	}
	linked := nap.CurrentNoSequence
	_, err := wrapper.ActivateAdditionalSequenceKey(key, nap.CurrentActivation{
		Priority: int8(layer), ResetTime: false, Weight: 1,
		EaseIn: start, LinkedSequence: &linked,
	}, true)
	return err
}

func (f *UnitEntityFields) StopAnimation() { f.Flags &^= 4 }

func (v *CurrentAnimationWrapper) StopEntitySequence(key uint32) error {
	if v == nil {
		return nil
	}
	if err := v.requireSequenceCaller(); err != nil {
		return err
	}
	id := uint16(key)
	if _, err := v.actor.StopAdditionalSequence(id, 0); err != nil {
		return v.failure(err)
	}
	_, err := v.actor.UnloadSequence(id)
	return v.failure(err)
}
