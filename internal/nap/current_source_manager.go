// SPDX-License-Identifier: MIT
package nap

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"math"
)

type currentManagerSource struct {
	sequenceCount              uint32
	sequenceRecords            []int32
	paletteRecord              int32
	palettePendingRetain       bool
	postLinkEntered            bool
	postLinkIndex              int
	loaded, linked, postLinked bool
	linkIndex                  int
	linkTemp                   CurrentControllerSequenceSlot
}

func newCurrentDefaultManager(c *currentTimeController) *currentActorManager {
	return &currentActorManager{physical: c, physicalID: -1, sequenceNames: make(map[string]int)}
}

func (s *currentSourceStream) loadSourceManager(r *kfReader, c *currentTimeController) (*KFController, *KFControllerManager, error) {
	if c == nil || c.manager == nil || c.manager.source != nil {
		return nil, nil, unsupportedCurrent("SOURCE Manager Load requires its fresh default constructor")
	}
	if r.version < 0x0a010068 {
		return nil, nil, unsupportedCurrent("SOURCE legacy Manager Palette Link receiver is not qualified")
	}
	m := c.manager
	state := &currentManagerSource{paletteRecord: -1}
	m.source = state

	if r.version >= 0x05000006 && r.version < 0x0a010072 {
		r.word()
	}
	if r.err != nil {
		return nil, nil, r.err
	}
	clock, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return nil, nil, err
	}
	raw := r.byte()
	if r.err != nil {
		return clock, nil, r.err
	}
	m.cumulative = raw != 0
	state.sequenceCount = r.word()
	if r.err != nil {
		return clock, nil, r.err
	}
	for j := uint32(0); j < state.sequenceCount; j++ {
		id := r.refRole(fmt.Sprintf("sequence[%d]", j))
		if r.err != nil {
			return clock, nil, r.err
		}
		state.sequenceRecords = append(state.sequenceRecords, id)
	}
	state.paletteRecord = r.refRole("object-palette")
	if r.err != nil {
		return clock, nil, r.err
	}
	var palette *currentPhysicalAVPalette
	if state.paletteRecord >= 0 {
		palette = s.records[state.paletteRecord].avPalette
		if palette == nil {
			return clock, nil, unsupportedCurrent("SOURCE Manager Palette lacks its physical factory allocation")
		}
	}
	if m.palette != palette {
		if err := m.palette.release(); err != nil {
			return clock, nil, err
		}
		m.palette = palette
		state.palettePendingRetain = palette != nil
		if err := palette.retain(); err != nil {
			return clock, nil, err
		}
		state.palettePendingRetain = false
	}
	*c.state = newInlineState(c.clock)
	state.loaded = true
	return clock, &KFControllerManager{Cumulative: m.cumulative, Sequences: append([]int32(nil), state.sequenceRecords...), ObjectPalette: state.paletteRecord}, nil
}

func (s *currentSourceStream) linkSourceManager(record int) error {
	c := s.records[record].controller
	if c == nil || c.manager == nil || c.manager.source == nil {
		return nil
	}
	m, state := c.manager, c.manager.source
	if state.linked {
		return nil
	}
	if !state.loaded || !c.linked {
		return errors.New("SOURCE Manager Link precedes its complete Load/base Link")
	}
	if state.sequenceCount > math.MaxUint16 {
		return unsupportedCurrent("SOURCE Manager reserve exceeds its physical WORD sequence array")
	}
	if uint64(len(state.sequenceRecords)) != uint64(state.sequenceCount) {
		return errors.New("SOURCE Manager lost its deferred link queue")
	}
	for state.linkIndex < len(state.sequenceRecords) {
		id := state.sequenceRecords[state.linkIndex]
		if id < 0 || int(id) >= len(s.records) || s.records[id].sequence == nil {
			return unsupportedCurrent("animation manager requires a live sequence")
		}
		p := s.records[id].sequence
		if p.manager != nil || !p.sourceManager.isNull() {
			state.linkIndex++
			continue
		}
		p.manager = m
		p.sourceManager = currentSourceRootReference{controller: c}
		if !p.targetNamePresent {
			if c.target == nil || c.target.record == nil {
				return unsupportedCurrent("SOURCE Manager root-name fallback requires its actual Target")
			}
			if err := p.replaceName(true, c.target.nameOwner.borrow(c.target.namePresent)); err != nil {
				return err
			}
		}
		if err := state.linkTemp.Set(CurrentControllerSequenceReference{sequence: p}); err != nil {
			return err
		}
		index := len(m.sequences)
		slot := new(CurrentControllerSequenceSlot)
		m.sequenceOwners = append(m.sequenceOwners, slot)
		m.sequences = append(m.sequences, nil)
		if err := slot.Set(state.linkTemp.Borrow()); err != nil {
			return err
		}
		m.sequences[index] = &p.currentActorSequence
		if !p.namePresent {
			return unsupportedCurrent("SOURCE Manager name index requires the actual non-NULL Sequence name")
		}
		m.sequenceNames[p.name] = index
		if err := state.linkTemp.Clear(); err != nil {
			return err
		}
		state.linkIndex++
	}
	state.linked = true
	return nil
}

func (s *currentSourceStream) postLinkSourceManager(origin *CurrentImport, record int) error {
	c := s.records[record].controller
	if c == nil || c.manager == nil || c.manager.source == nil {
		return nil
	}
	m, state := c.manager, c.manager.source
	if state.postLinked {
		return nil
	}
	if !s.linkComplete || !state.linked {
		return errors.New("SOURCE Manager PostLink precedes the complete Link pass")
	}
	if state.postLinkEntered {
		return unsupportedCurrent("SOURCE Manager retains an unfinished PostLink caller frame")
	}
	occupied := false
	for _, sequence := range m.sequences {
		if sequence != nil {
			occupied = true
			break
		}
	}
	if !occupied {

		state.postLinkEntered, state.postLinked = true, true
		return nil
	}
	if origin == nil || !origin.physicalSource || origin.rig == nil || origin.rig.geometry == nil || !isCurrentKFSourceVersion(s.version) {
		return unsupportedCurrent("SOURCE Manager binding requires its admitted modern physical AV import")
	}
	master := -1
	for id, node := range origin.tree.nodes {
		if node == c.target && node.origin == origin {
			master = id
			break
		}
	}
	if master < 0 {
		return unsupportedCurrent("SOURCE Manager PostLink Target is outside its physical import")
	}
	m.currentControllerBank = currentControllerBankForImport(origin)
	origin.managed = m.currentControllerBank
	m.body, m.master, m.physicalID = origin.root, master, c.record
	if s.sequenceWire == nil {
		s.sequenceWire = currentSequenceFileView(origin.rig.geometry.Header, origin.rig.geometry.Walk)
		s.sequenceWire.AssetRef = AssetRef{SHA256: fmt.Sprintf("%x", sha256.Sum256(origin.rig.sourceData))}
	}
	if err := s.seedSequenceXYZ(); err != nil {
		return err
	}
	state.postLinkEntered = true
	for state.postLinkIndex < len(m.sequences) {
		sequence := m.sequences[state.postLinkIndex]
		if sequence != nil {
			p := sequence.physical
			if p == nil || p.life.terminal || p.life.snapshot || !p.loaded || !p.linked {
				return unsupportedCurrent("SOURCE Manager PostLink requires its live loaded and linked Sequence")
			}
			if p.record < 0 || p.record >= len(s.records) || s.records[p.record].sequence != p {
				return unsupportedCurrent("SOURCE Manager Sequence belongs to another acquisition")
			}
			sequence.wire = currentSequenceWire{file: s.sequenceWire, sequence: s.sequenceWire.Records[p.record].Sequence}
			if err := m.bindPhysicalSequenceBody(sequence, linkedPhysicalSequenceDescriptorCString, s.prepareSequenceTransform); err != nil {
				return err
			}
		}
		state.postLinkIndex++
	}
	state.postLinked = true
	return nil
}

func (s *currentSourceStream) seedSequenceXYZ() error {
	if s.sequenceXYZSeeded {
		return nil
	}
	for _, entry := range s.records {
		input := entry.interpolator
		if input == nil || input.sampled == nil || input.sampled.xyz == nil {
			continue
		}
		if input.data == nil || input.sampled.source == nil || input.sampled.source.data != &input.data.value {
			return unsupportedCurrent("SOURCE Sequence XYZ lost its actual Data identity")
		}
		key := &input.data.value
		if s.sequenceXYZ == nil {
			s.sequenceXYZ = make(currentXYZBank)
		}
		if old := s.sequenceXYZ[key]; old != nil && old != input.sampled.xyz {
			return unsupportedCurrent("SOURCE inputs have conflicting XYZ key-blocks for one actual Data")
		}
		s.sequenceXYZ[key] = input.sampled.xyz
	}
	s.sequenceXYZSeeded = true
	return nil
}
func (s *currentSourceStream) prepareSequenceTransform(track *trackBinding) error {
	input := track.physicalInput.interpolator
	if input == nil || input.life.terminal || !input.loaded {
		return unsupportedCurrent("SOURCE Sequence requires its live Transform input")
	}
	if input.lookAt != nil {
		return preparePhysicalSequenceLookAt(track)
	}
	if input.path != nil {
		return preparePhysicalSequencePath(track)
	}
	if input.compact != nil {
		if input.life.kind != "NiBSplineCompTransformInterpolator" {
			return unsupportedCurrent("SOURCE compact Transform requires its typed receiver")
		}
		return input.preparePhysicalCompactSampler()
	}
	return preparePhysicalSequenceTransform(input, nil, &s.sequenceXYZ)
}
