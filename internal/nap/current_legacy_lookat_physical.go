// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
)

func (s *currentSourceStream) loadLegacyLookAtController(r *kfReader, source *nifRecordReader, c *currentTimeController) (*KFController, *KFControlFields, error) {
	if c == nil || c.life.kind != "NiLookAtController" || c.legacyLookAt == nil {
		return nil, nil, unsupportedCurrent("SOURCE legacy LookAt lost its physical factory receiver")
	}
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, nil, err
	}
	v := c.legacyLookAt
	if r.version < 0x0a000102 {
		if !s.legacyControllerFlagsWritten {
			return nil, nil, unsupportedCurrent("legacy LookAt lacks reached Time stream flags")
		}
		v.flags = s.legacyControllerFlags >> 5 & 0xff
	} else {
		currentCompactSourceBytes(r, source, 2, func(raw []byte) error {
			var bits [2]byte
			binary.LittleEndian.PutUint16(bits[:], v.flags)
			copy(bits[:], raw)
			v.flags = binary.LittleEndian.Uint16(bits[:])
			return nil
		})
		if r.err != nil {
			return nil, nil, r.err
		}
	}
	aim := r.refRole("look-at-node")
	if r.err != nil {
		return nil, nil, r.err
	}
	v.source = &currentLegacyLookAtSource{record: int32(c.record), aim: aim, flags: v.flags}
	*c.state = newInlineState(c.clock)
	c.loaded = true
	return wire, &KFControlFields{LookAtFlags: v.flags, LookAt: aim}, nil
}

func (s *currentSourceStream) linkLegacyLookAtController(c *currentTimeController) error {
	v := c.legacyLookAt
	if v == nil || v.source == nil || !c.loaded {
		return unsupportedCurrent("SOURCE legacy LookAt Link lacks complete Load")
	}
	var aim *plotCurrentAV
	if id := v.source.aim; id >= 0 {
		if int(id) >= len(s.records) {
			return errors.New("legacy LookAt deferred Aim is outside source")
		}
		aim = s.records[id].av
		if aim == nil {
			return unsupportedCurrent("SOURCE legacy LookAt Aim lacks its physical AV receiver")
		}
	}
	v.aim, v.bound = aim, true
	return nil
}

func (p *InlinePlayback) aliasPhysicalLegacyLookAt(c *currentTimeController, ch *inlineChannel) error {
	if p == nil || c == nil || c.legacyLookAt == nil || ch == nil || ch.legacyLookAt == nil ||
		int32(c.record) != ch.controller || c.legacyLookAt.physical != c || !c.loaded {
		return unsupportedCurrent("legacy LookAt playback lost its sole physical controller")
	}
	if p.legacyLookAts == nil {
		p.legacyLookAts = make(map[int32]*currentLegacyLookAt)
	}
	p.legacyLookAts[ch.controller] = c.legacyLookAt
	return nil
}

func (v *currentLegacyLookAt) projectTarget(tree *CurrentTree) {
	v.target = -1
	if tree == nil || v.aim == nil {
		return
	}
	for id, node := range tree.nodes {
		if node == v.aim {
			v.target = id
			return
		}
	}
}

func (c *nativeInlineCopy) processLegacyLookAtController(source *currentTimeController) error {
	fresh := c.controllerCopies[source]
	if source == nil || source.legacyLookAt == nil || fresh == nil || fresh.legacyLookAt == nil {
		return unsupportedCurrent("native legacy LookAt Process lacks its registered typed copy")
	}
	if aim := source.legacyLookAt.aim; aim != nil {
		mapped, err := c.controllerTarget(aim)
		if err != nil {
			return err
		}
		if mapped != nil {
			fresh.legacyLookAt.aim = mapped
		}
	}
	if c.target != nil {
		fresh.legacyLookAt.projectTarget(c.target.tree)
	}
	return nil
}

func (i *CurrentImport) samplePhysicalLegacyLookAt(v *currentLegacyLookAt, ch *inlineChannel, object int) (bool, error) {
	c := v.physical
	if c == nil || c.legacyLookAt != v || ch.physicalController != c || !c.loaded || !c.linked ||
		c.life.terminal || !v.bound || v.snapshotAimMissing {
		return true, unsupportedCurrent("legacy LookAt sample lacks its complete physical controller")
	}
	aim := v.aim
	if aim == nil || c.clock.Flags&8 == 0 {
		return true, nil
	}
	if !i.tree.valid(object) {
		return true, errors.New("legacy LookAt reached an unavailable owner")
	}
	node := i.tree.nodes[object]
	if c.target != node || node.replaced || aim.replaced || aim.effectSnapshot != c.life.snapshot ||
		(!c.life.snapshot && (aim.effectLifetime == nil || aim.effectLifetime.terminal)) ||
		(c.life.snapshot && aim.effectLifetime != nil) {
		return true, unsupportedCurrent("legacy LookAt reached a foreign or unavailable physical Target/Aim")
	}
	local := rawPlotTransform(node.local)
	var parent *NIFTransformRaw
	if node.parent >= 0 {
		if !i.tree.valid(node.parent) {
			return true, errors.New("legacy LookAt reached an unavailable parent")
		}
		world := rawPlotTransform(i.tree.nodes[node.parent].world)
		parent = &world
	}
	position := rawPlotTransform(aim.world).Translation
	basis, _, err := lookAtLegacyBasis24(local.Translation, position, parent, v.flags)
	if err != nil {
		return true, err
	}
	local.Rotation = basis
	node.local = cityTRS(&local)
	i.controls.nodes[ch.node] = PoseNode{Local: local, Hidden: node.flags&1 != 0}
	return true, nil
}
