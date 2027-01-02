// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/silvestris"
)

type SkinCPUProjection struct {
	normalTable [256]uint32
	ready       bool
}

func NewSkinCPUProjection() *SkinCPUProjection {
	p := &SkinCPUProjection{ready: true}
	for index := range 128 {
		for half, exponent := range [...]uint32{0x3f80, 0x4000} {
			input := math.Float32frombits((uint32(index) | exponent) << 16)
			root := float32(pc24.Sqrt(float64(input)))
			p.normalTable[index+half*128] = math.Float32bits(root) & 0x7fffff
		}
	}
	return p
}

func skinCPUTransform(raw NIFTransformRaw) lsystem.DefinitionTransform {
	return lsystem.DefinitionTransform{
		Rotation:    raw.Rotation,
		Translation: [3]float32{raw.Translation.X, raw.Translation.Y, raw.Translation.Z},
		Scale:       raw.Scale,
	}
}

func skinCPUFinite(v NIFVec3) bool {
	return math.Float32bits(v.X)&0x7f800000 != 0x7f800000 &&
		math.Float32bits(v.Y)&0x7f800000 != 0x7f800000 &&
		math.Float32bits(v.Z)&0x7f800000 != 0x7f800000
}

func (p *SkinCPUProjection) deform(state *currentSkinState, data NIFTriShapeDataRaw, positions, normals []NIFVec3) error {
	return p.deformOperands(state, data, positions, normals)
}

func (p *SkinCPUProjection) deformOperands(read currentSkinCPUReadOperands, data NIFTriShapeDataRaw, positions, normals []NIFVec3) error {
	if p == nil || !p.ready || read == nil {
		return errors.New("software Skin requires its initialized projection and selected Data")
	}
	if frozen, ok := read.(*currentSkinCPUFrozenOperands); ok && frozen.projected.copyInto(data, positions, normals) {
		return p.normalize(normals)
	}
	if err := accumulateSkinCPU(read, data, positions, normals); err != nil {
		return err
	}
	return p.normalize(normals)
}

func skinCPUNormalSpace(data NIFTriShapeDataRaw) bool {
	extra := 0
	if data.HasNormals && data.DataFlags&0xf000 != 0 {
		extra = int(data.VertexCount)
	}
	return len(data.Tangents) == extra && len(data.Bitangents) == extra
}

func accumulateSkinCPU(read currentSkinCPUReadOperands, data NIFTriShapeDataRaw, positions, normals []NIFVec3) error {
	return accumulateSkinStreams(read, data, positions, normals, nil, nil)
}

func accumulateSkinStreams(read currentSkinCPUReadOperands, data NIFTriShapeDataRaw, positions, normals, binormals, tangents []NIFVec3) error {
	skin := read.skinCPUData()
	if skin == nil {
		return errors.New("software Skin requires its initialized projection and selected Data")
	}
	if !completeSkinCPUData(read) {
		return errors.New("software Skin requires matched bones and authored vertex weights")
	}
	if len(positions) != len(data.Vertices) || len(data.Vertices) != int(data.VertexCount) || !data.HasVertices {
		return unsupportedCurrent("software Skin requires its actual position source and destination")
	}
	hasNormals := len(normals) != 0
	if hasNormals && (len(normals) != len(positions) || !data.HasNormals || len(data.Normals) != len(positions)) {
		return unsupportedCurrent("software Skin requires its actual normal source and destination")
	}
	if !skinCPUNormalSpace(data) {
		return unsupportedCurrent("software Skin has inconsistent source normal-space arrays")
	}
	fullBasis := binormals != nil || tangents != nil
	if fullBasis && (!hasNormals || len(binormals) != len(positions) || len(tangents) != len(positions) || len(data.Tangents) != len(positions) || len(data.Bitangents) != len(positions)) {
		return unsupportedCurrent("software Skin requires complete NORMAL/BINORMAL/TANGENT streams")
	}
	root, err := read.skinCPURootWorld()
	if err != nil {
		return err
	}
	inverse, err := lsystem.InverseInstanceTransform(root, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}
	relative, err := lsystem.ComposeInstanceTransform(skinCPUTransform(skin.Transform), inverse, lsystem.DefinitionPrecision24)
	if err != nil {
		return err
	}

	clear(positions)
	clear(normals)
	clear(binormals)
	clear(tangents)
	optimized := !fullBasis && silvestris.X2()
	for index, bone := range skin.Bones {
		world, err := read.skinCPUBoneWorld(index)
		if err != nil {
			return err
		}
		combined, err := lsystem.ComposeInstanceTransform(relative, world, lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
		combined, err = lsystem.ComposeInstanceTransform(combined, skinCPUTransform(bone.Transform), lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
		if err := lsystem.ValidateInstanceTransform(combined); err != nil {
			return err
		}

		var scaled [9]float32
		for i, r := range combined.Rotation {
			scaled[i] = float32(pc24.Mul(float64(r), float64(combined.Scale)))
			if math.Float32bits(scaled[i])&0x7f800000 == 0x7f800000 {
				return unsupportedCurrent("software Skin scaled matrix left the finite PC24 domain")
			}
		}

		weights, err := currentSkinBoneWeights(bone)
		if err != nil {
			return fmt.Errorf("software Skin bone %d: %w", index, err)
		}
		bounded := optimized && skinBoneRange(&scaled, &combined, hasNormals)
		for _, weight := range weights {
			vertex := int(weight.Vertex)
			if vertex >= len(positions) || math.Float32bits(weight.Weight)&0x7f800000 == 0x7f800000 {
				return unsupportedCurrent("software Skin weight lies outside its finite vertex stream")
			}
			source := data.Vertices[vertex]
			if !skinCPUFinite(source) || hasNormals && !skinCPUFinite(data.Normals[vertex]) {
				return unsupportedCurrent("software Skin source lies outside its finite vertex stream")
			}
			if bounded && skinWord(weight.Weight, 20) && skinVectorRange(source) && (!hasNormals || skinVectorRange(data.Normals[vertex])) {
				positions[vertex] = skinPosition(&scaled, combined.Translation, source, weight.Weight, positions[vertex])
				if hasNormals {
					normals[vertex] = skinNormal(&combined.Rotation, data.Normals[vertex], weight.Weight, normals[vertex])
				}
				continue
			}
			v := [3]float64{float64(source.X), float64(source.Y), float64(source.Z)}
			var transformed [3]float64
			for row := range 3 {

				value := pc24.Add(pc24.Add(pc24.Mul(float64(scaled[3*row+2]), v[2]),
					pc24.Mul(float64(scaled[3*row+1]), v[1])),
					pc24.Mul(float64(scaled[3*row]), v[0]))
				value = pc24.Add(value, float64(combined.Translation[row]))

				if !hasNormals || row == 2 {
					value = float64(float32(value))
				}
				transformed[row] = value
			}
			old := positions[vertex]
			previous := [3]float32{old.X, old.Y, old.Z}
			for axis, value := range transformed {
				product := pc24.Mul(value, float64(weight.Weight))
				if hasNormals && axis == 0 {
					product = float64(float32(product))
				}
				previous[axis] = float32(pc24.Add(product, float64(previous[axis])))
			}
			positions[vertex] = NIFVec3{previous[0], previous[1], previous[2]}
			if !skinCPUFinite(positions[vertex]) {
				return unsupportedCurrent("software Skin position left the finite PC24 domain")
			}
			if fullBasis {
				if err := accumulateSkinBasis(&combined.Rotation, weight.Weight,
					[3]NIFVec3{data.Normals[vertex], data.Tangents[vertex], data.Bitangents[vertex]},
					[3]*NIFVec3{&normals[vertex], &binormals[vertex], &tangents[vertex]}); err != nil {
					return err
				}
			} else if hasNormals {
				n := data.Normals[vertex]
				normal := [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
				old := normals[vertex]
				previous = [3]float32{old.X, old.Y, old.Z}
				for row := range 3 {

					value := pc24.Add(pc24.Add(pc24.Mul(float64(combined.Rotation[3*row+1]), normal[1]),
						pc24.Mul(float64(combined.Rotation[3*row]), normal[0])),
						pc24.Mul(float64(combined.Rotation[3*row+2]), normal[2]))
					value = float64(float32(value))
					product := pc24.Mul(value, float64(weight.Weight))
					if row != 0 {
						product = float64(float32(product))
					}
					previous[row] = float32(pc24.Add(product, float64(previous[row])))
				}
				normals[vertex] = NIFVec3{previous[0], previous[1], previous[2]}
				if !skinCPUFinite(normals[vertex]) {
					return unsupportedCurrent("software Skin normal left the finite PC24 domain")
				}
			}
		}
	}
	return nil
}

func accumulateSkinBasis(rotation *[9]float32, weight float32, src [3]NIFVec3, dst [3]*NIFVec3) error {
	order := [3][3][3]int{
		{{2, 1, 0}, {1, 0, 2}, {1, 0, 2}},
		{{0, 2, 1}, {0, 2, 1}, {0, 2, 1}},
		{{2, 1, 0}, {2, 1, 0}, {2, 1, 0}},
	}
	for i, v := range src {
		if !skinCPUFinite(v) {
			return unsupportedCurrent("software Skin basis contains nonfinite source data")
		}
		input := [3]float32{v.X, v.Y, v.Z}
		out := dst[i]
		values := [3]float32{out.X, out.Y, out.Z}
		for row, indices := range order[i] {
			dot := func(axis int) float64 { return pc24.Mul(float64(rotation[row*3+axis]), float64(input[axis])) }
			rotated := float32(pc24.Add(pc24.Add(dot(indices[0]), dot(indices[1])), dot(indices[2])))
			product := pc24.Mul(float64(rotated), float64(weight))
			if row == 2 || i == 2 && row == 1 {
				product = float64(float32(product))
			}
			values[row] = float32(pc24.Add(product, float64(values[row])))
		}
		*out = NIFVec3{values[0], values[1], values[2]}
		if !skinCPUFinite(*out) {
			return unsupportedCurrent("software Skin basis left the finite PC24 domain")
		}
	}
	return nil
}

func (p *SkinCPUProjection) deformBasis(read currentSkinCPUReadOperands, data NIFTriShapeDataRaw, positions, normals, binormals, tangents []NIFVec3) error {
	if p == nil || !p.ready || read == nil {
		return errors.New("software basis requires its initialized projection and selected Data")
	}
	if err := accumulateSkinStreams(read, data, positions, normals, binormals, tangents); err != nil {
		return err
	}
	for _, stream := range [][]NIFVec3{normals, binormals, tangents} {
		if err := p.normalize(stream); err != nil {
			return err
		}
	}
	return nil
}

func (p *SkinCPUProjection) normalize(normals []NIFVec3) error {
	unrolled := len(normals) / 4 * 4
	for index, normal := range normals {
		if !skinCPUFinite(normal) {
			return unsupportedCurrent("software Skin normal input left the finite PC24 domain")
		}
		x, y, z := float64(normal.X), float64(normal.Y), float64(normal.Z)
		second, third := z, x
		if index >= unrolled {
			second, third = x, z
		}
		squared := float32(pc24.Add(pc24.Add(pc24.Mul(y, y), pc24.Mul(second, second)), pc24.Mul(third, third)))
		word := math.Float32bits(squared)

		reciprocal := float64(0)
		if word != 0 {
			exponent := int32(word>>23) - 127
			mantissa := word & 0x7fffff
			if exponent&1 != 0 {
				mantissa |= 0x800000
			}
			root := uint32((exponent>>1)+127)<<23 | p.normalTable[mantissa>>16]
			reciprocal = pc24.Div(1, float64(math.Float32frombits(root)))
		}
		normals[index] = NIFVec3{
			float32(pc24.Mul(x, reciprocal)),
			float32(pc24.Mul(y, reciprocal)),
			float32(pc24.Mul(z, reciprocal)),
		}
		if !skinCPUFinite(normals[index]) {
			return fmt.Errorf("software Skin normalized vertex %d left the finite PC24 domain", index)
		}
	}
	return nil
}

func (p *Pose) materializeSkinCPU(index int) error {
	shape := &p.Shapes[index]
	shape.Coordinates = ShapeModelLocal
	state := p.current.skins[index].state
	if state == nil {
		if len(shape.Positions) != len(shape.Data.Vertices) {
			shape.Positions = make([]NIFVec3, len(shape.Data.Vertices))
		}
		copy(shape.Positions, shape.Data.Vertices)
		if len(shape.Data.Normals) == 0 {
			shape.Normals = nil
		} else {
			if len(shape.Normals) != len(shape.Data.Normals) {
				shape.Normals = make([]NIFVec3, len(shape.Data.Normals))
			}
			copy(shape.Normals, shape.Data.Normals)
		}
		return nil
	}
	return materializeSkinCPUOperands(p.current.skinCPU, state, shape)
}

func materializeSkinCPUOperands(profile *SkinCPUProjection, read currentSkinCPUReadOperands, shape *RestShape) error {
	if shape.currentData == nil {
		return unsupportedCurrent("software Skin requires its actual CURRENT GeometryData")
	}

	data := shape.currentData.Value()
	if len(shape.Positions) != len(data.Vertices) {
		shape.Positions = make([]NIFVec3, len(data.Vertices))
	}
	shape.Normals = shape.Normals[:0]
	if data.HasNormals {
		if cap(shape.Normals) < len(data.Vertices) {
			shape.Normals = make([]NIFVec3, len(data.Vertices))
		} else {
			shape.Normals = shape.Normals[:len(data.Vertices)]
		}
	}
	return profile.deformOperands(read, data, shape.Positions, shape.Normals)
}

func currentSkinBoneWeights(bone NIFSkinBoneRaw) ([]NIFVertexWeightRaw, error) {
	count := int(bone.DeclaredWeightCount)
	if len(bone.Weights) < count {
		return nil, unsupportedCurrent("CURRENT Skin weight pointer has %d accessible entries for declared count %d", len(bone.Weights), count)
	}
	return bone.Weights[:count], nil
}

func (p *Pose) EnableCurrentSkinLighting(index int, profile *SkinCPUProjection) error {
	if p.current == nil || p.current.skinCPU != nil || p.current.rawShaderDraw ||
		profile == nil || !profile.ready || index < 0 || index >= len(p.Shapes) ||
		p.rig.skins[index] == nil || p.rig.skins[index].indexed != nil ||
		p.current.skins[index].state == nil || p.Shapes[index].CurrentGeometryData() == nil {
		return errors.New("invalid lit CURRENT software Skin receiver")
	}
	if p.current.litSkins == nil {
		p.current.litSkins = make(map[int]*SkinCPUProjection)
	}
	p.current.litSkins[index] = profile
	return nil
}
