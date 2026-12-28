// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

func (i *CurrentImport) loadCurrentSkins(constructed map[int]*currentSkinState, physical ...bool) (map[int]*currentSkinState, error) {
	if len(physical) != 0 && physical[0] {
		return i.physicalSourceSkins(constructed)
	}
	rig := i.rig
	records := rig.geometry.Walk.Records
	states := make(map[int]*currentSkinState)
	i.skinRecords = make(map[int]*CurrentSkinInstance)
	dataOwners := make(map[int32]*currentSkinData)
	partitions := make(map[int32]*currentSkinPartition)
	partition := func(record int32) (*currentSkinPartition, error) {
		if record == -1 {
			return nil, nil
		}
		if record < 0 || int(record) >= len(records) || records[record].Type != "NiSkinPartition" {
			return nil, errors.New("CURRENT Skin has an invalid Partition link")
		}
		if found := partitions[record]; found != nil {
			return found, nil
		}
		value, err := DecodeNIFSkinPartitionRaw(rig.sourceData, rig.geometry.Header, records[record])
		if err != nil {
			return nil, err
		}
		owner := &currentSkinPartition{source: rig, value: value, resources: &currentSkinPartitionResources{blocks: make([]GeometryResident, len(value.Partitions))}}
		partitions[record] = owner
		return owner, nil
	}
	for record, raw := range records {
		if raw.Type != "NiSkinInstance" {
			continue
		}
		state := constructed[record]
		if state == nil {
			state = newCurrentSkin(record)
		}
		state.identity.source = rig
		value, err := DecodeNIFSkinInstanceRaw(rig.sourceData, rig.geometry.Header, raw)
		if err != nil {
			return nil, err
		}
		state.source = value
		if value.Data != -1 {
			ref := value.Data
			if ref < 0 || int(ref) >= len(records) || records[ref].Type != "NiSkinData" {
				return nil, errors.New("CURRENT Skin has an invalid Data link")
			}
			owner := dataOwners[ref]
			if owner == nil {
				data, err := DecodeNIFSkinDataRaw(rig.sourceData, rig.geometry.Header, records[ref])
				if err != nil {
					return nil, err
				}

				owner = &currentSkinData{value: data, boneCount: uint32(len(data.Bones))}
				owner.legacyPartition, err = partition(data.LegacyPartition)
				if err != nil {
					return nil, err
				}
				dataOwners[ref] = owner
			}
			state.data = owner
		}
		state.partition, err = partition(value.Partition)
		if err != nil {
			return nil, err
		}
		states[record] = state
		i.skinRecords[record] = state.identity
	}
	return states, nil
}

func (i *CurrentImport) skinAVReference(record int32) (currentSkinAVRef, error) {
	if record == -1 {
		return currentSkinAVRef{}, nil
	}
	id, err := i.RecordObject(int(record))
	if err != nil {
		return currentSkinAVRef{}, err
	}
	node := i.tree.nodes[id]
	if node.origin != i {
		return currentSkinAVRef{}, errors.New("CURRENT Skin Link selected a foreign import")
	}
	return currentSkinAVRef{origin: i, occurrence: node.occurrence}, nil
}

func (i *CurrentImport) linkCurrentSkins(states map[int]*currentSkinState) {
	for record := range i.rig.geometry.Walk.Records {
		i.linkCurrentSkinRecord(states, record)
	}
	i.postLinkCurrentSkins(states)
}

func (i *CurrentImport) linkCurrentSkinRecord(states map[int]*currentSkinState, record int) {
	state := states[record]
	if state == nil {
		return
	}
	state.linked = true
	state.root, state.linkIssue = i.skinAVReference(state.source.SkeletonRoot)
	state.bones = make([]currentSkinAVRef, len(state.source.Bones))
	for index, boneRecord := range state.source.Bones {
		ref, err := i.skinAVReference(boneRecord)
		state.bones[index] = ref
		if state.linkIssue == nil {
			state.linkIssue = err
		}
	}
}

func (i *CurrentImport) postLinkCurrentSkins(states map[int]*currentSkinState) {
	for record := range i.rig.geometry.Walk.Records {
		i.postLinkCurrentSkinRecord(states, record)
	}
}
func (i *CurrentImport) postLinkCurrentSkinRecord(states map[int]*currentSkinState, record int) {

	if i.rig.geometry.Header.VersionCode < 0x0a010065 {
		if state := states[record]; state != nil && state.data != nil {
			state.partition = state.data.legacyPartition
			state.data.legacyPartition = nil
		}
	}
}

func (i *CurrentImport) loadedSkin(record *NIFRecordRange, states map[int]*currentSkinState) (*CurrentSkinInstance, error) {
	ref := recordLink(*record, "skin-instance")
	if ref == -1 {
		return nil, nil
	}
	state := states[int(ref)]
	if ref < -1 || state == nil {
		return nil, fmt.Errorf("CURRENT Geometry #%d has an invalid Skin link %d", record.Index, ref)
	}
	return state.identity, nil
}
