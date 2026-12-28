// SPDX-License-Identifier: MIT
package nap

func isCurrentLegacyNamedFloatSource(version uint32, kind string) bool {
	return version == 0x0a010000 && isCurrentPhysicalEmitterFloatController(kind)
}

func isCurrentLegacyNamedBoolSource(version uint32, kind string) bool {
	return version == 0x0a010000 && kind == "NiPSysModifierActiveCtlr"
}

func (s *currentSourceStream) linkLegacyNamedFloatController(c *currentTimeController) error {
	data, err := s.keyDataForRecord(c.clock.Data)
	if err != nil {
		return err
	}
	if !data.IsNull() && data.Kind() != "NiFloatData" {
		return unsupportedCurrent("SOURCE legacy named Float Link requires physical FloatData")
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
	return setCurrentScalarInput(&c.scalar, input)
}

func (s *currentSourceStream) linkLegacyNamedBoolController(i *CurrentImport, c *currentTimeController) error {
	data, err := s.keyDataForRecord(c.clock.Data)
	if err != nil {
		return err
	}
	if !data.IsNull() && data.Kind() != "NiBoolData" {
		return unsupportedCurrent("SOURCE legacy named Bool Link requires physical BoolData")
	}
	input, err := newCurrentScalarInterpolator("NiBoolTimelineInterpolator")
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
	if i == nil || i.controls == nil || i.controls.source == nil {
		return nil
	}
	for j := range i.controls.source.channels {
		ch := &i.controls.source.channels[j]
		if ch.controller != int32(c.record) || ch.modifierActive == nil {
			continue
		}
		keys, err := input.data.Borrow().Track()
		if err != nil {
			return err
		}
		if err := input.bindPlayback(i.controls); err != nil {
			return err
		}
		ch.modifierActive = &currentModifierActiveSource{name: ch.modifierActive.name}
		ch.boolInput = &currentBoolSource{record: int32(input.record), value: input.boolean.value, keys: keys, timeline: true}
		return i.controls.aliasPhysicalModifierActive(c, true)
	}
	return nil
}
