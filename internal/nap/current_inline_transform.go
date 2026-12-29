// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentTransformSource struct {
	compact                                     *KFCompact
	record                                      int32
	constructed                                 bool
	pose                                        KFTransform
	data                                        *KFCurve
	loadedData                                  *currentTransformDataSource
	translation                                 *currentPoint3Source
	scale                                       *currentFloatSource
	rotation                                    *currentQuaternionSource
	xyz                                         *currentXYZSource
	translationIssue, scaleIssue, rotationIssue error
}
type currentTransformState struct {
	compact *currentCompactInput
	source  *currentTransformSource
	value   KFTransform
	last    float32
	keys    [3]int
	xyz     *currentXYZKey
}

func (s *currentTransformState) sample(at float32, output *KFTransform) (bool, error) {
	if s == nil || s.source == nil || output == nil {
		return false, errors.New("invalid physical CURRENT Transform/time/output")
	}
	if s.source.compact != nil {
		return s.sampleCompact(at, output)
	}
	if !finite32(at) {
		return false, errors.New("invalid physical CURRENT Transform/time/output")
	}
	if at != s.last && s.source.data != nil {
		data := s.source.data
		if len(data.Translation.Keys) > 0 {
			if s.source.translationIssue != nil {
				return false, fmt.Errorf("CURRENT Transform translation: %w", s.source.translationIssue)
			}
			if s.source.translation == nil {
				return false, errors.New("CURRENT Transform lacks prepared translation keys")
			}
			value, err := s.source.translation.sampleKeys(at, &s.keys[0])
			if err != nil {
				return false, err
			}
			s.value.Translation = value
		}
		if data.Rotation.Mode == 4 {
			value, err := s.xyz.sample(at)
			if err != nil {
				return false, err
			}
			s.value.Rotation = value
		} else if len(data.Rotation.Keys) > 0 {
			if s.source.rotationIssue != nil {
				return false, fmt.Errorf("CURRENT Transform rotation: %w", s.source.rotationIssue)
			}
			if s.source.rotation == nil {
				return false, errors.New("CURRENT Transform lacks prepared rotation keys")
			}
			value, err := s.source.rotation.sampleKeys(at, &s.keys[1])
			if err != nil {
				return false, err
			}
			s.value.Rotation = value
		}
		if len(data.Scale.Keys) > 0 {
			if s.source.scaleIssue != nil {
				return false, fmt.Errorf("CURRENT Transform scale: %w", s.source.scaleIssue)
			}
			if s.source.scale == nil {
				return false, errors.New("CURRENT Transform lacks prepared scale keys")
			}
			value, err := s.source.scale.sampleKeys(at, &s.keys[2])
			if err != nil {
				return false, err
			}
			s.value.Scale = value
		}
	}
	*output = s.value
	valid := s.value.Translation[0] != currentBlendUnset || s.value.Rotation[1] != currentBlendUnset || s.value.Scale != currentBlendUnset
	if valid && at != s.last {
		s.last = at
	}
	return valid, nil
}

func isCurrentLegacyTransform(r *NIFRecordRange) bool {
	return (r.Type == "NiKeyframeController" || r.Type == "NiTransformController") && r.Animation != nil && r.Animation.Version != 0 && r.Animation.Version < 0x0a010068
}

func currentInlineLegacyTransformLink(records []NIFRecordRange) (*currentLegacyTransformLink, error) {
	needed := false
	for index := range records {
		needed = needed || isCurrentLegacyTransform(&records[index])
	}
	if !needed {
		return nil, nil
	}
	physical := make([]KFRecord, len(records))
	for index, record := range records {
		if record.Animation != nil {
			physical[index] = *record.Animation
		}
		current := &physical[index]
		current.Type, current.References = record.Type, record.References
		if record.Clock != nil {
			current.Controller = record.Clock
		}
		if record.TransformData != nil {
			current.Transform = record.TransformData
		}
		if record.TransformInterpolator != nil {
			current.Interpolator = record.TransformInterpolator
		}
	}
	return currentLegacyTransformLoadLinkRecords(physical)
}

func bindCurrentLegacyTransform(records []NIFRecordRange, owner, id int32, linked *currentLegacyTransformLink) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("legacy Transform owner/controller outside source")
	}
	r := &records[id]
	c := r.Clock
	if !isCurrentLegacyTransform(r) || c == nil || c.Target != owner || c.Interpolator != -1 || records[owner].Local == nil {
		return ch, errors.New("legacy Transform lacks its physical owner/clock/Data layout")
	}
	if !finite32(c.Frequency) || !finite32(c.Phase) || !finite32(c.Start) || !finite32(c.Stop) {
		return ch, errors.New("nonfinite legacy Transform clock")
	}
	if linked == nil || linked.inputs[id] == nil {
		return ch, errors.New("legacy Transform lacks its whole-stream Link result")
	}
	flags, err := currentControllerLoadFlags(r.Animation.Version, c.Flags, 0x80, c.Backwards)
	if err != nil {
		return ch, err
	}
	ch.clock = *c
	ch.clock.Flags, err = currentInterpControllerLoadFlags(r.Animation.Version, flags.flags, c.ManagerControlledByte)
	if err != nil {
		return ch, err
	}
	input := linked.inputs[id]
	for _, value := range currentTransformPoseValues(input.pose) {
		if !finite32(value) {
			return ch, unsupportedCurrent("CURRENT Transform requires its nonfinite posed input contract")
		}
	}
	ch.transformInput = prepareCurrentTransformSource(id, true, input.pose, input.data)
	if rotation := linked.quaternion[input.data]; rotation != nil {

		ch.transformInput.rotation, ch.transformInput.rotationIssue = rotation, nil
	}
	ch.transformInput.xyz = linked.xyz[input.data]
	return ch, nil
}

func prepareCurrentTransformSource(record int32, constructed bool, pose KFTransform, data *KFCurve) *currentTransformSource {
	source := &currentTransformSource{record: record, constructed: constructed, pose: pose, data: data}
	if data != nil {
		if len(data.Translation.Keys) > 0 {
			source.translation, source.translationIssue = prepareCurrentPoint3(record, pose.Translation, &data.Translation)
		}
		if len(data.Rotation.Keys) > 0 {
			source.rotation, source.rotationIssue = prepareCurrentQuaternion(&data.Rotation)
		}
		if len(data.Scale.Keys) > 0 {
			source.scale, source.scaleIssue = prepareCurrentFloat(record, pose.Scale, &data.Scale)
		}
	}
	return source
}

func currentTransformPoseValues(p KFTransform) [8]float32 {
	return [8]float32{p.Translation[0], p.Translation[1], p.Translation[2], p.Rotation[0], p.Rotation[1], p.Rotation[2], p.Rotation[3], p.Scale}
}

func (p *InlinePlayback) prepareCurrentTransforms() {
	p.transforms = make(map[int32]*currentTransformState)
	var xyz currentXYZBank
	for _, ch := range p.source.channels {
		source := ch.transformInput
		if source != nil && p.transforms[source.record] == nil {
			p.transforms[source.record] = &currentTransformState{source: source, value: source.pose, last: currentBlendUnset, xyz: xyz.link(source)}
		}
	}
}
func (p *InlinePlayback) cloneCurrentTransforms(source *InlinePlayback, xyz currentXYZSnapshot) {
	p.transforms = make(map[int32]*currentTransformState, len(source.transforms))
	for record, state := range source.transforms {
		copy := *state
		copy.compact = state.compact.snapshot(nil)
		copy.xyz = xyz.clone(state.xyz)
		p.transforms[record] = &copy
	}
}

func (p *InlinePlayback) sampleCurrentTransform(index int, caller float32, cache *InlineTimeCache) error {
	ch := &p.source.channels[index]
	clock := &p.states[index]
	at := float32(currentBlendUnset)
	if ch.clock.Flags&0x20 != 0 {
		clock.scaled = at
	} else {
		var changed bool
		var err error
		at, changed, err = clock.checkTime(ch.clock, caller, cache)
		if err != nil || !changed {
			return err
		}
	}
	if ch.transformInput == nil {
		return nil
	}
	input := p.transforms[ch.transformInput.record]
	if input == nil {
		return fmt.Errorf("missing physical CURRENT Transform #%d", ch.transformInput.record)
	}
	output := currentLegacyUnsetTransform()
	valid, err := input.sample(at, &output)
	if err != nil || !valid {
		return err
	}
	return p.publishInlineTransform(ch, output)
}

func (p *InlinePlayback) publishInlineTransform(ch *inlineChannel, output KFTransform) error {
	node, present := p.nodes[ch.node]
	if !present {
		record := &p.source.rig.geometry.Walk.Records[ch.node]
		node = PoseNode{Local: *record.Local, Hidden: record.Flags&1 != 0}
	}
	if err := applyRawTransform(&node, output); err != nil {
		return err
	}
	p.nodes[ch.node] = node
	return nil
}
