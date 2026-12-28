// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"slices"

	"bonasusx5/internal/lsystem"
)

type CurrentSkinInstance struct {
	source *Rig
	record int
}

type currentGeometrySkinSlot struct{ constructed byte }

type currentSkinAVRef struct {
	origin     *CurrentImport
	occurrence int
}

func (r currentSkinAVRef) object() (int, error) {
	if r.origin == nil || r.origin.tree == nil {
		return -1, errors.New("CURRENT Skin has a null AV link")
	}
	id, err := r.origin.Object(r.occurrence)
	if err != nil || !r.origin.tree.valid(id) {
		return -1, errors.New("CURRENT Skin lost its physical AV link")
	}
	node := r.origin.tree.nodes[id]
	if !node.effectSnapshot && node.effectLifetime != nil && node.effectLifetime.terminal {
		return -1, unsupportedCurrent("CURRENT Skin raw AV link reached a retired owner")
	}
	return id, nil
}

func (r currentSkinAVRef) world() (lsystem.DefinitionTransform, error) {
	id, err := r.object()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}
	return r.origin.tree.nodes[id].world, nil
}

type currentSkinData struct {
	current                                                  *currentSkinLifetime
	boneCount                                                uint32
	boneCountKnown, bonesAllocated, weightsFreed, bonesFreed bool
	partitionPendingRetain                                   bool
	value                                                    NIFSkinDataRaw
	drawHeader                                               *NIFSkinDataRaw
	legacyPartition                                          *currentSkinPartition
	transformKnown                                           [13]uint8
	bones                                                    *currentSkinBoneStorage
	boneStates                                               []currentSkinBoneState
}

type currentSkinPartitionResources struct{ blocks []GeometryResident }

type currentSkinPartition struct {
	current                                       *currentSkinLifetime
	blockCount                                    uint32
	blockCountKnown, blocksAllocated, blocksFreed bool
	resources                                     *currentSkinPartitionResources
	blocks                                        []currentSkinPartitionBlock
	source                                        *Rig
	value                                         NIFSkinPartitionRaw
}

type currentSkinCache struct {
	stamp    uint32
	capacity uint32
	palette  *currentSkinPaletteBuffer
	format   uint32
	world    *currentSkinPaletteBuffer
	complete bool
}

type currentSkinState struct {
	current                                       *currentSkinLifetime
	boneRefCount                                  uint32
	boneRefCountKnown, bonesAllocated, bonesFreed bool
	dataPendingRetain, partitionPendingRetain     bool
	identity                                      *CurrentSkinInstance
	source                                        NIFSkinInstanceRaw
	data                                          *currentSkinData
	partition                                     *currentSkinPartition
	root                                          currentSkinAVRef
	bones                                         []currentSkinAVRef
	cache                                         *currentSkinCache
	linkIssue                                     error
	linked                                        bool
}

func newCurrentSkin(record int) *currentSkinState {
	return &currentSkinState{identity: &CurrentSkinInstance{record: record},
		cache: &currentSkinCache{stamp: ^uint32(0)}}
}

func (s *CurrentTree) currentSkin(handle *CurrentSkinInstance) (*currentSkinState, error) {
	if s == nil || handle == nil || s.skins[handle] == nil {
		return nil, errors.New("CURRENT Skin handle is outside this owner's bank")
	}
	state := s.skins[handle]
	if state.current != nil && !state.current.snapshot && state.current.terminal {
		return nil, unsupportedCurrent("CURRENT Skin observation reached its terminal allocation")
	}
	if state.linkIssue != nil {
		return nil, fmt.Errorf("CURRENT Skin lacks its linked AV namespace: %w", state.linkIssue)
	}
	if !state.linked {
		return nil, errors.New("CURRENT Skin has not reached Link")
	}
	return state, nil
}

func (i *CurrentImport) SkinInstanceForRecord(record int) (*CurrentSkinInstance, error) {
	if i == nil || i.tree == nil {
		return nil, errors.New("CURRENT Skin lookup has no import")
	}
	handle := i.skinRecords[record]
	state, err := i.tree.currentSkin(handle)
	if err != nil {
		return nil, err
	}
	if state.current != nil {
		if state.current.terminal || state.current.retired || (!state.current.snapshot && state.current.references == 0) {
			return nil, unsupportedCurrent("Skin #%d has no live physical owner", record)
		}
	} else if i.tree.owningSkinSlots(state.identity) == 0 {
		return nil, unsupportedCurrent("Skin #%d has no qualified retained owner", record)
	}
	return handle, nil
}

func (s *CurrentTree) GeometrySkin(object int) (*CurrentSkinInstance, error) {
	if s == nil || !s.valid(object) || (s.nodes[object].shape == nil && s.nodes[object].geometry == nil) {
		return nil, errors.New("CURRENT Skin target is not Geometry")
	}
	return s.nodes[object].skin, nil
}

func (s *CurrentTree) SetGeometrySkin(object int, next *CurrentSkinInstance) error {
	if s == nil || !s.valid(object) || (s.nodes[object].shape == nil && s.nodes[object].geometry == nil) {
		return errors.New("CURRENT Skin target is not Geometry")
	}
	node := s.nodes[object]
	if node.geometry != nil && !node.effectSnapshot {
		var state *currentSkinState
		if next != nil {
			var err error
			state, err = s.currentSkin(next)
			if err != nil {
				return err
			}
		}
		return setCurrentGeometrySkin(node, state)
	}
	if node.skin == next {
		return nil
	}
	if node.skinSlot == nil {
		return unsupportedCurrent("generated Geometry lacks its qualified owning Skin slot")
	}
	for id, alias := range s.nodes {
		if id != object && alias != nil && alias.skinSlot == node.skinSlot {
			return unsupportedCurrent("Geometry Skin assignment requires one materialized AV per physical slot")
		}
	}
	if node.skin != nil {
		if _, err := s.currentSkin(node.skin); err != nil {
			return err
		}
		if s.owningSkinSlots(node.skin) < 2 {
			return unsupportedCurrent("last qualified Skin owner requires reference closure and renderer retirement")
		}
	}
	if next != nil {
		if _, err := s.currentSkin(next); err != nil {
			return err
		}
		if s.owningSkinSlots(next) == 0 {
			return unsupportedCurrent("Skin assignment lacks a qualified live owner")
		}
	}

	node.skin = next
	return nil
}

func (s *CurrentTree) owningSkinSlots(handle *CurrentSkinInstance) int {
	slots := make(map[*currentGeometrySkinSlot]bool)
	visited := make(map[int]bool)
	var visit func(int)
	visit = func(id int) {
		if !s.valid(id) || visited[id] {
			return
		}
		visited[id] = true
		node := s.nodes[id]
		if !node.replaced && node.shape != nil && node.skin == handle && node.skinSlot != nil {
			slots[node.skinSlot] = true
		}
		for _, child := range node.children {
			if child >= 0 {
				visit(child)
			}
		}
	}
	for _, origin := range s.imports {
		visit(origin.root)
	}
	return len(slots)
}

func (state *currentSkinState) snapshot(origins map[*CurrentImport]*CurrentImport, payloads *currentSkinSnapshot) (*currentSkinState, error) {
	copy := *state
	copy.current = state.current.observation()
	copy.data = payloads.data(state.data)
	copy.partition = payloads.partition(state.partition)
	copy.bones = slices.Clone(state.bones)

	rebase := func(ref currentSkinAVRef) (currentSkinAVRef, error) {
		if ref.origin == nil {
			return ref, nil
		}
		origin := origins[ref.origin]
		if origin == nil {
			return currentSkinAVRef{}, unsupportedCurrent("Skin snapshot requires the closure of its external AV owner")
		}
		return currentSkinAVRef{origin: origin, occurrence: ref.occurrence}, nil
	}
	var err error
	copy.root, err = rebase(state.root)
	if err != nil {
		return nil, err
	}
	for index, ref := range state.bones {
		copy.bones[index], err = rebase(ref)
		if err != nil {
			return nil, err
		}
	}
	return &copy, nil
}

func (s *CurrentTree) linkGeometrySkin(node *plotCurrentAV, state *currentSkinState) {
	if s.skins == nil {
		s.skins = make(map[*CurrentSkinInstance]*currentSkinState)
	}
	s.skins[state.identity] = state
	node.skin = state.identity
}

func (s *CurrentTree) snapshotSkins(source *CurrentTree, origins map[*CurrentImport]*CurrentImport, payloads *currentSkinSnapshot) error {
	if source.skins == nil {
		return nil
	}
	s.skins = make(map[*CurrentSkinInstance]*currentSkinState, len(source.skins))

	for handle, state := range source.skins {
		copy, err := state.snapshot(origins, payloads)
		if err != nil {
			return err
		}
		s.skins[handle] = copy
	}
	return nil
}

type currentSkinSnapshot struct {
	dataCopies      map[*currentSkinData]*currentSkinData
	partitionCopies map[*currentSkinPartition]*currentSkinPartition
}

func (s *currentSkinSnapshot) data(source *currentSkinData) *currentSkinData {
	if source == nil {
		return nil
	}
	if copied := s.dataCopies[source]; copied != nil {
		return copied
	}
	copied := *source
	copied.current = source.current.observation()
	copied.drawHeader = nil
	copied.value.Bones = slices.Clone(source.value.Bones)
	copied.boneStates = slices.Clone(source.boneStates)
	if s.dataCopies == nil {
		s.dataCopies = make(map[*currentSkinData]*currentSkinData)
	}
	s.dataCopies[source] = &copied
	copied.legacyPartition = s.partition(source.legacyPartition)
	return &copied
}

func (s *currentSkinSnapshot) partition(source *currentSkinPartition) *currentSkinPartition {
	if source == nil {
		return nil
	}
	if copied := s.partitionCopies[source]; copied != nil {
		return copied
	}
	copied := *source
	copied.current = source.current.observation()
	copied.blocks = slices.Clone(source.blocks)
	copied.value.Partitions = slices.Clone(source.value.Partitions)
	if s.partitionCopies == nil {
		s.partitionCopies = make(map[*currentSkinPartition]*currentSkinPartition)
	}
	s.partitionCopies[source] = &copied
	return &copied
}
