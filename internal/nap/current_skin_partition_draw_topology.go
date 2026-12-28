// SPDX-License-Identifier: MIT
package nap

func CurrentSkinPartitionTopology(first, reached uint16) error {
	if first > 1 || reached > 1 || reached != first {
		return &UnsupportedCurrent{Operation: "raw partition requires homogeneous triangle lists or one strip per block"}
	}
	return nil
}

func CurrentSkinPartitionDrawIndices(block NIFSkinPartitionBlockRaw) ([]int32, error) {
	if block.NumStrips == 0 {
		count := int(block.NumTriangles) * 3
		if count > len(block.Triangles) {
			return nil, &UnsupportedCurrent{Operation: "raw partition triangle pointer is short"}
		}
		indices := make([]int32, count)
		for i, point := range block.Triangles[:count] {
			if point >= block.NumVertices {
				return nil, &UnsupportedCurrent{Operation: "raw partition triangle exceeds its vertex count"}
			}
			indices[i] = int32(point)
		}
		return indices, nil
	}
	if block.NumStrips != 1 || !block.HasTriangles || len(block.StripLengths) != 1 || len(block.Strips) != 1 {
		return nil, &UnsupportedCurrent{Operation: "raw partition strip requires its actual single length and index pointer"}
	}
	strip := block.Strips[0]
	length := int(block.StripLengths[0])
	if length < 2 || len(strip) != length || length-2 != int(block.NumTriangles) {
		return nil, &UnsupportedCurrent{Operation: "raw partition strip extent/primitive count is not qualified"}
	}
	for _, point := range strip {
		if point >= block.NumVertices {
			return nil, &UnsupportedCurrent{Operation: "raw partition strip exceeds its local vertex count"}
		}
	}

	indices := make([]int32, 0, (length-2)*3)
	for i := 2; i < len(strip); i++ {
		a, b, c := strip[i-2], strip[i-1], strip[i]
		if i&1 != 0 {
			b, c = c, b
		}
		indices = append(indices, int32(a), int32(b), int32(c))
	}
	return indices, nil
}
