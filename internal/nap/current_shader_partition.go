// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"
)

func (d *CurrentShaderDeclaration) PackSkinPartition(data *CurrentGeometryData, block NIFSkinPartitionBlockRaw) ([]byte, uint32, error) {
	if d == nil || data == nil || data.value == nil {
		return nil, 0, errors.New("raw Skin stream lacks its actual declaration or GeometryData")
	}
	_, stride, err := d.Layout()
	if err != nil {
		return nil, stride, err
	}
	if stride == 0 {
		return nil, stride, unsupportedCurrent("raw Skin stream has no reached declaration elements")
	}

	length := uint64(stride) * uint64(block.NumVertices)
	if stride > uint32(^uint16(0)) || length > uint64(int(^uint(0)>>1)) {
		return nil, stride, unsupportedCurrent("raw Skin stream exceeds its declaration/allocation ABI")
	}
	out := make([]byte, int(length))
	geometry := data.Value()

	nullNormal := data.projection != nil && !data.projection.HasNormals && data.projection.Normals == nil &&
		!geometry.HasNormals && geometry.Normals == nil
	at := uint32(0)
	for _, element := range d.elements {
		if element.Semantic == ^uint32(0) || element.Type == 17 {
			continue
		}
		var size uint32
		switch {
		case element.Semantic == 0 && element.Type == 2 && element.Usage == 0 && element.UsageIndex == 0,
			element.Semantic == 3 && element.Type == 2 && element.Usage == 3 && element.UsageIndex == 0,
			element.Semantic == 13 && element.Type == 2 && element.Usage == 6 && element.UsageIndex == 0,
			element.Semantic == 14 && element.Type == 2 && element.Usage == 7 && element.UsageIndex == 0:
			size = 12
		case element.Semantic >= 5 && element.Semantic <= 12 && element.Type == 1 && element.Usage == 5 && element.UsageIndex == element.Semantic-5:
			size = 8
		case element.Semantic == 1 && element.Type == 2 && element.Usage == 1 && element.UsageIndex == 0:
			size = 12
		case element.Semantic == 2 && element.Type == 4 && element.Usage == 2 && element.UsageIndex == 0:
			size = 4
		default:
			return out, stride, unsupportedCurrent("raw Skin stream requires semantic/type/usage %d/%d/%d:%d", element.Semantic, element.Type, element.Usage, element.UsageIndex)
		}
		if element.Method != 0 || at+size > stride {
			return out, stride, unsupportedCurrent("raw Skin stream requires its actual declaration method/offset")
		}
		for vertex := 0; vertex < int(block.NumVertices); vertex++ {
			dst := out[uint32(vertex)*stride+at : uint32(vertex)*stride+at+size]
			if element.Semantic == 1 || element.Semantic == 2 {
				if block.BonesPerVertex != 4 {
					return out, stride, unsupportedCurrent("raw Skin stream requires the reached %d-weight converter", block.BonesPerVertex)
				}
				start := vertex * 4
				if element.Semantic == 1 {
					if !block.HasWeights && block.Weights == nil {
						continue
					}
					if start+3 > len(block.Weights) {
						return out, stride, unsupportedCurrent("raw Skin W4 pointer is short at vertex %d", vertex)
					}
					for component := 0; component < 3; component++ {
						binary.LittleEndian.PutUint32(dst[4*component:], math.Float32bits(block.Weights[start+component]))
					}
				} else {
					if !block.HasBoneIndices && block.BoneIndices == nil {

						binary.LittleEndian.PutUint32(dst, ^uint32(0))
						continue
					}
					if start+4 > len(block.BoneIndices) {
						return out, stride, unsupportedCurrent("raw Skin index pointer is short at vertex %d", vertex)
					}
					copy(dst, block.BoneIndices[start:start+4])
				}
				continue
			}
			if vertex >= len(block.VertexMap) {
				return out, stride, unsupportedCurrent("raw Skin vertex-map pointer is short at vertex %d", vertex)
			}
			source := int(block.VertexMap[vertex])
			if source >= int(geometry.VertexCount) {
				return out, stride, unsupportedCurrent("raw Skin vertex-map index %d exceeds current GeometryData count", source)
			}

			released := data.releasedInputs&(1<<element.Semantic) != 0
			if element.Semantic >= 5 && element.Semantic <= 12 {
				uv := int(element.UsageIndex)
				if released && geometry.UVSets == nil {
					continue
				}
				if uv >= len(geometry.UVSets) || source >= len(geometry.UVSets[uv]) {
					return out, stride, unsupportedCurrent("raw Skin UV%d pointer is short at source vertex %d", uv, source)
				}
				value := geometry.UVSets[uv][source]
				binary.LittleEndian.PutUint32(dst, math.Float32bits(value.X))
				binary.LittleEndian.PutUint32(dst[4:], math.Float32bits(value.Y))
				continue
			}
			values := geometry.Vertices
			switch element.Semantic {
			case 3:
				if nullNormal {
					continue
				}
				values = geometry.Normals
			case 13, 14:

				if geometry.DataFlags&0xf000 == 0 || !geometry.HasNormals || !skinCPUNormalSpace(geometry) {
					return out, stride, unsupportedCurrent("raw Skin requires a complete three-stream normal basis")
				}
				values = geometry.Tangents
				if element.Semantic == 13 {
					values = geometry.Bitangents
				}
			}
			if released && values == nil {
				continue
			}
			if source >= len(values) {
				return out, stride, unsupportedCurrent("raw Skin semantic %d pointer is short at source vertex %d", element.Semantic, source)
			}
			value := values[source]
			binary.LittleEndian.PutUint32(dst, math.Float32bits(value.X))
			binary.LittleEndian.PutUint32(dst[4:], math.Float32bits(value.Y))
			binary.LittleEndian.PutUint32(dst[8:], math.Float32bits(value.Z))
		}
		at += size
	}
	return out, stride, nil
}
