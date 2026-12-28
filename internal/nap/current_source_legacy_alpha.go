// SPDX-License-Identifier: MIT
package nap

import "errors"

func isCurrentLegacyAlphaSourceVersion(version uint32) bool {
	return version == 0x04020100 || version == 0x04020200 || version == 0x0a010000
}

func (s *currentSourceStream) prepareLegacyAlphaChannel(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: -1, property: owner}
	if s == nil || s.closed || id < 0 || int(id) >= len(s.records) ||
		len(records) != len(s.records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("SOURCE legacy Alpha channel has no actual record namespace")
	}
	c := s.records[id].controller
	if !isCurrentLegacyAlphaSourceVersion(s.version) || !isCurrentLegacyAlpha(&records[id]) ||
		c == nil || c.life.kind != "NiAlphaController" || c.life.terminal || !c.loaded {
		return ch, unsupportedCurrent("SOURCE legacy Alpha channel requires its live loaded controller")
	}
	if c.record != int(id) || c.clock.Target != owner || c.clock.Interpolator != -1 {
		return ch, errors.New("SOURCE legacy Alpha channel lost its physical owner/clock layout")
	}
	if records[owner].Type != "NiMaterialProperty" {
		return ch, unsupportedCurrent("SOURCE legacy Alpha requires its actual Material target operator")
	}
	if !finite32(c.clock.Frequency) || !finite32(c.clock.Phase) || !finite32(c.clock.Start) || !finite32(c.clock.Stop) {
		return ch, errors.New("nonfinite SOURCE legacy Alpha clock")
	}
	ch.clock = c.clock
	return ch, nil
}
