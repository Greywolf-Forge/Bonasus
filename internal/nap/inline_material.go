// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"
)

type InlineMaterial struct {
	id       int32
	initial  *NIFMaterialPropertyRaw
	channels []inlineChannel
}

func (s *RestShape) PrepareInlineMaterial(records []NIFRecordRange, materials map[int32]*InlineMaterial) (*InlineMaterial, error) {
	if s.Material == nil {
		return nil, nil
	}
	id := s.materialID
	if p := materials[id]; p != nil {
		return p, nil
	}
	head := recordLink(records[id], "controller")
	if head < 0 {
		return nil, nil
	}
	channels, err := inlinePropertyChannels(records, id)
	if err != nil {
		return nil, err
	}
	p := &InlineMaterial{id: id, initial: s.Material, channels: channels}
	materials[id] = p
	return p, nil
}

func inlinePropertyChannels(records []NIFRecordRange, id int32) ([]inlineChannel, error) {
	var channels []inlineChannel
	head := recordLink(records[id], "controller")
	seen := map[int32]bool{}
	for c := head; c >= 0; {
		if int(c) >= len(records) || seen[c] {
			return nil, fmt.Errorf("invalid inline property %d controller chain at %d", id, c)
		}
		seen[c] = true
		ch, err := bindInline(records, id, c)
		if err != nil {
			return nil, err
		}
		channels = append(channels, ch)
		c = ch.clock.Next
	}
	return channels, nil
}

func (m *InlineMaterial) Current(p *InlinePlayback) *NIFMaterialPropertyRaw {
	if p == nil {
		return nil
	}
	return p.Pose.materials[m.id]
}

func (p *InlinePlayback) recordPropertyError(c *inlineChannel, err error) bool {
	if p.source.stateOnly {
		return false
	}
	if p.source.materials[c.property] == nil && p.source.textures[c.property] == nil {
		return false
	}
	if p.propertyErrors == nil {
		p.propertyErrors = make(map[int32]error)
	}
	if p.propertyErrors[c.property] == nil {
		p.propertyErrors[c.property] = fmt.Errorf("current property %d: %w", c.property, err)
	}

	for _, shape := range p.Pose.Shapes {
		if shape.Material != nil && shape.materialID == c.property || shape.Texturing != nil && shape.texturingID == c.property {
			return false
		}
	}
	return true
}

func (m *InlineMaterial) Issue(p *InlinePlayback) error {
	if p == nil {
		return errors.New("current particle material has no playback")
	}
	return p.propertyErrors[m.id]
}

func visitInlineOwners(w NIFRecordWalk, visit func(int32, int) error) error {
	if len(w.Roots) != 1 || w.Roots[0].Value < 0 {
		return errors.New("inline scene needs one file root")
	}
	type entry struct {
		id    int32
		leave bool
	}
	stack := []entry{{id: w.Roots[0].Value}}
	active := make([]bool, len(w.Records))
	occurrence := 0
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if int(n.id) >= len(w.Records) {
			return errors.New("inline child outside the record table")
		}
		if n.leave {
			active[n.id] = false
			continue
		}
		if active[n.id] {
			return fmt.Errorf("inline scene child cycle at %d", n.id)
		}
		active[n.id] = true
		stack = append(stack, entry{id: n.id, leave: true})
		r := &w.Records[n.id]
		for i := len(r.References) - 1; i >= 0; i-- {
			ref := r.References[i]
			if ref.Value >= 0 && strings.HasPrefix(ref.Role, "property[") {
				if int(ref.Value) >= len(w.Records) {
					return errors.New("inline property outside the record table")
				}
				if err := visit(ref.Value, occurrence); err != nil {
					return err
				}
			}
		}
		if err := visit(n.id, occurrence); err != nil {
			return err
		}
		for i := len(r.References) - 1; i >= 0; i-- {
			ref := r.References[i]
			if ref.Value >= 0 && strings.HasPrefix(ref.Role, "child[") {
				stack = append(stack, entry{id: ref.Value})
			}
		}
		occurrence++
	}
	return nil
}

func (s *InlineRig) IncludeProperties(w NIFRecordWalk, materials map[int32]*InlineMaterial, textures map[int32]*InlineTexture) (*InlineRig, error) {
	if len(materials) == 0 && len(textures) == 0 {
		return s, nil
	}
	var combined InlineRig
	owners := make(map[int32][]inlineChannel, len(materials))
	if s != nil {
		combined = *s
		for _, ch := range s.channels {
			owners[ch.clock.Target] = append(owners[ch.clock.Target], ch)
		}
	}
	for id, m := range materials {
		owners[id] = m.channels
	}
	for id, m := range textures {
		owners[id] = m.channels
	}
	combined.sourceRecords = w.Records
	combined.materials = materials
	combined.textures = textures
	combined.channels = nil
	err := visitInlineOwners(w, func(id int32, occurrence int) error {
		for _, ch := range owners[id] {
			ch.occurrence = occurrence
			combined.channels = append(combined.channels, ch)
		}
		delete(owners, id)
		return nil
	})
	if err != nil {
		return s, err
	}
	if len(owners) != 0 {
		return s, errors.New("inline property owner outside the reached root")
	}
	return &combined, nil
}
