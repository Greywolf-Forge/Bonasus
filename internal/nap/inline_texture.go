// SPDX-License-Identifier: MIT
package nap

import "errors"

type InlineTexture struct {
	id       int32
	initial  *NIFTexturingPropertyRaw
	channels []inlineChannel
}

func (s *RestShape) PrepareInlineTexture(records []NIFRecordRange, textures map[int32]*InlineTexture) (*InlineTexture, error) {
	if s.Texturing == nil {
		return nil, nil
	}
	id := s.texturingID
	if p := textures[id]; p != nil {
		return p, nil
	}
	if recordLink(records[id], "controller") < 0 {
		return nil, nil
	}
	channels, e := inlinePropertyChannels(records, id)
	if e != nil {
		return nil, e
	}
	p := &InlineTexture{id: id, initial: s.Texturing, channels: channels}
	textures[id] = p
	return p, nil
}

func (s *InlineTexture) Current(p *InlinePlayback) *NIFTexturingPropertyRaw {
	if p == nil {
		return nil
	}
	return p.Pose.textures[s.id]
}

func (s *InlineTexture) Issue(p *InlinePlayback) error {
	if p == nil || p.Pose.textures[s.id] == nil {
		return errors.New("current particle texture has no receiver")
	}
	return p.propertyErrors[s.id]
}
