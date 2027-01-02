// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

func (s *currentSourceStream) extendShaderSkin(tree *CurrentTree, record int, node *plotCurrentAV) error {
	skin := node.geometry.skin
	if skin == nil || skin.partition != nil || skin.source.Partition >= 0 || skin.data == nil || !skin.data.value.HasVertexWeights {
		return nil
	}
	state, err := tree.currentShaderState(node.shader)
	if err != nil {
		return err
	}
	capacity, ok := indexedSkinCapacity(state.selection())
	if !ok {
		return nil
	}
	for i := range s.records {
		other := s.records[i].av
		if other != nil && other != node && other.geometry != nil && other.geometry.skin == skin && other.geometry.data != node.geometry.data {
			return unsupportedCurrent("cannot partition one shared Skin for different GeometryData records")
		}
	}
	if err = buildIndexedSkin(s.issuer, skin, node.geometry.data, capacity); err != nil {
		return fmt.Errorf("Bonasus extension could not derive NiSkinPartition for Geometry #%d: %w", record, err)
	}
	s.assets.extendedNAP(fmt.Sprintf("Bonasus extension built missing NiSkinPartition for %q Geometry #%d from %d authored bones (blocks=%d, shader palette=%d)", s.filename, record, skin.data.boneCount, len(skin.partition.blocks), capacity))
	return nil
}

func indexedSkinCapacity(sel CurrentShaderSelection) (uint8, bool) {
	if sel.Technique == nil || sel.Palette.Rows != 3 || sel.Declaration == nil {
		return 0, false
	}
	capacity := sel.Technique.description.bonesPerPartition
	if capacity < 4 || capacity > math.MaxUint8 {
		return 0, false
	}
	var weight, index bool
	for _, e := range sel.Declaration.elements {
		if e.Method != 0 || e.UsageIndex != 0 {
			continue
		}
		weight = weight || e.Semantic == 1 && e.Type == 2 && e.Usage == 1
		index = index || e.Semantic == 2 && e.Type == 4 && e.Usage == 2
	}
	return uint8(capacity), weight && index
}

func buildIndexedSkin(issuer *EffectIssuer, skin *currentSkinState, data *CurrentGeometryData, capacity uint8) (err error) {
	if issuer == nil || data == nil || data.value == nil || skin == nil || skin.current == nil || skin.current.issuer != issuer ||
		!skin.linked || skin.current.snapshot || skin.current.terminal || skin.partition != nil || skin.partitionPendingRetain || capacity < 4 {
		return unsupportedCurrent("indexed shader needs a live unpartitioned Skin and GeometryData")
	}
	if err = data.live(); err != nil {
		return err
	}
	if _, ok := skin.dataBoneLinks(); !ok || !skin.data.value.HasVertexWeights || skin.data.boneCount > math.MaxUint16 {
		return unsupportedCurrent("indexed shader lacks matched weighted SkinData")
	}
	for bone, row := range skin.data.value.Bones {
		if int(row.DeclaredWeightCount) != len(row.Weights) {
			return unsupportedCurrent("bone %d has an inconsistent weight count", bone)
		}
		for _, w := range row.Weights {
			if !(w.Weight >= 0 && w.Weight <= 1) {
				return unsupportedCurrent("bone %d has an invalid weight at vertex %d", bone, w.Vertex)
			}
		}
	}
	b := new(currentSkinPartitionBuild)
	if err = b.transpose(int(data.value.VertexCount), skin.data); err != nil {
		return err
	}

	for v, row := range b.influences {
		if len(row) > 4 {
			return unsupportedCurrent("vertex %d has %d influences for W4", v, len(row))
		}
		for _, w := range row {
			if !(w.weight >= 0 && w.weight <= 1) {
				return unsupportedCurrent("vertex %d has an invalid normalized weight", v)
			}
		}
	}
	for i := 0; i < int(data.value.TriangleCount); i++ {
		tri, e := b.triangle(data, i)
		if e != nil {
			return e
		}
		if currentPartitionDegenerate(tri) {
			continue
		}
		bones, e := b.triangleBones(tri)
		if e != nil {
			return e
		}
		if len(bones) > int(capacity) {
			return unsupportedCurrent("triangle %d exceeds the shader's %d bones", i, capacity)
		}
		for _, v := range tri {
			if !slices.ContainsFunc(b.influences[v], func(w currentPartitionInfluence) bool { return w.weight > 0 }) {
				return unsupportedCurrent("vertex %d has no positive bone influence", v)
			}
		}
	}
	p := &currentSkinPartition{
		current:   &currentSkinLifetime{kind: "NiSkinPartition", issuer: issuer},
		resources: &currentSkinPartitionResources{},
		value:     NIFSkinPartitionRaw{RecordIndex: math.MaxUint32},
	}
	b.partition = p
	defer func() { err = errors.Join(err, b.finishCleanup()) }()
	ok, err := b.buildTransposed(data, skin.data, capacity, 4, true)
	if err != nil {
		return err
	}
	if !ok || len(p.blocks) == 0 {
		return unsupportedCurrent("indexed shader received no drawable partition")
	}
	err = setCurrentSkinPartition(&skin.partition, &skin.partitionPendingRetain, p)
	if skin.partition == p {
		b.partition = nil
	}
	return err
}
