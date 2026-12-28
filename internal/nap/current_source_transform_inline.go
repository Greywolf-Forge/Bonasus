// SPDX-License-Identifier: MIT
package nap

import "errors"

func (s *currentSourceStream) prepareLegacyTransformChannel(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1}
	if s == nil || s.closed || id < 0 || int(id) >= len(s.records) ||
		len(records) != len(s.records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("SOURCE legacy Transform channel has no actual record namespace")
	}
	r := &records[id]
	c := s.records[id].controller
	if !isCurrentLegacyTransformSourceVersion(s.version) || !isCurrentLegacyTransform(r) ||
		c == nil || c.life.kind != "NiTransformController" || c.life.terminal || !c.loaded {
		return ch, unsupportedCurrent("SOURCE legacy Transform channel requires its live loaded controller")
	}
	if c.record != int(id) || c.clock.Target != owner || c.clock.Interpolator != -1 || records[owner].Local == nil {
		return ch, errors.New("SOURCE legacy Transform channel lost its physical owner/clock layout")
	}
	if !finite32(c.clock.Frequency) || !finite32(c.clock.Phase) || !finite32(c.clock.Start) || !finite32(c.clock.Stop) {
		return ch, errors.New("nonfinite SOURCE legacy Transform clock")
	}
	ch.clock = c.clock
	return ch, nil
}

func (s *currentSourceStream) admitLegacyTransformChannels(i *CurrentImport) error {
	if i == nil || i.controls == nil || !isCurrentLegacyTransformSourceVersion(s.version) {
		return nil
	}
	p := i.controls
	if s.closed || !s.linkComplete || p.source == nil {
		return errors.New("SOURCE legacy Transform admission precedes complete Link")
	}
	var xyz currentXYZBank
	for j := range p.source.channels {
		ch := &p.source.channels[j]
		if ch.controller < 0 || int(ch.controller) >= len(s.records) {
			continue
		}
		c := s.records[ch.controller].controller
		if c == nil || c.life.kind != "NiTransformController" {
			continue
		}
		if c != ch.physicalController || c.record != int(ch.controller) ||
			c.life.terminal || !c.loaded || !c.linked {
			return errors.New("SOURCE legacy Transform admission lost its bound physical controller")
		}
		input := c.input
		if input == nil || input.record != -1 || input.life.terminal || input.life.snapshot || !input.loaded {
			return unsupportedCurrent("SOURCE legacy Transform admission lacks its actual allocated input")
		}
		if ch.transformInput != nil {
			if input.sampled == nil || ch.transformInput != input.sampled.source ||
				p.transforms[ch.controller] != input.sampled || !ch.transformInput.constructed ||
				ch.transformInput.record != ch.controller {
				return errors.New("SOURCE legacy Transform admission found a different sampler alias")
			}
			continue
		}
		if input.sampled != nil {
			return unsupportedCurrent("SOURCE legacy Transform input was already admitted by another caller")
		}
		var loaded *currentTransformDataSource
		if d := input.data; d != nil {
			if d.life.terminal || !d.loaded || d.prepared == nil || d.prepared.physical != d {
				return unsupportedCurrent("SOURCE legacy Transform admission requires its completed physical Load/Fill")
			}
			loaded = d.prepared
		}
		if err := preparePhysicalSequenceTransform(input, loaded, &xyz); err != nil {
			return err
		}

		input.sampled.source.record = ch.controller
		input.sampled.source.constructed = true
		input.rebindTransformPlayback(p, ch)
	}
	return nil
}
