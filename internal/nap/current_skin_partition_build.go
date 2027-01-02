// SPDX-License-Identifier: MIT
package nap

import (
	"math"
	"slices"

	"bonasusx5/internal/pc24"
)

type currentPartitionInfluence struct {
	bone   uint32
	weight float32
}
type currentPartitionPalette struct{ bones []uint32 }

type currentSkinPartitionBuild struct {
	partition         *currentSkinPartition
	influences        [][]currentPartitionInfluence
	sorted, inverse   []uint16
	triangleReduction *currentPartitionTriangleReduction
	palettes          []*currentPartitionPalette
	assignments       []int32
	localValues       []NIFSkinPartitionBlockRaw
	localBlocks       []currentSkinPartitionBlock
	localResources    []GeometryResident
	localAllocated    bool
	localFreed        bool

	sparseInverse      []uint32
	sparseInverseKnown []bool
	sparseRowWeights   []float32
	sparseRowIndices   []uint8
}

func (b *currentSkinPartitionBuild) freeTemporaries() {
	b.freeReductionTemporaries()
	b.freeTransposedInfluences()
	b.palettes, b.assignments = nil, nil
}
func (b *currentSkinPartitionBuild) finishCleanup() error {
	b.freeSparseTemporaries()
	if b.localAllocated && !b.localFreed {
		for j := len(b.localBlocks) - 1; j >= 0; j-- {
			b.localBlocks[j].freed = 0x3f
		}
		b.localFreed = true
	}
	b.freeTemporaries()
	if b.partition != nil {
		if err := startRawSkinTerminal(b.partition.current, "NiSkinPartition"); err != nil {
			return err
		}
		if err := b.partition.release(); err != nil {
			return err
		}
		b.partition = nil
	}
	return nil
}

func (b *currentSkinPartitionBuild) transpose(vertexCount int, data *currentSkinData) error {
	b.influences = make([][]currentPartitionInfluence, vertexCount)
	if data == nil || !data.boneCountKnown {
		return unsupportedCurrent("Partition transpose cannot read SkinData+40")
	}
	for bone := uint32(0); bone < data.boneCount; bone++ {
		if data.bonesFreed || int(bone) >= len(data.value.Bones) {
			return unsupportedCurrent("Partition transpose reached missing SkinData bone %d", bone)
		}
		row := &data.value.Bones[bone]
		for index := 0; index < int(row.DeclaredWeightCount); index++ {
			if data.weightsFreed || index >= len(row.Weights) {
				return unsupportedCurrent("Partition transpose reached missing weight %d:%d", bone, index)
			}
			weight := row.Weights[index]
			if int(weight.Vertex) >= len(b.influences) {
				return unsupportedCurrent("Partition transpose reached vertex %d outside GeometryData", weight.Vertex)
			}
			b.influences[weight.Vertex] = append(b.influences[weight.Vertex], currentPartitionInfluence{bone, weight.Weight})
		}
	}
	for _, values := range b.influences {
		currentNormalizePartitionInfluences(values)
	}
	return nil
}

func currentNormalizePartitionInfluences(values []currentPartitionInfluence) {
	sum := float64(0)
	for _, v := range values {
		sum = currentX87Add(sum, float64(v.weight))
	}
	inverse := float32(pc24.X87Div(1, sum))
	for j := range values {
		values[j].weight = float32(currentX87Mul(float64(inverse), float64(values[j].weight)))
	}
}

func currentPartitionContains(a, subset []uint32) bool {
	i := 0
	for _, v := range subset {
		for i < len(a) && a[i] < v {
			i++
		}
		if i == len(a) || a[i] != v {
			return false
		}
	}
	return true
}
func currentPartitionUnion(a, c []uint32) []uint32 {
	out := append(slices.Clone(a), c...)
	slices.Sort(out)
	return slices.Compact(out)
}

func (b *currentSkinPartitionBuild) triangle(data *CurrentGeometryData, index int) ([3]uint16, error) {
	var out [3]uint16
	v := data.value

	if data.current != nil && data.current.kind == "NiTriStripsData" {
		err := data.TriStripsTriangle(uint32(index), &out)
		return out, err
	}
	at := index * 3
	if at+3 > len(v.TriangleIndices) {
		return out, unsupportedCurrent("Partition builder reached missing triangle %d", index)
	}
	copy(out[:], v.TriangleIndices[at:at+3])
	return out, nil
}
func (b *currentSkinPartitionBuild) triangleBones(triangle [3]uint16) ([]uint32, error) {
	var bones []uint32
	for _, vertex := range triangle {
		if int(vertex) >= len(b.influences) {
			return nil, unsupportedCurrent("Partition triangle reached vertex %d outside GeometryData", vertex)
		}
		for _, influence := range b.influences[vertex] {
			bones = append(bones, influence.bone)
		}
	}
	slices.Sort(bones)
	return slices.Compact(bones), nil
}

func currentPartitionWordBones(bones []uint32) []uint32 {
	for j := range bones {
		bones[j] = uint32(uint16(bones[j]))
	}
	slices.Sort(bones)
	return slices.Compact(bones)
}

func currentPartitionDegenerate(t [3]uint16) bool {
	return t[0] == t[1] || t[1] == t[2] || t[2] == t[0]
}
func (b *currentSkinPartitionBuild) removePalette(index int) {
	last := len(b.palettes) - 1
	b.palettes[index] = b.palettes[last]
	b.palettes[last] = nil
	b.palettes = b.palettes[:last]
}

func (b *currentSkinPartitionBuild) makePalettes(data *CurrentGeometryData, maxBones uint8) error {
	for index := 0; index < int(data.value.TriangleCount); index++ {
		triangle, err := b.triangle(data, index)
		if err != nil {
			return err
		}
		if currentPartitionDegenerate(triangle) {
			continue
		}
		bones, err := b.triangleBones(triangle)
		if err != nil {
			return err
		}
		bones = currentPartitionWordBones(bones)
		contained := false
		for i := 0; i < len(b.palettes); {
			if currentPartitionContains(b.palettes[i].bones, bones) {
				contained = true
				break
			}
			if currentPartitionContains(bones, b.palettes[i].bones) {
				b.removePalette(i)
				continue
			}
			i++
		}
		if !contained {
			b.palettes = append(b.palettes, &currentPartitionPalette{bones: bones})
		}
	}
	for {
		best, left, right := -1, -1, -1
		var merged []uint32
		for i, a := range b.palettes {
			for j := i + 1; j < len(b.palettes); j++ {
				c := b.palettes[j]
				union := currentPartitionUnion(a.bones, c.bones)
				if len(union) <= int(maxBones) {
					score := len(a.bones) + len(c.bones) - len(union)
					if score > best {
						best, left, right, merged = score, i, j, union
					}
				}
			}
		}
		if best < 0 {
			return nil
		}
		keep := b.palettes[left]
		keep.bones = merged
		b.removePalette(right)
		for i := 0; i < len(b.palettes); {
			c := b.palettes[i]
			if c != keep && currentPartitionContains(keep.bones, c.bones) {
				b.removePalette(i)
				continue
			}
			i++
		}
	}
}

func (b *currentSkinPartitionBuild) assignPalettes(data *CurrentGeometryData) error {
	b.assignments = make([]int32, int(data.value.TriangleCount))
	used := make([]bool, len(b.palettes))
	for index := range b.assignments {
		triangle, err := b.triangle(data, index)
		if err != nil {
			return err
		}
		b.assignments[index] = -1
		if currentPartitionDegenerate(triangle) {
			continue
		}
		bones, err := b.triangleBones(triangle)
		if err != nil {
			return err
		}
		bones = currentPartitionWordBones(bones)
		found := -1
		for _, active := range []bool{true, false} {
			for i, palette := range b.palettes {
				if used[i] == active && currentPartitionContains(palette.bones, bones) {
					found = i
					break
				}
			}
			if found >= 0 {
				break
			}
		}
		if found < 0 {
			return unsupportedCurrent("Partition triangle %d has no reached palette", index)
		}
		b.assignments[index], used[found] = int32(found), true
	}
	for index := 0; index < len(b.palettes); {
		if used[index] {
			index++
			continue
		}
		last := len(b.palettes) - 1
		b.removePalette(index)
		for j, assignment := range b.assignments {
			if assignment == int32(last) {
				b.assignments[j] = int32(index)
			}
		}
	}
	b.partition.blockCount, b.partition.blockCountKnown = uint32(len(b.palettes)), true
	return nil
}

func (b *currentSkinPartitionBuild) build(data *CurrentGeometryData, skin *currentSkinData, maxBones, maxWeights uint8, boneIndices bool) (bool, error) {
	if data == nil {
		return false, unsupportedCurrent("Partition builder has NULL Geometry+B4")
	}
	if err := data.live(); err != nil {
		return false, err
	}
	if err := b.transpose(int(data.value.VertexCount), skin); err != nil {
		return false, err
	}
	return b.buildTransposed(data, skin, maxBones, maxWeights, boneIndices)
}

func (b *currentSkinPartitionBuild) buildTransposed(data *CurrentGeometryData, skin *currentSkinData, maxBones, maxWeights uint8, boneIndices bool) (bool, error) {
	b.triangleReduction = newCurrentPartitionTriangleReduction()
	var err error
	b.sorted, b.inverse, err = currentPartitionVertexMaps(data)
	if err != nil {
		return false, err
	}
	ok, err := b.reduceTriangleInfluences(data, maxBones)
	if err != nil {
		return false, err
	}
	if !ok {
		b.freeReductionTemporaries()
		b.freeTransposedInfluences()
		return false, nil
	}
	b.reduceVertexInfluences(maxWeights)

	b.freeReductionTemporaries()
	if err = b.makePalettes(data, maxBones); err != nil {
		return false, err
	}
	if err = b.assignPalettes(data); err != nil {
		return false, err
	}
	n := len(b.palettes)
	b.localValues = make([]NIFSkinPartitionBlockRaw, n)
	b.localBlocks = make([]currentSkinPartitionBlock, n)
	b.localResources = make([]GeometryResident, n)
	b.localAllocated = true
	for index, palette := range b.palettes {
		if err := b.denseBlock(index, palette.bones, data, maxWeights, boneIndices, maxBones != maxWeights, skin); err != nil {
			return false, err
		}
	}

	p := b.partition
	p.value.Partitions, p.blocks, p.resources.blocks = b.localValues, b.localBlocks, b.localResources
	p.blocksAllocated = true
	b.localValues, b.localBlocks, b.localResources = nil, nil, nil
	b.localAllocated = false
	return true, nil
}

func (b *currentSkinPartitionBuild) denseBlock(index int, palette []uint32, data *CurrentGeometryData, maxWeights uint8, boneIndices, sparse bool, skin *currentSkinData) error {
	var selected []int
	for triangle, assignment := range b.assignments {
		if assignment == int32(index) {
			selected = append(selected, triangle)
		}
	}

	if skin == nil || !skin.boneCountKnown {
		return unsupportedCurrent("Partition block caller cannot read SkinData+40")
	}
	boneCount := skin.boneCount
	value, owner := &b.localValues[index], &b.localBlocks[index]
	width := max(len(palette), int(maxWeights))
	value.NumBones, value.NumTriangles = uint16(width), uint16(len(selected))
	value.Bones = make([]uint16, width)
	owner.buffers |= 1
	owner.knownBytes[0] = uint64(width) * 2
	for column, bone := range palette {
		value.Bones[column] = uint16(bone)
	}

	forward := make([]uint16, int(data.value.VertexCount))
	for j := range forward {
		forward[j] = 0xffff
	}
	vertexCount := 0
	for _, index := range selected {
		triangle, err := b.triangle(data, index)
		if err != nil {
			return err
		}
		for _, vertex := range triangle {
			if int(vertex) >= len(forward) {
				return unsupportedCurrent("Partition vertex map reached index outside GeometryData")
			}
			if forward[vertex] == 0xffff {
				forward[vertex] = uint16(vertexCount)
				vertexCount++
			}
		}
	}
	value.NumVertices = uint16(vertexCount)
	value.VertexMap, value.HasVertexMap = make([]uint16, vertexCount), true
	owner.buffers |= 1 << 2
	owner.knownBytes[2] = uint64(vertexCount) * 2
	for original, local := range forward {
		if local != 0xffff {
			value.VertexMap[local] = uint16(original)
		}
	}
	owner.indices = make([]uint16, len(selected)*3)
	owner.buffers |= 1 << 4
	owner.knownBytes[4] = uint64(len(owner.indices)) * 2
	value.Triangles, value.HasTriangles = owner.indices, true
	for j, index := range selected {
		triangle, err := b.triangle(data, index)
		if err != nil {
			return err
		}
		for corner, vertex := range triangle {
			value.Triangles[j*3+corner] = forward[vertex]
		}
	}
	forward = nil
	if sparse {
		return b.sparseBlock(value, owner, len(palette), boneCount, maxWeights)
	}
	value.BonesPerVertex = value.NumBones
	value.Weights, value.HasWeights = make([]float32, vertexCount*width), true
	owner.buffers |= 1 << 1
	owner.knownBytes[1] = uint64(len(value.Weights)) * 4
	for local, original := range value.VertexMap {
		for column, bone := range palette {
			for _, influence := range b.influences[original] {
				if influence.bone == bone {
					value.Weights[local*width+column] = influence.weight
					break
				}
			}
		}
	}
	if boneIndices {
		value.BoneIndices, value.HasBoneIndices = make([]uint8, vertexCount*width), true
		owner.buffers |= 1 << 3
		owner.knownBytes[3] = uint64(len(value.BoneIndices))
		for vertex := 0; vertex < vertexCount; vertex++ {
			for column := 0; column < width; column++ {
				value.BoneIndices[vertex*width+column] = uint8(column)
			}
		}
	}
	return nil
}

func (b *currentSkinPartitionBuild) sparseBlock(value *NIFSkinPartitionBlockRaw, owner *currentSkinPartitionBlock, paletteCount int, boneCount uint32, maxWeights uint8) error {
	value.BonesPerVertex = uint16(maxWeights)
	width := int(value.BonesPerVertex)
	cells := int(value.NumVertices) * width
	value.Weights, value.HasWeights = make([]float32, cells), true
	owner.buffers |= 1 << 1
	owner.knownBytes[1] = uint64(cells) * 4
	value.BoneIndices, value.HasBoneIndices = make([]uint8, cells), true
	owner.buffers |= 1 << 3
	owner.knownBytes[3] = uint64(cells)

	if uint64(boneCount)*4 > math.MaxUint32 {
		return unsupportedCurrent("Partition sparse inverse allocation wraps DWORD size")
	}
	b.sparseInverse = make([]uint32, int(boneCount))
	b.sparseInverseKnown = make([]bool, int(boneCount))
	for column := 0; column < paletteCount; column++ {
		if column >= len(value.Bones) {
			return unsupportedCurrent("Partition sparse palette read %d is outside Bones", column)
		}
		bone := int(value.Bones[column])
		if bone >= len(b.sparseInverse) {
			return unsupportedCurrent("Partition sparse inverse write for bone %d is outside allocation", bone)
		}
		b.sparseInverse[bone], b.sparseInverseKnown[bone] = uint32(column), true
	}
	b.sparseRowWeights = make([]float32, width)
	b.sparseRowIndices = make([]uint8, width)
	for local := 0; local < int(value.NumVertices); local++ {
		if local >= len(value.VertexMap) {
			return unsupportedCurrent("Partition sparse VertexMap read %d is outside allocation", local)
		}
		original := int(value.VertexMap[local])
		if original >= len(b.influences) {
			return unsupportedCurrent("Partition sparse influence list %d is absent", original)
		}
		values := b.influences[original]
		for lane, influence := range values {
			if lane >= len(b.sparseRowWeights) {
				return unsupportedCurrent("Partition sparse row weight store %d exceeds BonesPerVertex", lane)
			}
			b.sparseRowWeights[lane] = influence.weight
			if uint64(influence.bone) >= uint64(len(b.sparseInverse)) {
				return unsupportedCurrent("Partition sparse inverse lookup for DWORD bone %d is outside allocation", influence.bone)
			}
			if !b.sparseInverseKnown[influence.bone] {
				return unsupportedCurrent("Partition sparse inverse lookup reached unwritten bone %d", influence.bone)
			}
			b.sparseRowIndices[lane] = uint8(b.sparseInverse[influence.bone])
		}
		for lane := len(values); lane < width; lane++ {
			b.sparseRowWeights[lane], b.sparseRowIndices[lane] = 0, 0
		}
		for lane := 0; lane < width; lane++ {
			best := 0
			for scan := 1; scan < width; scan++ {
				if b.sparseRowWeights[best] < b.sparseRowWeights[scan] {
					best = scan
				}
			}
			value.Weights[local*width+lane] = b.sparseRowWeights[best]
			value.BoneIndices[local*width+lane] = b.sparseRowIndices[best]
			b.sparseRowWeights[best] = math.Float32frombits(0xff7fffff)
		}
	}
	b.freeSparseTemporaries()
	return nil
}

func (b *currentSkinPartitionBuild) freeSparseTemporaries() {
	b.sparseRowWeights = nil
	b.sparseRowIndices = nil
	b.sparseInverse, b.sparseInverseKnown = nil, nil
}
