// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type currentLegacyLookAtSource struct {
	record, aim int32
	flags       uint16
}
type currentLegacyLookAt struct {
	physical           *currentTimeController
	aim                *plotCurrentAV
	snapshotAimMissing bool
	source             *currentLegacyLookAtSource
	flags              uint16
	target             int
	bound              bool
}

func bindCurrentLegacyLookAt(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("legacy LookAt owner/controller outside source")
	}
	r := &records[id]
	if r.Type != "NiLookAtController" || r.Clock == nil || r.Clock.Target != owner || records[owner].Local == nil {
		return ch, errors.New("legacy LookAt lacks its physical AV owner")
	}
	if r.Animation == nil || r.Animation.Version == 0 || r.Animation.Control == nil {
		return ch, unsupportedCurrent("legacy LookAt lacks its typed Load descriptor")
	}
	source := r.Animation.Control
	if source.LookAt < -1 || int(source.LookAt) >= len(records) {
		return ch, errors.New("legacy LookAt aim is outside source")
	}

	loaded, err := currentControllerLoadFlags(r.Animation.Version, r.Clock.Flags, 0x0c, r.Clock.Backwards)
	if err != nil {
		return ch, err
	}
	flags := source.LookAtFlags
	if r.Animation.Version < 0x0a000102 {
		if !loaded.legacyWritten {
			return ch, errors.New("legacy LookAt lacks Time Load stream prefix")
		}
		flags = loaded.legacyFlags >> 5 & 0xff
	}
	ch.clock = *r.Clock
	ch.clock.Flags = loaded.flags
	ch.legacyLookAt = &currentLegacyLookAtSource{record: id, aim: source.LookAt, flags: flags}
	return ch, nil
}

func (p *InlinePlayback) prepareCurrentLegacyLookAts() {
	p.legacyLookAts = make(map[int32]*currentLegacyLookAt)
	for _, channel := range p.source.channels {
		source := channel.legacyLookAt
		if source != nil && p.legacyLookAts[source.record] == nil {
			p.legacyLookAts[source.record] = &currentLegacyLookAt{source: source, flags: source.flags, target: -1}
		}
	}
}
func (p *InlinePlayback) cloneCurrentLegacyLookAts(source *InlinePlayback, animation *currentAnimationSnapshot) {
	p.legacyLookAts = make(map[int32]*currentLegacyLookAt, len(source.legacyLookAts))
	for id, state := range source.legacyLookAts {
		if state.physical != nil {
			p.legacyLookAts[id] = animation.controller(state.physical).legacyLookAt
			continue
		}
		copy := *state
		p.legacyLookAts[id] = &copy
	}
}
func (i *CurrentImport) bindCurrentLegacyLookAts() error {
	if i.controls == nil {
		return nil
	}
	ids := make([]int32, 0, len(i.controls.legacyLookAts))
	for id := range i.controls.legacyLookAts {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	for _, id := range ids {
		state := i.controls.legacyLookAts[id]
		if state.physical != nil {
			if state.physical.legacyLookAt != state || !state.physical.loaded || !state.physical.linked || state.physical.life.terminal {
				return unsupportedCurrent("legacy LookAt binding lacks its complete physical Link")
			}
			state.projectTarget(i.tree)
			continue
		}
		if state.source.aim >= 0 {
			object, err := i.RecordObject(int(state.source.aim))
			if err != nil {
				return unsupportedCurrent("legacy LookAt target needs its physical occurrence: %v", err)
			}
			state.target = object
		}
		state.bound = true
	}
	return nil
}

func (i *CurrentImport) sampleCurrentLegacyLookAt(id int32, owner, object int) (bool, error) {
	if i.controls == nil {
		return false, nil
	}
	state := i.controls.legacyLookAts[id]
	if state == nil {
		return false, nil
	}
	if !state.bound {
		return true, errors.New("legacy LookAt lacks its physical Link")
	}
	var channel *inlineChannel
	for index := range i.controls.source.channels {
		candidate := &i.controls.source.channels[index]
		if candidate.controller == id && candidate.legacyLookAt != nil {
			channel = candidate
			break
		}
	}
	if channel == nil || channel.node != owner {
		return true, errors.New("legacy LookAt visited on a foreign owner")
	}
	if state.physical != nil {
		return i.samplePhysicalLegacyLookAt(state, channel, object)
	}
	if state.target < 0 || channel.clock.Flags&8 == 0 {
		return true, nil
	}
	if !i.tree.valid(object) || !i.tree.valid(state.target) {
		return true, errors.New("legacy LookAt reached an unavailable AV")
	}
	node := i.tree.nodes[object]
	local := rawPlotTransform(node.local)
	var parent *NIFTransformRaw
	if node.parent >= 0 {
		if !i.tree.valid(node.parent) {
			return true, errors.New("legacy LookAt reached an unavailable parent")
		}
		world := rawPlotTransform(i.tree.nodes[node.parent].world)
		parent = &world
	}
	aim := rawPlotTransform(i.tree.nodes[state.target].world).Translation
	basis, _, err := lookAtLegacyBasis24(local.Translation, aim, parent, state.flags)
	if err != nil {
		return true, err
	}
	local.Rotation = basis
	node.local = cityTRS(&local)
	i.controls.nodes[owner] = PoseNode{Local: local, Hidden: node.flags&1 != 0}
	return true, nil
}
