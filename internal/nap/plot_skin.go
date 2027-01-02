package nap

import (
	"errors"
	"math"
)

type weightedVertex struct {
	bones   [4]uint16
	weights [4]float32
}

type indexedSkinPartition struct {
	source    *NIFSkinPartitionRaw
	boneCount int
	technique *CurrentShaderTechnique
}

func plotPartition(data []byte, g *Geometry, instance NIFSkinInstanceRaw, shape *RestShape) (*indexedSkinPartition, error) {
	if instance.Partition < 0 || int(instance.Partition) >= len(g.Walk.Records) {
		return nil, errors.New("named skin lacks indexed normals or partition")
	}
	raw, e := DecodeNIFSkinPartitionRaw(data, g.Header, g.Walk.Records[instance.Partition])
	if e != nil {
		return nil, e
	}
	return plotPartitionVertices(raw, len(instance.Bones), shape)
}

func plotPartitionVertices(raw NIFSkinPartitionRaw, boneCount int, shape *RestShape) (*indexedSkinPartition, error) {
	if _, _, _, err := partitionVertexWeights(raw, boneCount, shape.Data); err != nil {
		return nil, err
	}
	return &indexedSkinPartition{source: &raw, boneCount: boneCount}, nil
}

type partitionVertexKey struct {
	source  uint16
	bones   [4]uint16
	weights [4]uint32
}

func partitionVertexWeights(raw NIFSkinPartitionRaw, boneCount int, data NIFTriShapeDataRaw) ([]weightedVertex, [][]weightedVertex, bool, error) {
	n := len(data.Vertices)
	if len(data.Normals) != n && (data.HasNormals || data.Normals != nil) {
		return nil, nil, false, errors.New("named skin lacks indexed normals or partition")
	}
	if n > math.MaxUint16 {
		return nil, nil, false, unsupportedCurrent("indexed skin projection exceeds its uint16 vertex header")
	}
	out := make([]weightedVertex, n)
	seen := make([]bool, n)
	local := make([][]weightedVertex, len(raw.Partitions))
	conflict := false
	for partition, p := range raw.Partitions {
		if p.BonesPerVertex != 4 || !p.HasVertexMap || !p.HasWeights || !p.HasBoneIndices {
			return nil, nil, false, errors.New("named skin needs indexed four-weight partition")
		}
		count := int(p.NumVertices)
		weightExtent := 0
		if count != 0 {
			weightExtent = (count-1)*4 + 3
		}
		if len(p.VertexMap) < count || len(p.Weights) < weightExtent || len(p.BoneIndices) < count*4 {
			return nil, nil, false, errors.New("indexed skin has a short vertex, weight or bone-index stream")
		}
		local[partition] = make([]weightedVertex, count)
		for j := 0; j < count; j++ {
			orig := p.VertexMap[j]
			if int(orig) >= n {
				return nil, nil, false, errors.New("partition vertex outside source")
			}
			var v weightedVertex
			remaining := float32(1)
			for k := range 4 {
				index := p.BoneIndices[j*4+k]
				if int(index) >= len(p.Bones) || int(p.Bones[index]) >= boneCount {
					return nil, nil, false, errors.New("partition bone outside source palette")
				}
				v.bones[k] = p.Bones[index]
				weight := remaining
				if k < 3 {
					weight = p.Weights[j*4+k]
					remaining -= weight
				}
				v.weights[k] = weight
			}
			if seen[orig] && out[orig] != v {
				conflict = true
			}
			out[orig] = v
			seen[orig] = true
			local[partition][j] = v
		}
	}
	for _, i := range data.TriangleIndices {
		if int(i) >= n || !seen[i] {
			return nil, nil, false, errors.New("triangle outside indexed skin partition")
		}
	}
	return out, local, conflict, nil
}

func partitionDrawVertices(raw NIFSkinPartitionRaw, boneCount int, data NIFTriShapeDataRaw) ([]weightedVertex, NIFTriShapeDataRaw, error) {
	out, local, conflict, err := partitionVertexWeights(raw, boneCount, data)
	if err != nil {
		return nil, data, err
	}
	if !conflict {
		return out, data, nil
	}
	n := len(data.Vertices)
	seen := make([]bool, n)

	clear(out)
	sources := make([]uint16, n)
	for i := range sources {
		sources[i] = uint16(i)
	}
	slots := make(map[partitionVertexKey]uint16)
	var triangles []uint16
	for partition, p := range raw.Partitions {
		if err := CurrentSkinPartitionTopology(raw.Partitions[0].NumStrips, p.NumStrips); err != nil {
			return nil, data, err
		}
		indices, err := CurrentSkinPartitionDrawIndices(p)
		if err != nil {
			return nil, data, err
		}
		if p.NumVertices == 0 || len(indices) == 0 {
			return nil, data, unsupportedCurrent("indexed skin projection reached an empty partition surface")
		}
		if len(indices)/3 > math.MaxUint16-len(triangles)/3 {
			return nil, data, unsupportedCurrent("indexed skin projection exceeds its uint16 triangle header")
		}
		occurrences := make([]uint16, len(local[partition]))
		for j, v := range local[partition] {
			orig := p.VertexMap[j]
			key := partitionVertexKey{source: orig, bones: v.bones}
			for k, weight := range v.weights {
				key.weights[k] = math.Float32bits(weight)
			}
			slot, found := slots[key]
			if !found {
				if !seen[orig] {
					slot = orig
					out[slot] = v
					seen[orig] = true
				} else {
					if len(out) == math.MaxUint16 {
						return nil, data, unsupportedCurrent("indexed skin projection exceeds its uint16 vertex header")
					}
					slot = uint16(len(out))
					out = append(out, v)
					sources = append(sources, orig)
				}
				slots[key] = slot
			}
			occurrences[j] = slot
		}
		for _, localIndex := range indices {
			triangles = append(triangles, occurrences[localIndex])
		}
	}

	projected := data
	if projected.Vertices, err = partitionDrawValues(data.Vertices, sources, "position"); err != nil {
		return nil, data, err
	}
	if projected.Normals, err = partitionDrawValues(data.Normals, sources, "normal"); err != nil {
		return nil, data, err
	}
	if projected.Tangents, err = partitionDrawValues(data.Tangents, sources, "tangent"); err != nil {
		return nil, data, err
	}
	if projected.Bitangents, err = partitionDrawValues(data.Bitangents, sources, "bitangent"); err != nil {
		return nil, data, err
	}
	if projected.VertexColors, err = partitionDrawValues(data.VertexColors, sources, "color"); err != nil {
		return nil, data, err
	}
	if data.UVSets != nil {
		projected.UVSets = make([][]NIFVec2, len(data.UVSets))
		for i, uv := range data.UVSets {
			if projected.UVSets[i], err = partitionDrawValues(uv, sources, "UV"); err != nil {
				return nil, data, err
			}
		}
	}
	projected.VertexCount = uint16(len(out))
	projected.SourceStrips = nil
	projected.TriangleCount = uint16(len(triangles) / 3)
	projected.TrianglePointCount = uint32(len(triangles))
	projected.HasTriangles = true
	projected.TriangleIndices = triangles
	return out, projected, nil
}

func partitionDrawValues[T any](values []T, sources []uint16, stream string) ([]T, error) {
	if len(values) == 0 {
		return values, nil
	}
	out := make([]T, len(sources))
	for i, source := range sources {
		if int(source) >= len(values) {
			return nil, unsupportedCurrent("indexed skin projection reached a short %s stream", stream)
		}
		out[i] = values[source]
	}
	return out, nil
}

func (p *Pose) indexedPose(s *poseSkin, shape *RestShape, world affine, positions [][3]float64, indexed []weightedVertex) error {
	inverse, e := p.world[s.instance.SkeletonRoot].inverse()
	if e != nil {
		return e
	}
	relative := matrix(&s.data.Transform).compose(inverse)
	bones := p.palette[:len(s.data.Bones)]
	for i, b := range s.data.Bones {
		bones[i] = world.compose(relative.compose(p.world[s.instance.Bones[i]]).compose(matrix(&b.Transform)))
	}
	for i, v := range indexed {
		var blended affine
		for k, b := range v.bones {
			w := float64(v.weights[k])
			for j, c := range bones[b].basis {
				blended.basis[j] += w * c
			}
			for j, c := range bones[b].t {
				blended.t[j] += w * c
			}
		}
		positions[i] = blended.apply(point(shape.Data.Vertices[i]))
		blended.t = [3]float64{}

		var input NIFVec3
		if shape.Data.Normals != nil {
			input = shape.Data.Normals[i]
		}
		n := blended.apply(point(input))
		len := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		if len != 0 {
			for j := range 3 {
				n[j] /= len
			}
		}
		normal, e := vertex(n)
		if e != nil {
			return e
		}
		shape.Normals[i] = normal
	}
	return nil
}
