// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentLegacyEmitterLink struct {
	phase               string
	old                 *currentLegacyEmitterData
	oldRetained         bool
	floating, boolean   *currentScalarInterpolator
	floatData, boolData *currentKeyData
}

func (s *currentSourceStream) linkLegacyEmitterController(c *currentTimeController, frame *currentLegacyEmitterLink) error {
	frame.phase = "resolve-old-data"
	if c.clock.Data == -1 {
		return nil
	}
	if c.clock.Data < 0 || int(c.clock.Data) >= len(s.records) {
		return errors.New("SOURCE legacy Emitter Data is outside its table")
	}
	frame.old = s.records[c.clock.Data].legacyEmitterData
	if frame.old == nil || frame.old.life.kind != "NiPSysEmitterCtlrData" || !frame.old.loaded || frame.old.pending != nil {
		return unsupportedCurrent("SOURCE legacy Emitter Link requires its loaded physical EmitterData")
	}
	frame.phase = "retain-old-data"
	if err := frame.old.retain(); err != nil {
		return err
	}
	frame.oldRetained = true
	frame.phase = "construct-float"
	var err error
	frame.floating, err = newCurrentScalarInterpolator("NiFloatInterpolator")
	if err != nil {
		return err
	}

	frame.floating.record, frame.floating.loaded = c.record, true
	frame.phase = "float-set-keys"
	if err := installFreshLegacyEmitterKeys(frame.floating, &frame.old.birth, &frame.floatData); err != nil {
		return err
	}

	frame.old.birth.count, frame.old.birth.buffer, frame.old.birth.mode = 0, nil, 0
	frame.old.birth.stride, frame.old.birth.strideKnown = 0, true
	frame.old.birth.floatTCB, frame.old.birth.floatTCBKnown = nil, nil
	frame.phase = "set-input0"
	if err := setCurrentScalarInput(&c.scalar, frame.floating); err != nil {
		return err
	}
	frame.phase = "construct-bool"
	frame.boolean, err = newCurrentScalarInterpolator("NiBoolInterpolator")
	if err != nil {
		return err
	}
	frame.boolean.record, frame.boolean.loaded = c.record, true
	frame.phase = "bool-set-keys"
	if err := installFreshLegacyEmitterKeys(frame.boolean, &frame.old.active, &frame.boolData); err != nil {
		return err
	}

	frame.old.active.count, frame.old.active.buffer = 0, nil
	frame.old.active.stride, frame.old.active.strideKnown = 0, true
	frame.phase = "set-input1"
	if err := setCurrentScalarInput(&c.visibility, frame.boolean); err != nil {
		return err
	}
	frame.phase = "release-old-data"
	if err := frame.old.release(); err != nil {
		return err
	}
	frame.oldRetained = false
	return nil
}

func installFreshLegacyEmitterKeys(input *currentScalarInterpolator, keys *currentLegacyEmitterKeys, reached **currentKeyData) error {
	if input == nil || !input.data.Borrow().IsNull() {
		return errors.New("SOURCE legacy Emitter transfer lost its fresh scalar receiver")
	}
	if keys.count == 0 {
		return nil
	}
	kind := "NiFloatData"
	if input.boolean != nil {
		kind = "NiBoolData"
	}
	data, err := newCurrentKeyData(kind)
	if err != nil {
		return err
	}
	*reached = data

	if err := input.data.Set(CurrentKeyDataReference{data: data}); err != nil {
		return err
	}
	if keys.buffer == nil || uint32(len(keys.buffer.Keys)) != keys.count || keys.freed {
		return unsupportedCurrent("SOURCE legacy Emitter transfer lacks its reached complete key buffer")
	}

	data.track = *keys.buffer
	data.track.Mode = keys.mode
	data.floatTCB, data.floatTCBKnown = keys.floatTCB, keys.floatTCBKnown
	data.payloadPresent = true
	stride, err := currentKeyDataStride(kind, keys.mode)
	if err != nil {
		return err
	}
	data.stride, data.strideKnown, data.loaded = stride, true, true
	if input.floating != nil {
		input.floating.key = 0

	} else {
		input.boolean.key = 0
	}
	return nil
}
