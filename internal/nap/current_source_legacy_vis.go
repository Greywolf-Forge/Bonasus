// SPDX-License-Identifier: MIT
package nap

import "errors"

func isCurrentLegacyVisSourceVersion(version uint32) bool {
	return version == 0x04020100 || version == 0x04020200 || isCurrentLegacyKFSourceVersion(version)
}

func currentSourceKeyDataKind(kind string, version uint32) string {
	if kind == "NiVisData" && isCurrentLegacyVisSourceVersion(version) {
		return "NiBoolData"
	}
	return kind
}

func (s *currentSourceStream) prepareLegacyVisChannel(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1, visibility: true}
	if s == nil || s.closed || id < 0 || int(id) >= len(s.records) ||
		len(records) != len(s.records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("SOURCE legacy Vis has no actual record namespace")
	}
	c := s.records[id].controller
	if !isCurrentLegacyVisSourceVersion(s.version) || records[id].Type != "NiVisController" ||
		c == nil || c.life.kind != "NiVisController" || c.life.terminal || !c.loaded {
		return ch, unsupportedCurrent("SOURCE legacy Vis requires its live loaded controller")
	}
	if c.record != int(id) || c.clock.Target != owner || c.clock.Interpolator != -1 ||
		s.records[owner].av == nil || records[owner].Local == nil {
		return ch, errors.New("SOURCE legacy Vis lost its physical AV owner/clock layout")
	}
	if !finite32(c.clock.Frequency) || !finite32(c.clock.Phase) || !finite32(c.clock.Start) || !finite32(c.clock.Stop) {
		return ch, errors.New("nonfinite SOURCE legacy Vis clock")
	}
	ch.clock = c.clock
	return ch, nil
}

type currentLegacyVisLink struct {
	controller   *currentTimeController
	input        *currentScalarInterpolator
	cursorStored bool
	stage        string
	cause        error
}

func (f *currentLegacyVisLink) Error() string {
	if f.cause != nil {
		return "SOURCE legacy Vis retained allocating Link at " + f.stage + ": " + f.cause.Error()
	}
	return "SOURCE legacy Vis retained allocating Link at " + f.stage
}
func (f *currentLegacyVisLink) Unwrap() error { return f.cause }
func (f *currentLegacyVisLink) fail(err error) error {
	f.cause = err
	return f
}

func (s *currentSourceStream) linkLegacyVis(i *CurrentImport, c *currentTimeController) error {
	data, err := s.keyDataForRecord(c.clock.Data)
	if err != nil {
		return err
	}
	if !data.IsNull() && data.Kind() != "NiBoolData" {
		return unsupportedCurrent("SOURCE legacy Vis Link requires physical BoolData")
	}
	if s.legacyVisLink != nil {
		return s.legacyVisLink
	}
	frame := &currentLegacyVisLink{controller: c, stage: "create visibility data"}
	s.legacyVisLink = frame
	input, err := newCurrentScalarInterpolator("NiBoolInterpolator")
	frame.input = input
	if err != nil {
		return frame.fail(err)
	}
	input.record = c.record
	input.wire.Data = c.clock.Data

	input.data.data = data.data
	input.data.pendingRetain = !data.IsNull()
	if err := input.data.finishRetain(); err != nil {
		return frame.fail(err)
	}
	input.boolean.key = 0
	frame.cursorStored = true
	input.loaded = true
	frame.stage = "replace visibility input"
	if err := setCurrentScalarInput(&c.scalar, input); err != nil {
		return frame.fail(err)
	}
	frame.stage = "collapse visibility keys"
	if err := collapseCurrentPhysicalBool(input); err != nil {
		return frame.fail(err)
	}
	frame.stage = "physical Bool playback admission"
	keys, err := input.data.Borrow().Track()
	if err != nil {
		return frame.fail(err)
	}
	if keys != nil {
		if err := validateCurrentBoolKeys(keys); err != nil {
			return frame.fail(err)
		}
	}
	if i != nil && i.controls != nil && i.controls.source != nil {
		for j := range i.controls.source.channels {
			ch := &i.controls.source.channels[j]
			if ch.physicalController != c {
				continue
			}
			if err := input.bindPlayback(i.controls); err != nil {
				return frame.fail(err)
			}
			ch.boolInput = &currentBoolSource{record: int32(input.record), value: input.boolean.value, keys: keys}
		}
	}
	s.legacyVisLink = nil
	return nil
}

func collapseCurrentPhysicalBool(input *currentScalarInterpolator) error {
	if input == nil || !input.loaded || input.life.terminal || input.life.snapshot ||
		input.life.kind != "NiBoolInterpolator" || input.boolean == nil || input.boolean.timeline {
		return unsupportedCurrent("physical Bool Collapse requires its ordinary loaded input")
	}
	keys, err := input.data.Borrow().Track()
	if err != nil || keys == nil {
		return err
	}
	value := byte(2)
	if len(keys.Keys) != 0 {
		value = byte(keys.Keys[0].Value[0])
		if len(keys.Keys) > 1 {
			if keys.Mode != 1 && keys.Mode != 5 {
				return nil
			}
			for _, key := range keys.Keys[1:] {
				if byte(key.Value[0]) != value {
					return nil
				}
			}
		}
	}
	if err := input.data.Clear(); err != nil {
		return err
	}
	input.wire.Scalar, input.boolean.value = float32(value), value
	return nil
}
