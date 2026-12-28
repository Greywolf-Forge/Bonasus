// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

func (r CurrentAVReference) PhysicalTriBased() (bool, error) {
	if err := r.live(); err != nil {
		return false, err
	}
	return r.node.record.Type == "NiTriShape" || r.node.record.Type == "NiTriStrips", nil
}

func (r CurrentAVReference) PhysicalSkinReference() (CurrentSkinReference, error) {
	if err := r.live(); err != nil {
		return CurrentSkinReference{}, err
	}
	if r.node.geometry == nil {
		return CurrentSkinReference{}, unsupportedCurrent("Mesh Skin read has no physical Geometry+B8")
	}
	return CurrentSkinReference{r.node.geometry.skin}, nil
}

func (r CurrentAVReference) PhysicalGeometryNormalsPresent() (bool, error) {
	data, err := meshPhysicalGeometryData(r)
	if err != nil {
		return false, err
	}
	data.lockRendererData()
	present := data.value.Normals != nil
	data.unlockRendererData()
	return present, nil
}

func meshPhysicalGeometryData(r CurrentAVReference) (*CurrentGeometryData, error) {
	data, err := r.PhysicalGeometryData()
	if err != nil {
		return nil, err
	}
	if data == nil || data.snapshot || data.current == nil || data.current.terminal || data.current.retired || !data.hasValue() {
		return nil, unsupportedCurrent("Mesh vertex has no current physical GeometryData")
	}
	return data, nil
}

func meshSkinLive(l *currentSkinLifetime) bool {
	return l != nil && !l.snapshot && !l.terminal && !l.retired && l.references != 0
}

func (r CurrentSkinPartitionReference) MeshBlockCount() (uint16, error) {
	if r.state == nil || !meshSkinLive(r.state.current) || !r.state.blockCountKnown {
		return 0, unsupportedCurrent("Mesh captured Partition has no physical count")
	}
	return uint16(r.state.blockCount), nil
}

type CurrentSkinMeshBlock struct {
	partition *currentSkinPartition
	index     int
}

func (r CurrentSkinPartitionReference) MeshBlock(index int32) (CurrentSkinMeshBlock, error) {
	b := CurrentSkinMeshBlock{r.state, int(index)}
	_, _, err := b.current()
	return b, err
}

func (b CurrentSkinMeshBlock) current() (*NIFSkinPartitionBlockRaw, *currentSkinPartitionBlock, error) {
	p := b.partition
	if p == nil || !meshSkinLive(p.current) || !p.blocksAllocated || p.blocksFreed ||
		b.index < 0 || b.index >= len(p.blocks) || b.index >= len(p.value.Partitions) {
		return nil, nil, unsupportedCurrent("Mesh captured Partition block %d is outside its physical allocation", b.index)
	}
	return &p.value.Partitions[b.index], &p.blocks[b.index], nil
}

func (b CurrentSkinMeshBlock) VertexCount() (uint16, error) {
	v, _, err := b.current()
	if err != nil {
		return 0, err
	}
	return v.NumVertices, nil
}

func meshSkinBufferRead(owner *currentSkinPartitionBlock, slot, index, width, length int, role string) error {
	if owner.buffers&(1<<slot) == 0 || owner.freed&(1<<slot) != 0 || index < 0 || index >= length ||
		uint64(index+1)*uint64(width) > owner.knownBytes[slot] {
		return unsupportedCurrent("Mesh captured Partition %s read %d is outside its physical buffer", role, index)
	}
	return nil
}

func (r CurrentSkinReference) MeshVertex(geometry CurrentAVReference, block CurrentSkinMeshBlock, vertex int32,
	origin func() ([3]float32, error)) (position, normal [3]float32, err error) {
	s := r.state
	if s == nil || !meshSkinLive(s.current) || s.dataPendingRetain {
		return position, normal, unsupportedCurrent("Mesh vertex requires its current physical Skin")
	}
	data := s.data
	root, err := s.root.world()
	if err != nil {
		return position, normal, err
	}
	inverse, err := lsystem.InverseInstanceTransform(root, lsystem.DefinitionPrecision24)
	if err != nil {
		return position, normal, err
	}
	if data == nil || !meshSkinLive(data.current) {
		return position, normal, unsupportedCurrent("Mesh vertex has no physical SkinData")
	}
	relative, err := lsystem.ComposeInstanceTransform(skinCPUTransform(data.value.Transform), inverse, lsystem.DefinitionPrecision24)
	if err != nil {
		return position, normal, err
	}
	if origin == nil {
		return position, normal, unsupportedCurrent("Mesh vertex has no process origin")
	}
	position, err = origin()
	if err != nil {
		return position, normal, err
	}
	normal = position
	for _, v := range position {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return position, normal, unsupportedCurrent("Mesh process origin left the finite PC24 domain")
		}
	}
	boneData := data.value.Bones
	geometryData, err := meshPhysicalGeometryData(geometry)
	if err != nil {
		return position, normal, err
	}
	streams := geometryData.Value()
	v, owner, err := block.current()
	if err != nil {
		return position, normal, err
	}
	at := int(vertex)
	if err = meshSkinBufferRead(owner, 2, at, 2, len(v.VertexMap), "VertexMap"); err != nil {
		return position, normal, err
	}
	mapped := int(v.VertexMap[at])
	if mapped >= len(streams.Vertices) {
		return position, normal, unsupportedCurrent("Mesh vertex position read %d is outside its physical stream", mapped)
	}
	point := streams.Vertices[mapped]
	sourceNormal := NIFVec3{X: 1}
	if streams.Normals != nil {
		if mapped >= len(streams.Normals) {
			return position, normal, unsupportedCurrent("Mesh vertex normal read %d is outside its physical stream", mapped)
		}
		sourceNormal = streams.Normals[mapped]
	}
	if !skinCPUFinite(point) || !skinCPUFinite(sourceNormal) {
		return position, normal, unsupportedCurrent("Mesh vertex input left the finite PC24 domain")
	}
	points := [3]float64{float64(point.X), float64(point.Y), float64(point.Z)}
	normals := [3]float64{float64(sourceNormal.X), float64(sourceNormal.Y), float64(sourceNormal.Z)}
	influences := int(v.BonesPerVertex)
	for i := 0; i < influences; i++ {
		paletteIndex := i
		if owner.buffers&(1<<3) != 0 {
			index := at*influences + i
			if err = meshSkinBufferRead(owner, 3, index, 1, len(v.BoneIndices), "BoneIndices"); err != nil {
				return position, normal, err
			}
			paletteIndex = int(v.BoneIndices[index])
		}
		if err = meshSkinBufferRead(owner, 0, paletteIndex, 2, len(v.Bones), "Bones"); err != nil {
			return position, normal, err
		}
		bone := int(v.Bones[paletteIndex])
		if !s.bonesAllocated || s.bonesFreed || bone >= len(s.bones) {
			return position, normal, unsupportedCurrent("Mesh current Skin bone World read %d is outside its physical array", bone)
		}
		world, err := s.bones[bone].world()
		if err != nil {
			return position, normal, err
		}
		combined, err := lsystem.ComposeInstanceTransform(relative, world, lsystem.DefinitionPrecision24)
		if err != nil {
			return position, normal, err
		}
		if !data.bonesAllocated || data.bonesFreed || bone >= len(boneData) {
			return position, normal, unsupportedCurrent("Mesh current SkinData bind read %d is outside its physical array", bone)
		}
		bind := skinCPUTransform(boneData[bone].Transform)
		combined, err = lsystem.ComposeInstanceTransform(combined, bind, lsystem.DefinitionPrecision24)
		if err != nil {
			return position, normal, err
		}
		var scaled [9]float32
		for j, value := range combined.Rotation {
			scaled[j] = float32(pc24.Mul(float64(value), float64(combined.Scale)))
		}

		weightIndex := at*4 + i
		if err = meshSkinBufferRead(owner, 1, weightIndex, 4, len(v.Weights), "Weights"); err != nil {
			return position, normal, err
		}
		weight := float64(v.Weights[weightIndex])
		if math.IsNaN(weight) || math.IsInf(weight, 0) {
			return position, normal, unsupportedCurrent("Mesh Partition weight left the finite PC24 domain")
		}
		for axis := range 3 {
			p := pc24.Add(pc24.Add(pc24.Mul(float64(scaled[3*axis+2]), points[2]), pc24.Mul(float64(scaled[3*axis+1]), points[1])), pc24.Mul(float64(scaled[3*axis]), points[0]))
			p = pc24.Add(p, float64(combined.Translation[axis]))
			if axis == 2 {
				p = float64(float32(p))
			}
			weighted := pc24.Mul(p, weight)
			if axis == 0 {
				weighted = float64(float32(weighted))
			}
			position[axis] = float32(pc24.Add(weighted, float64(position[axis])))
			n := pc24.Add(pc24.Add(pc24.Mul(float64(combined.Rotation[3*axis+2]), normals[2]), pc24.Mul(float64(combined.Rotation[3*axis+1]), normals[1])), pc24.Mul(float64(combined.Rotation[3*axis]), normals[0]))
			weightedNormal := pc24.Mul(float64(float32(n)), weight)
			if axis != 0 {
				weightedNormal = float64(float32(weightedNormal))
			}
			normal[axis] = float32(pc24.Add(weightedNormal, float64(normal[axis])))
		}
	}

	x, y, z := float64(normal[0]), float64(normal[1]), float64(normal[2])
	length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(z, z), pc24.Mul(y, y)), pc24.Mul(x, x)))
	if length > float64(math.Float32frombits(0x358637bd)) {
		reciprocal := pc24.Div(1, length)
		for axis := range normal {
			normal[axis] = float32(pc24.Mul(float64(normal[axis]), reciprocal))
		}
	} else {
		normal = [3]float32{}
	}
	for axis := range position {
		if math.IsInf(float64(position[axis]), 0) || math.IsNaN(float64(position[axis])) || math.IsInf(float64(normal[axis]), 0) || math.IsNaN(float64(normal[axis])) {
			return position, normal, unsupportedCurrent("Mesh vertex output left the finite PC24 domain")
		}
	}
	return position, normal, nil
}
