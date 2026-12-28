// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"slices"
)

type currentSkinPartitionBlock struct {
	buffers, freed uint8
	knownBytes     [6]uint64
	indices        []uint16
}

func isCurrentSkinKind(kind string) bool {
	return kind == "NiSkinInstance" || kind == "NiSkinData" || kind == "NiSkinPartition"
}
func (s *currentSourceStream) constructSkin(record int, kind string) error {
	r := &s.records[record]
	life := &currentSkinLifetime{kind: kind, issuer: s.issuer}
	var release func() error
	switch kind {
	case "NiSkinInstance":
		r.skin = newCurrentSkin(record)
		r.skin.current = life
		r.skin.source = NIFSkinInstanceRaw{RecordIndex: uint32(record), Data: -1, Partition: -1, SkeletonRoot: -1}
		release = r.skin.release
	case "NiSkinData":
		r.skinData = &currentSkinData{current: life, value: NIFSkinDataRaw{RecordIndex: uint32(record), LegacyPartition: -1}}
		release = r.skinData.release
	case "NiSkinPartition":
		r.skinPartition = &currentSkinPartition{current: life, resources: &currentSkinPartitionResources{}, value: NIFSkinPartitionRaw{RecordIndex: uint32(record)}}
		release = r.skinPartition.release
	default:
		return unsupportedCurrent("SOURCE Skin factory %s", kind)
	}
	if err := life.retain(); err != nil {
		return err
	}
	if err := life.retain(); err != nil {
		return err
	}
	return release()
}
func (s *currentSourceStream) cleanupSkinRecord(record int) error {
	r := &s.records[record]
	if r.skin != nil {
		if err := r.skin.release(); err != nil {
			return err
		}
		r.skin = nil
	}
	if r.skinData != nil {
		if err := r.skinData.release(); err != nil {
			return err
		}
		r.skinData = nil
	}
	if r.skinPartition != nil {
		if err := r.skinPartition.release(); err != nil {
			return err
		}
		r.skinPartition = nil
	}
	return nil
}

func (r *nifRecordReader) readCurrentSkinRecord(kind string) error {
	entry := &r.sourceStream.records[r.sourceRecord]
	f := nifFields{r: r}
	switch kind {
	case "NiSkinInstance":
		p := entry.skin
		if p == nil || p.current == nil {
			return errors.New("SOURCE Skin Load has no factory receiver")
		}
		if value := f.ref("skin-data"); f.err == nil {
			p.source.Data = value
		}
		if r.version >= 0x0a010065 {
			if value := f.ref("skin-partition"); f.err == nil {
				p.source.Partition = value
			}
		}
		if value := f.ref("skeleton-root"); f.err == nil {
			p.source.SkeletonRoot = value
		}
		count := f.word()
		if f.err == nil {
			p.boneRefCount, p.boneRefCountKnown = count, true
			for j := uint32(0); j < count && f.err == nil; j++ {
				ref := f.ref(fmt.Sprintf("bone[%d]", j))
				if f.err == nil {
					p.source.Bones = append(p.source.Bones, ref)
				}
			}
		}
		p.current.loaded = f.err == nil
	case "NiSkinData":
		return r.readCurrentSkinData(&f, entry.skinData)
	case "NiSkinPartition":
		p := entry.skinPartition
		if p == nil || p.current == nil {
			return errors.New("SOURCE SkinPartition Load has no factory receiver")
		}
		n := f.word()
		if f.err != nil {
			return f.err
		}
		p.blockCount, p.blockCountKnown, p.blocksAllocated = n, true, true

		for j := uint32(0); j < n && f.err == nil; j++ {
			p.value.Partitions = append(p.value.Partitions, NIFSkinPartitionBlockRaw{})
			p.blocks = append(p.blocks, currentSkinPartitionBlock{})
			p.resources.blocks = append(p.resources.blocks, nil)
			r.readCurrentSkinPartitionBlock(&f, &p.value.Partitions[len(p.value.Partitions)-1], &p.blocks[len(p.blocks)-1])
		}
		p.current.loaded = f.err == nil
	default:
		return unsupportedCurrent("SOURCE Skin reader %s", kind)
	}
	return f.err
}
func (r *nifRecordReader) readCurrentSkinPartitionBlock(f *nifFields, value *NIFSkinPartitionBlockRaw, owner *currentSkinPartitionBlock) {
	for _, field := range []*uint16{&value.NumVertices, &value.NumTriangles, &value.NumBones, &value.NumStrips, &value.BonesPerVertex} {
		v := f.half()
		if f.err != nil {
			return
		}
		*field = v
	}
	optional := func() bool {
		if r.version < 0x0a000112 {
			return true
		}
		return f.byte() != 0
	}
	words := func(count uint64, slot int) []uint16 {
		owner.buffers |= 1 << slot
		var values []uint16
		f.sourceBytes(count*2, func(raw []byte) error {
			owner.knownBytes[slot] = uint64(len(raw))
			values = make([]uint16, len(raw)/2)
			for j := range values {
				values[j] = binary.LittleEndian.Uint16(raw[j*2:])
			}
			return nil
		})
		return values
	}
	value.Bones = words(uint64(value.NumBones), 0)
	if f.err != nil {
		return
	}
	value.HasVertexMap = optional()
	if f.err != nil {
		return
	}
	if value.HasVertexMap {
		value.VertexMap = words(uint64(value.NumVertices), 2)
	}
	if f.err != nil {
		return
	}
	count := uint64(value.NumVertices) * uint64(value.BonesPerVertex)
	value.HasWeights = optional()
	if f.err != nil {
		return
	}
	if value.HasWeights {
		owner.buffers |= 1 << 1
		f.sourceBytes(count*4, func(raw []byte) error {
			owner.knownBytes[1] = uint64(len(raw))
			value.Weights = make([]float32, len(raw)/4)
			for j := range value.Weights {
				value.Weights[j] = math.Float32frombits(binary.LittleEndian.Uint32(raw[j*4:]))
			}
			return nil
		})
	}
	if f.err != nil {
		return
	}
	indices := uint64(value.NumTriangles) * 3
	if value.NumStrips != 0 {
		value.StripLengths = words(uint64(value.NumStrips), 5)
		indices = 0
		for _, n := range value.StripLengths {
			indices += uint64(n)
		}
	}
	if f.err != nil {
		return
	}
	value.HasTriangles = optional()
	if f.err != nil {
		return
	}
	if value.HasTriangles {
		owner.indices = words(indices, 4)
		if value.NumStrips == 0 {
			value.Triangles = owner.indices
		} else {
			value.Strips = make([][]uint16, len(value.StripLengths))
			at := 0
			for j, n := range value.StripLengths {
				end := min(at+int(n), len(owner.indices))
				value.Strips[j] = owner.indices[at:end]
				at = end
			}
		}
	}
	if f.err != nil {
		return
	}
	value.HasBoneIndices = f.byte() != 0
	if f.err != nil {
		return
	}
	if value.HasBoneIndices {
		owner.buffers |= 1 << 3
		f.sourceBytes(count, func(raw []byte) error {
			owner.knownBytes[3] = uint64(len(raw))
			value.BoneIndices = slices.Clone(raw)
			return nil
		})
	}
}

func (s *currentSourceStream) linkSkinRecord(i *CurrentImport, record int) error {
	r := &s.records[record]
	if r.kind == "NiBoneLODController" {

		c := r.controller
		if c == nil || c.life.kind != r.kind || c.record != record ||
			c.life.snapshot || c.life.terminal || c.life.retired || !c.loaded || !c.linked ||
			c.boneLOD == nil || c.boneLOD.state == nil ||
			c.boneLOD.loadPhase != boneLODLoadComplete || !c.boneLOD.linkStarted {
			return unsupportedCurrent("SOURCE BoneLOD owning Skin pair Link requires its completed physical controller")
		}
		if i == nil || i.rig == nil || i.rig.geometry == nil || record >= len(i.rig.geometry.Walk.Records) {
			return unsupportedCurrent("SOURCE BoneLOD Skin Link lacks its actual Load provenance")
		}
		wire := i.rig.geometry.Walk.Records[record].Animation
		if wire == nil || wire.BoneLOD == nil || c.boneLOD.state.source != wire.BoneLOD {
			return unsupportedCurrent("SOURCE BoneLOD Skin Link has another Load owner")
		}
		return nil
	}
	partition := func(record int32) (*currentSkinPartition, error) {
		if record == -1 {
			return nil, nil
		}
		if record < 0 || int(record) >= len(s.records) || s.records[record].skinPartition == nil {
			return nil, unsupportedCurrent("SOURCE Skin Partition lacks its actual table pointer")
		}
		return s.records[record].skinPartition, nil
	}
	if d := r.skinData; d != nil {
		if !d.current.loaded {
			return errors.New("SkinData Link precedes complete Load")
		}
		if s.version > 0x04000000 && s.version < 0x0a010065 {
			p, err := partition(d.value.LegacyPartition)
			if err != nil {
				return err
			}
			if err = setCurrentSkinPartition(&d.legacyPartition, &d.partitionPendingRetain, p); err != nil {
				return err
			}
		}
	}
	if p := r.skinPartition; p != nil {
		p.source = i.rig
	}
	state := r.skin
	if state == nil {
		return nil
	}
	if !state.current.loaded {
		return errors.New("Skin Link precedes complete Load")
	}
	var data *currentSkinData
	if id := state.source.Data; id != -1 {
		if id < 0 || int(id) >= len(s.records) || s.records[id].skinData == nil {
			return unsupportedCurrent("SOURCE Skin Data lacks its actual table pointer")
		}
		data = s.records[id].skinData
	}
	if err := setCurrentSkinData(&state.data, &state.dataPendingRetain, data); err != nil {
		return err
	}
	if s.version >= 0x0a010065 {
		p, err := partition(state.source.Partition)
		if err != nil {
			return err
		}
		if err = setCurrentSkinPartition(&state.partition, &state.partitionPendingRetain, p); err != nil {
			return err
		}
	}
	var err error
	state.root, err = i.skinAVReference(state.source.SkeletonRoot)
	if err != nil {
		state.linkIssue = err
		return err
	}
	state.bonesAllocated = true
	state.bones = make([]currentSkinAVRef, len(state.source.Bones))
	for j, record := range state.source.Bones {
		state.bones[j], err = i.skinAVReference(record)
		if err != nil {
			state.linkIssue = err
			return err
		}
	}
	state.linked = true
	return nil
}
func (s *currentSourceStream) postLinkSkinRecord(record int) error {
	state := s.records[record].skin
	if s.version >= 0x0a010065 || state == nil || state.data == nil {
		return nil
	}
	if err := setCurrentSkinPartition(&state.partition, &state.partitionPendingRetain, state.data.legacyPartition); err != nil {
		return err
	}

	if err := state.data.legacyPartition.release(); err != nil {
		return err
	}
	state.data.legacyPartition = nil
	return nil
}
func (s *currentSourceStream) linkGeometrySkinRecord(node *plotCurrentAV) error {
	id := recordLink(*node.record, "skin-instance")
	var skin *currentSkinState
	if id != -1 {
		if id < 0 || int(id) >= len(s.records) || s.records[id].skin == nil {
			return unsupportedCurrent("SOURCE Geometry B8 lacks its actual Skin table pointer")
		}
		skin = s.records[id].skin
	}
	return setCurrentGeometrySkin(node, skin)
}

func (i *CurrentImport) physicalSourceSkins(constructed map[int]*currentSkinState) (map[int]*currentSkinState, error) {
	states := make(map[int]*currentSkinState, len(constructed))
	i.skinRecords = make(map[int]*CurrentSkinInstance)
	for record, raw := range i.rig.geometry.Walk.Records {
		if raw.Type != "NiSkinInstance" {
			continue
		}
		state := constructed[record]
		if state == nil || state.current == nil {
			return nil, errors.New("SOURCE Skin namespace lost its factory object")
		}
		state.identity.source = i.rig
		states[record] = state
		i.skinRecords[record] = state.identity
	}
	return states, nil
}
