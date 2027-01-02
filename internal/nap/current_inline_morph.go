// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentInlineMorph struct {
	physical        *currentTimeController
	ownedInputs     []CurrentInterpolatorReference
	inputPending    []bool
	arrayDestroy    int
	arrayDestroying bool
	dataPending     bool
	dataRef         int32
	inputRefs       []int32
	channel         int
	clock           KFController
	state           currentMorphState
	always          bool
	linked          bool
	issue           error
}

func bindCurrentInlineMorph(records []NIFRecordRange, owner, id int32) (inlineChannel, error) {
	ch := inlineChannel{controller: id, node: int(owner), property: -1}
	if id < 0 || int(id) >= len(records) || owner < 0 || int(owner) >= len(records) {
		return ch, errors.New("Morph controller/owner outside physical source")
	}
	r := &records[id]
	if r.Clock == nil || r.Animation == nil || r.Animation.Morpher == nil || r.Clock.Target != owner {
		return ch, errors.New("Morph lacks its typed controller or physical Target")
	}
	if records[owner].Type != "NiTriShape" && records[owner].Type != "NiTriStrips" {
		return ch, unsupportedCurrent("Morph Target %s requires its geometry operator", records[owner].Type)
	}
	ch.clock = *r.Clock
	flags, err := currentControllerLoadFlags(r.Animation.Version, ch.clock.Flags, 0x8c, ch.clock.Backwards)
	if err != nil {
		return ch, err
	}
	ch.clock.Flags, err = currentInterpControllerLoadFlags(r.Animation.Version, flags.flags, ch.clock.ManagerControlledByte)
	if err != nil {
		return ch, err
	}
	morph := *r.Animation.Morpher
	if flags.legacyWritten {
		morph.Flags = (flags.legacyFlags >> 5) & 0x3f
	}
	ch.morphInput = &morph
	return ch, nil
}

func (p *InlinePlayback) initializeCurrentMorphs() {
	p.morphs = make(map[int32]*currentInlineMorph)
	p.morphData = make(map[int32]*currentMorphData)
	for index, ch := range p.source.channels {
		if ch.morphInput == nil {
			continue
		}
		p.morphs[ch.controller] = &currentInlineMorph{channel: index, clock: ch.clock,
			state: currentMorphState{flags: ch.morphInput.Flags}, always: ch.morphInput.AlwaysUpdate != 0}
	}
}

func (i *CurrentImport) prepareCurrentMorphs() error {
	p := i.controls
	if p == nil || len(p.morphs) == 0 {
		return nil
	}
	records := i.rig.geometry.Walk.Records

	needed := make(map[int32]bool)
	for _, control := range p.morphs {
		if control.physical != nil {
			continue
		}
		ref := p.source.channels[control.channel].morphInput.Data
		if ref < -1 || ref >= int32(len(records)) || (ref >= 0 && (records[ref].Animation == nil || records[ref].Animation.Morph == nil)) {
			return fmt.Errorf("Morph has invalid physical Data #%d", ref)
		}
		if ref >= 0 {
			needed[ref] = true
		}
	}
	loadIssues := make(map[int32]error)
	for id := range records {
		if !needed[int32(id)] {
			continue
		}
		data, err := loadCurrentMorphData(records[id].Animation.Morph, records[id].Animation.Version)
		p.morphData[int32(id)], loadIssues[int32(id)] = data, err
	}
	for id := range records {
		control := p.morphs[int32(id)]
		if control == nil {
			continue
		}
		if control.physical != nil {
			if !control.physical.linked || !control.linked {
				return unsupportedCurrent("physical Morph view precedes completed SOURCE Link")
			}
			delete(i.controllerIssues, int32(id))
			continue
		}
		ch := &p.source.channels[control.channel]
		source := ch.morphInput
		if err := loadIssues[source.Data]; err != nil {
			control.issue = err
			continue
		}
		version := records[id].Animation.Version
		data := p.morphData[source.Data]

		if ch.node > id || recordLink(records[ch.node], "geometry-data") == -1 {
			control.issue = unsupportedCurrent("Morph Link requires its reached Geometry Data before the first NULL-derived access")
			if version >= 0x0a000110 {

				control.issue = control.state.setData(data, func(d *currentMorphData) error {
					return setCurrentMorphBound(nil, d)
				})
			}
			continue
		}
		object, err := i.RecordObject(ch.node)
		if err != nil {
			return err
		}
		target, err := i.tree.GeometryData(object)
		if err != nil {
			return err
		}
		linkCurrentMorphGeometry(version, target)
		err = control.state.linkInputs(version, data, target, uint32(len(source.Interpolators)), func(slot uint32) (currentMorphInput, error) {
			ref := source.Interpolators[slot]
			if ref == -1 {
				return nil, nil
			}
			input, err := bindCurrentFloat(records, ref)
			if err != nil {
				return nil, err
			}
			p.addCurrentFloat(input)
			return p.floats[ref], nil
		})
		if err != nil {
			control.issue = err
			continue
		}
		control.linked = true
		delete(i.controllerIssues, int32(id))
	}
	return nil
}

func (p *InlinePlayback) sampleCurrentMorphTime(id int32, at float32, cache *InlineTimeCache) error {
	control := p.morphs[id]
	if control == nil || !control.linked {
		if control != nil && control.issue != nil {
			return control.issue
		}
		return unsupportedCurrent("Morph #%d requires its physical CURRENT Link", id)
	}
	if control.physical != nil {
		if err := control.validatePhysical(); err != nil {
			return err
		}
		return control.state.updateTime(control.physical.state, control.physical.clock, at, cache, control.always)
	}
	return control.state.updateTime(&p.states[control.channel], control.clock, at, cache, control.always)
}

func (i *CurrentImport) deformCurrentMorph(id int32) error {
	if i.managed != nil {
		return i.managed.deformManagedMorph(id)
	}
	p := i.controls
	if p == nil || p.morphs[id] == nil {
		return unsupportedCurrent("Morph #%d lacks its physical CURRENT state", id)
	}
	control := p.morphs[id]
	return i.deformMorphControl(control, p.states[control.channel].scaled, nil)
}

func (i *CurrentImport) deformMorphControl(control *currentInlineMorph, at float32, blendSample func(*currentBlend, float32) (float32, bool, error)) error {
	if !control.state.dirty {
		return nil
	}
	if control.issue != nil {
		return control.issue
	}
	var target *CurrentGeometryData
	if control.physical != nil {
		if err := control.validatePhysical(); err != nil {
			return err
		}
		node := control.physical.target
		if node == nil || node.origin != i || node.replaced {
			return unsupportedCurrent("physical Morph draw lacks its actual same-tree Geometry Target")
		}
		found := false
		for _, actual := range i.tree.nodes {
			if actual == node {
				found = true
				break
			}
		}
		if !found {
			return unsupportedCurrent("physical Morph snapshot cannot recover an external Target from wire metadata")
		}
		var err error
		target, err = control.physicalGeometry()
		if err != nil {
			return err
		}
		if target == nil {
			return unsupportedCurrent("physical Morph draw reaches NULL Geometry Data")
		}
	} else {
		object, err := i.RecordObject(int(control.clock.Target))
		if err != nil {
			return err
		}
		target, err = i.tree.GeometryData(object)
		if err != nil {
			return err
		}
	}
	if target.releasedInputs&1 != 0 {

		control.state.dirty = false
		return nil
	}
	var normals func() error
	if target.Value().Normals != nil {
		normals = func() error { return updateCurrentMorphNormalsVisit(target, i.normalTable()) }
	}
	lookup := func(slot uint16) error {
		if int(slot) >= len(control.state.inputs) {
			return unsupportedCurrent("Morph input slot %d exceeds its physical array", slot)
		}
		return nil
	}
	sink := currentMorphSink{lookup: lookup, markDirty: func() { target.orConsistency(1) }, normals: normals,
		writeVertices: func(source [][3]float32, weight float32, erase bool) error {
			return target.writeVertices(func(vertices []NIFVec3) error {
				if erase {
					clear(vertices)
					return nil
				}
				for index, vertex := range vertices {
					if index >= len(source) {
						return unsupportedCurrent("Morph target position %d exceeds its physical vector range", index)
					}
					v := morphAddVertex24([3]float32{vertex.X, vertex.Y, vertex.Z}, source[index], weight)
					vertices[index] = NIFVec3{v[0], v[1], v[2]}
				}
				return nil
			})
		}}
	applied, err := control.state.deform(sink, at, func(slot uint16, at float32) (float32, bool, error) {
		input := control.state.inputs[slot]
		switch value := input.(type) {
		case nil:
			return 0, false, nil
		case *currentFloatState:
			return value.sample(at)
		case *currentBlend:
			if blendSample == nil {
				return 0, false, unsupportedCurrent("Morph managed blend requires its reached actor input owner")
			}
			return blendSample(value, at)
		default:
			return 0, false, unsupportedCurrent("Morph physical scalar input has no qualified operator")
		}
	})
	if applied && err == nil {
		target.morphApplied = true
	}
	return err
}

func (p *InlinePlayback) cloneCurrentMorphs(source *InlinePlayback, animation *currentAnimationSnapshot) {
	p.morphData = make(map[int32]*currentMorphData, len(source.morphData))
	dataCopies := make(map[*currentMorphData]*currentMorphData)
	inputs := make(map[*currentFloatState]*currentFloatState)
	for id, old := range source.floats {
		inputs[old] = p.floats[id]
	}
	cloneInput := func(old *currentFloatState) *currentFloatState {
		if old == nil {
			return nil
		}
		if current := inputs[old]; current != nil {
			return current
		}
		copy := *old
		copy.compact = old.compact.snapshot(nil)
		inputs[old] = &copy
		return &copy
	}
	cloneData := func(old *currentMorphData) *currentMorphData {
		if old == nil {
			return nil
		}
		if old.life != nil {
			return animation.morphData(old)
		}
		if current := dataCopies[old]; current != nil {
			return current
		}
		copy := *old
		dataCopies[old] = &copy
		copy.weights = append([]float32(nil), old.weights...)
		copy.inputs = make([]*currentFloatState, len(old.inputs))
		for j, input := range old.inputs {
			copy.inputs[j] = cloneInput(input)
		}
		return &copy
	}
	for id, data := range source.morphData {
		p.morphData[id] = cloneData(data)
	}
	p.morphs = make(map[int32]*currentInlineMorph, len(source.morphs))
	for id, old := range source.morphs {
		if old.physical != nil {
			p.morphs[id] = animation.controller(old.physical).morph
			continue
		}
		copy := *old
		copy.state.data = cloneData(old.state.data)
		copy.state.inputs = make([]currentMorphInput, len(old.state.inputs))
		for slot, input := range old.state.inputs {
			switch value := input.(type) {
			case *currentFloatState:
				copy.state.inputs[slot] = cloneInput(value)
			}
		}
		p.morphs[id] = &copy
	}
}
