// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type currentBoolSource struct {
	record   int32
	value    byte
	keys     *KFTrack
	timeline bool
}
type currentBoolState struct {
	value       byte
	key         int
	last        float32
	timeline    bool
	previousKey int
	lastRaw     byte
}

func sourceBoolKey(keys []KFKey, at float32, cursor *int) (byte, error) {
	if len(keys) == 0 || cursor == nil || !finite32(at) {
		return 0, errors.New("invalid source Bool key input")
	}
	if len(keys) == 1 {
		return byte(keys[0].Value[0]), nil
	}
	if *cursor < 0 || *cursor >= len(keys) {
		return 0, errors.New("invalid source Bool key cursor")
	}
	if at < keys[*cursor].Time {
		*cursor = 0
	}
	for *cursor+1 < len(keys) && at > keys[*cursor+1].Time {
		*cursor += 1
	}
	if *cursor+1 >= len(keys) {

		return 0, errors.New("source Bool sample beyond final key: next value lies outside authored data")
	}
	left, right := &keys[*cursor], &keys[*cursor+1]
	numerator := pc24.Sub(float64(at), float64(left.Time))
	denominator := pc24.Sub(float64(right.Time), float64(left.Time))
	fraction := float32(pc24.Div(numerator, denominator))
	if fraction < 1 {
		return byte(left.Value[0]), nil
	}
	return byte(right.Value[0]), nil
}

func (s *currentBoolState) sample(keys *KFTrack, at float32) (bool, bool, error) {
	if s.timeline {
		return s.sampleTimeline(keys, at)
	}

	if !finite32(at) && keys != nil && len(keys.Keys) != 0 {
		return false, false, errors.New("nonfinite current Bool key time")
	}
	if at != s.last && keys != nil && len(keys.Keys) != 0 {
		value, err := sourceBoolKey(keys.Keys, at, &s.key)
		if err != nil {
			return false, false, err
		}
		s.value = 0
		if value != 0 {
			s.value = 1
		}
	}
	if s.value == 2 {
		return false, false, nil
	}
	if at != s.last {
		s.last = at
	}
	return s.value != 0, true, nil
}

func sourceBoolByte(value float32) bool {
	return finite32(value) && value >= 0 && value <= 255 && float32(byte(value)) == value
}
func validateCurrentBoolKeys(keys *KFTrack) error {
	if keys == nil {
		return errors.New("missing source BoolData")
	}
	if len(keys.Keys) > 1 && keys.Mode != 5 {
		return unsupportedCurrent("CURRENT BoolData requires its key type %d operator", keys.Mode)
	}
	for i, k := range keys.Keys {
		if !finite32(k.Time) || i > 0 && k.Time <= keys.Keys[i-1].Time || !sourceBoolByte(k.Value[0]) {
			return errors.New("invalid source Bool key")
		}
	}
	return nil
}

func bindCurrentVisibility(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1, visibility: true}
	source := &records[id]
	c := source.Clock
	if owner < 0 || int(owner) >= len(records) || records[owner].Local == nil || c == nil || c.Target != owner || c.Interpolator < -1 || int(c.Interpolator) >= len(records) {
		return ch, fmt.Errorf("invalid CURRENT visibility #%d owner/input", id)
	}
	version := uint32(0)
	if source.Animation != nil {
		version = source.Animation.Version
	}
	legacy := version == 0x0a000100 || version == 0x0a010000
	if recordLink(*source, "controller-data") >= 0 && !legacy {
		return ch, unsupportedCurrent("CURRENT visibility #%d requires its legacy data operator", id)
	}
	if version != 0 && version < 0x0a01006d && !legacy {
		return ch, unsupportedCurrent("CURRENT visibility #%d requires its legacy clock load", id)
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return ch, fmt.Errorf("nonfinite CURRENT visibility #%d clock", id)
	}
	ch.clock = *c

	if legacy {
		loaded, err := currentControllerLoadFlags(version, c.Flags, 0x80, nil)
		if err != nil {
			return ch, err
		}
		ch.clock.Flags = loaded.flags
		if c.Interpolator != -1 || c.Data < -1 || int(c.Data) >= len(records) {
			return ch, errors.New("invalid CURRENT legacy Vis input/Data reference")
		}
		var data *KFRecord
		if c.Data >= 0 {
			record := &records[c.Data]
			data = &KFRecord{Type: record.Type, Track: record.BoolKeys}
		}

		input, err := currentLegacyVisInput(id, data)
		if err != nil {
			return ch, err
		}
		ch.boolInput = input
		return ch, nil
	}

	ch.clock.Flags |= 0x80
	if c.Interpolator < 0 || currentManagedBlend(records, c) {
		return ch, nil
	}
	if ch.clock.Flags&0x20 != 0 {
		return ch, unsupportedCurrent("CURRENT visibility #%d requires its managed input producer", id)
	}
	input := &records[c.Interpolator]
	if (input.Type != "NiBoolInterpolator" && input.Type != "NiBoolTimelineInterpolator") || input.BoolInput == nil {
		return ch, unsupportedCurrent("CURRENT visibility #%d requires its %s input operator", id, input.Type)
	}
	var err error
	ch.boolInput, err = bindCurrentBoolSource(records, c.Interpolator)
	return ch, err
}

func bindCurrentBoolSource(records []NIFRecordRange, id int32) (*currentBoolSource, error) {
	if id < 0 || int(id) >= len(records) {
		return nil, errors.New("invalid CURRENT Bool input reference")
	}
	input := &records[id]
	if (input.Type != "NiBoolInterpolator" && input.Type != "NiBoolTimelineInterpolator") || input.BoolInput == nil {
		return nil, unsupportedCurrent("CURRENT Bool input #%d requires its %s input operator", id, input.Type)
	}
	raw := input.BoolInput
	if raw.Data < -1 || int(raw.Data) >= len(records) {
		return nil, errors.New("invalid CURRENT Bool value/data reference")
	}
	var keys *KFTrack
	if raw.Data >= 0 {
		data := &records[raw.Data]
		if data.Type != "NiBoolData" || data.BoolKeys == nil {
			return nil, errors.New("CURRENT Bool input does not select BoolData")
		}
		keys = data.BoolKeys
	}
	return prepareCurrentBoolSource(id, raw.Scalar, keys, input.Type == "NiBoolTimelineInterpolator")
}

func prepareCurrentBoolSource(record int32, value float32, keys *KFTrack, timeline bool) (*currentBoolSource, error) {
	if !sourceBoolByte(value) {
		return nil, errors.New("invalid CURRENT Bool value/data reference")
	}
	if keys != nil {
		if err := validateCurrentBoolKeys(keys); err != nil {
			return nil, err
		}
		for _, key := range keys.Keys {
			if key.Value[0] != 0 && key.Value[0] != 1 {
				loaded := *keys
				loaded.Keys = append([]KFKey(nil), keys.Keys...)
				for i := range loaded.Keys {
					if loaded.Keys[i].Value[0] != 0 {
						loaded.Keys[i].Value[0] = 1
					}
				}
				keys = &loaded
				break
			}
		}
	}
	return &currentBoolSource{record: record, value: byte(value), keys: keys, timeline: timeline}, nil
}

func newCurrentBoolState(source *currentBoolSource) *currentBoolState {
	return &currentBoolState{value: source.value, last: -math.MaxFloat32, timeline: source.timeline}
}

func (p *InlinePlayback) prepareCurrentBools() {
	p.bools = make(map[int32]*currentBoolState)
	for _, ch := range p.source.channels {
		if input := ch.boolInput; input != nil && p.bools[input.record] == nil {
			p.bools[input.record] = newCurrentBoolState(input)
		}
	}
}

func (p *InlinePlayback) sampleCurrentVisibility(ch *inlineChannel, at float32) error {
	if ch.boolInput == nil {
		return nil
	}
	state := p.bools[ch.boolInput.record]
	if state == nil {
		return errors.New("missing physical CURRENT Bool state")
	}
	visible, valid, err := state.sample(ch.boolInput.keys, at)
	if err != nil || !valid {
		return err
	}
	node, found := p.nodes[ch.node]
	if !found {
		record := &p.source.rig.geometry.Walk.Records[ch.node]
		node = PoseNode{Local: *record.Local, Hidden: record.Flags&1 != 0}
	}

	node.Hidden = !visible
	p.nodes[ch.node] = node
	return nil
}

func (p *InlinePlayback) cloneCurrentBools(source *InlinePlayback) {
	p.bools = make(map[int32]*currentBoolState, len(source.bools))
	for id, state := range source.bools {
		copy := *state
		p.bools[id] = &copy
	}
}
