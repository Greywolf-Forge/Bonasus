// SPDX-License-Identifier: MIT
package nap

import "errors"

func newCurrentLegacyPath() *currentTransformInterpolator {
	p := newCurrentPathInterpolator()
	p.life.kind = "NiPathController"
	return p
}

func (s *currentSourceStream) loadLegacyPathController(r *kfReader, source *nifRecordReader, c *currentTimeController) (*KFController, *KFPathInterpolator, error) {
	if c == nil || c.life.kind != "NiPathController" || c.legacyPath == nil {
		return nil, nil, unsupportedCurrent("SOURCE PathController lost its physical factory receiver")
	}
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, nil, err
	}
	p := c.legacyPath
	if r.version < 0x0a000102 {
		if !s.legacyControllerFlagsWritten {
			return nil, nil, unsupportedCurrent("PathController lacks reached Time stream flags")
		}
		p.path.flags = s.legacyControllerFlags >> 5
	} else if err := p.path.loadFlags(r, source); err != nil {
		return nil, nil, err
	}
	view, err := p.loadPathMembers(r, source)
	if err != nil {
		return nil, nil, err
	}
	*c.state = newInlineState(c.clock)
	c.loaded = true
	return wire, view, nil
}

func (s *currentSourceStream) linkLegacyPathController(c *currentTimeController) error {
	if c.legacyPath == nil || !c.loaded || c.life.terminal || c.life.snapshot {
		return unsupportedCurrent("SOURCE PathController Link lacks its complete live Load")
	}
	return s.linkPathMembers(c.legacyPath)
}

func (s *currentSourceStream) prepareLegacyPathChannel(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1}
	if s == nil || s.closed || id < 0 || int(id) >= len(s.records) ||
		len(records) != len(s.records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("SOURCE PathController has no actual record namespace")
	}
	c := s.records[id].controller
	if c == nil || c.legacyPath == nil || c.life.terminal || !c.loaded {
		return ch, unsupportedCurrent("SOURCE PathController requires its live loaded receiver")
	}
	if c.record != int(id) || c.clock.Target != owner || s.records[owner].av == nil || records[owner].Local == nil {
		return ch, errors.New("SOURCE PathController lost its physical AV owner")
	}
	if !finite32(c.clock.Frequency) || !finite32(c.clock.Phase) || !finite32(c.clock.Start) || !finite32(c.clock.Stop) {
		return ch, errors.New("nonfinite SOURCE PathController clock")
	}
	ch.clock = c.clock
	return ch, nil
}

func (i *CurrentImport) sampleCurrentLegacyPath(id int32, owner, object int, caller float32) (bool, error) {
	records := i.rig.geometry.Walk.Records
	if i.controls == nil || id < 0 || int(id) >= len(records) || records[id].Type != "NiPathController" {
		return false, nil
	}
	var ch *inlineChannel
	for index := range i.controls.source.channels {
		if candidate := &i.controls.source.channels[index]; candidate.controller == id {
			ch = candidate
			break
		}
	}
	if ch == nil {
		return false, nil
	}
	c := ch.physicalController
	if ch.node != owner || !i.tree.valid(object) {
		return true, errors.New("PathController visited on a foreign owner")
	}
	if c == nil || c.legacyPath == nil || c.legacyPath.path == nil || !c.loaded || !c.linked || c.life.terminal || c.state == nil {
		return true, unsupportedCurrent("PathController Update requires its live loaded/linked receiver")
	}
	node := i.tree.nodes[object]
	if c.target != node || node.replaced {
		return true, unsupportedCurrent("PathController reached a foreign or unavailable physical Target")
	}
	p := c.legacyPath
	percent, err := p.pathUpdateData(&p.path.percent, "NiFloatData")
	if err != nil || percent == nil || !percent.payloadPresent {
		return true, err
	}
	path, err := p.pathUpdateData(&p.path.path, "NiPosData")
	if err != nil || path == nil || !path.payloadPresent {
		return true, err
	}
	at, changed, err := c.state.checkTime(c.clock, caller, i.tree.clock)
	if err != nil || !changed {
		return true, err
	}
	left, right, u, err := p.locatePath(at, percent)
	if err != nil {
		return true, err
	}
	local := rawPlotTransform(node.local)
	store := func() {
		node.local = cityTRS(&local)
		i.controls.nodes[owner] = PoseNode{Local: local, Hidden: node.flags&1 != 0}
	}
	if p.path.flags&0x20 != 0 {

		frame, err := p.pathFollow(left, right, u, func() NIFMatrix3Raw {
			return NIFMatrix3Raw(i.tree.constructionProfile().TextureMatrix)
		}, i.tree.pathBankProcess)
		if err != nil {
			return true, err
		}
		local.Rotation = frame
		store()
	}
	position, err := p.pathPosition(left, right, u)
	if err != nil {
		return true, err
	}
	local.Translation = NIFVec3{position[0], position[1], position[2]}
	store()
	return true, nil
}
