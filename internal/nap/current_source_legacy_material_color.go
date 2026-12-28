// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func isCurrentLegacyMaterialColorSourceVersion(version uint32) bool {
	return version == 0x04020100 || version == 0x04020200 || isCurrentLegacyKFSourceVersion(version)
}

func (s *currentSourceStream) loadLegacyMaterialColor(r *kfReader, c *currentTimeController) (*KFController, error) {
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, err
	}
	if r.version < 0x0a000102 {
		if !s.legacyControllerFlagsWritten {
			return nil, unsupportedCurrent("SOURCE legacy MaterialColor lacks its reached stream flags")
		}
		c.colorTarget = (s.legacyControllerFlags >> 5) & 255
	} else {
		selector := r.half()
		if r.err != nil {
			return nil, r.err
		}
		c.colorTarget = selector
	}
	wire.Data = r.refRole("controller-data")
	if r.err != nil {
		return nil, r.err
	}
	c.clock.Data = wire.Data
	*c.state = newInlineState(c.clock)
	c.loaded = true
	return wire, nil
}

func (s *currentSourceStream) prepareLegacyMaterialColorChannel(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: -1, property: owner, color: true}
	if s == nil || s.closed || id < 0 || int(id) >= len(s.records) ||
		len(records) != len(s.records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("SOURCE legacy MaterialColor has no actual record namespace")
	}
	c := s.records[id].controller
	if !isCurrentLegacyMaterialColorSourceVersion(s.version) || !isCurrentLegacyMaterialColor(&records[id]) ||
		c == nil || c.life.kind != "NiMaterialColorController" || c.life.terminal || !c.loaded {
		return ch, unsupportedCurrent("SOURCE legacy MaterialColor requires its live loaded controller")
	}
	if c.record != int(id) || c.clock.Target != owner || c.clock.Interpolator != -1 {
		return ch, errors.New("SOURCE legacy MaterialColor lost its physical owner/clock layout")
	}
	if records[owner].Type != "NiMaterialProperty" {
		return ch, unsupportedCurrent("SOURCE legacy MaterialColor requires its actual Material target")
	}
	if !finite32(c.clock.Frequency) || !finite32(c.clock.Phase) || !finite32(c.clock.Start) || !finite32(c.clock.Stop) {
		return ch, errors.New("nonfinite SOURCE legacy MaterialColor clock")
	}
	ch.clock, ch.colorTarget = c.clock, c.colorTarget&7
	return ch, nil
}

func (s *currentSourceStream) linkLegacyMaterialColor(i *CurrentImport, c *currentTimeController) error {
	data, err := s.keyDataForRecord(c.clock.Data)
	if err != nil {
		return err
	}
	if !data.IsNull() && data.Kind() != "NiPosData" {
		return unsupportedCurrent("SOURCE legacy MaterialColor Link requires physical PosData")
	}
	input := newCurrentPoint3Interpolator()
	input.record = c.record
	if err := input.data.Set(data); err != nil {
		return err
	}
	input.loaded = true
	if err := setCurrentPoint3Input(c, input); err != nil {
		return err
	}
	if err := collapseCurrentPhysicalPoint3(input); err != nil {
		return err
	}
	if i != nil && i.controls != nil && i.controls.source != nil {
		for j := range i.controls.source.channels {
			ch := &i.controls.source.channels[j]
			if ch.physicalController != c {
				continue
			}
			if err := input.bindPoint3Playback(i.controls); err != nil {
				return err
			}
			ch.pointInput, ch.posed = input.sampled.source, input.sampled.value
		}
	}
	return nil
}

func collapseCurrentPhysicalPoint3(input *currentPoint3Interpolator) error {
	if input == nil || !input.loaded || input.life.terminal || input.life.snapshot ||
		input.life.kind != "NiPoint3Interpolator" || input.compact != nil ||
		input.sampled == nil || input.sampled.source == nil || input.sampled.source.keys != nil {
		return unsupportedCurrent("physical Point3 Collapse requires its pre-admission input")
	}
	keys, err := input.data.Borrow().Track()
	if err != nil || keys == nil {
		return err
	}
	value := [3]float32{-math.MaxFloat32, -math.MaxFloat32, -math.MaxFloat32}
	if len(keys.Keys) != 0 {
		if !legacyConstantKeys(*keys, 3) {
			return nil
		}
		copy(value[:], keys.Keys[0].Value[:3])
	}
	if err := input.data.Clear(); err != nil {
		return err
	}
	input.sampled.value, input.sampled.source.value = value, value
	return nil
}
