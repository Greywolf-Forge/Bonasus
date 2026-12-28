// SPDX-License-Identifier: MIT
package nap

import "math"

func (s *currentSourceStream) linkLegacyFloatController(i *CurrentImport, c *currentTimeController) error {
	data, err := s.keyDataForRecord(c.clock.Data)
	if err != nil {
		return err
	}
	if !data.IsNull() && data.Kind() != "NiFloatData" {
		return unsupportedCurrent("SOURCE legacy Float Link requires physical FloatData")
	}
	input, err := newCurrentScalarInterpolator("NiFloatInterpolator")
	if err != nil {
		return err
	}

	input.record = c.record
	if err := input.data.Set(data); err != nil {
		return err
	}
	input.wire.Data = c.clock.Data
	input.loaded = true
	if err := setCurrentScalarInput(&c.scalar, input); err != nil {
		return err
	}
	if err := collapseCurrentPhysicalFloat(input); err != nil {
		return err
	}

	if i != nil && i.controls != nil && i.controls.source != nil {
		for j := range i.controls.source.channels {
			ch := &i.controls.source.channels[j]
			if ch.physicalController != c {
				continue
			}
			if err := input.bindPlayback(i.controls); err != nil {
				return err
			}
			ch.floatInput = input.floating.source
		}
	}
	return nil
}

func collapseCurrentPhysicalFloat(input *currentScalarInterpolator) error {
	if input == nil || !input.loaded || input.life.terminal || input.life.snapshot ||
		input.life.kind != "NiFloatInterpolator" || input.floating == nil || input.floating.source != nil {
		return unsupportedCurrent("physical Float Collapse requires its pre-admission input")
	}
	keys, err := input.data.Borrow().Track()
	if err != nil || keys == nil {
		return err
	}
	value := float32(-math.MaxFloat32)
	if len(keys.Keys) != 0 {
		if !legacyConstantKeys(*keys, 1) {
			return nil
		}
		value = keys.Keys[0].Value[0]
	}
	if err := input.data.Clear(); err != nil {
		return err
	}
	input.wire.Scalar, input.floating.value = value, value
	return nil
}
