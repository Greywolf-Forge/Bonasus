// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"

	"bonasusx5/internal/pc24"
)

func currentNormalizeNormalArray(normals []NIFVec3, table *[256]uint32) error {
	return currentNormalizeNormalArrayWith(normals, currentMorphTableNormalizer(table))
}
func currentNormalizeNormalArrayWith(normals []NIFVec3, normalize currentMorphNormalizer) error {
	unrolled := len(normals) &^ 3
	for i, value := range normals {
		v := [3]float32{value.X, value.Y, value.Z}
		x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
		var squared float32
		if i < unrolled {
			squared = float32(pc24.Add(pc24.Add(pc24.Mul(y, y), pc24.Mul(z, z)), pc24.Mul(x, x)))
		} else {
			squared = float32(pc24.Add(pc24.Add(pc24.Mul(y, y), pc24.Mul(x, x)), pc24.Mul(z, z)))
		}
		var err error
		v, err = normalize(v, squared)
		if err != nil {
			return fmt.Errorf("normal vertex %d: %w", i, err)
		}
		normals[i] = NIFVec3{v[0], v[1], v[2]}
	}
	return nil
}

func currentMorphFaceNormalWith(a, b, c NIFVec3, normalize currentMorphNormalizer) ([3]float32, error) {
	first := [3]float64{pc24.Sub(float64(b.X), float64(a.X)), pc24.Sub(float64(b.Y), float64(a.Y)), pc24.Sub(float64(b.Z), float64(a.Z))}
	second := [3]float64{float64(float32(pc24.Sub(float64(c.X), float64(b.X)))), float64(float32(pc24.Sub(float64(c.Y), float64(b.Y)))), pc24.Sub(float64(c.Z), float64(b.Z))}
	normal := [3]float32{
		float32(pc24.Sub(pc24.Mul(first[1], second[2]), pc24.Mul(first[2], second[1]))),
		float32(pc24.Sub(pc24.Mul(first[2], second[0]), pc24.Mul(first[0], second[2]))),
		float32(pc24.Sub(pc24.Mul(first[0], second[1]), pc24.Mul(first[1], second[0]))),
	}
	x, y, z := float64(normal[0]), float64(normal[1]), float64(normal[2])
	squared := float32(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z)))
	return normalize(normal, squared)
}

func currentMorphNormalBuffer(data NIFTriShapeDataRaw, normalSpace []NIFVec3, table *[256]uint32) error {
	count := int(data.VertexCount)
	spaceCount := count
	if data.DataFlags&0xf000 != 0 {
		spaceCount *= 3
	}
	if len(normalSpace) < spaceCount {
		return unsupportedCurrent("physical normal space is shorter than its source clear range")
	}
	clear(normalSpace[:spaceCount])
	return currentMorphNormalsAfterClear(data, normalSpace[:count], table)
}

func currentMorphNormalsAfterClear(data NIFTriShapeDataRaw, normals []NIFVec3, table *[256]uint32) error {
	return currentMorphNormalsAfterClearWith(data, normals, currentMorphTableNormalizer(table))
}
func currentMorphNormalsAfterClearWith(data NIFTriShapeDataRaw, normals []NIFVec3, normalize currentMorphNormalizer) error {
	count := int(data.VertexCount)
	add := func(index uint16, normal [3]float32) error {
		if int(index) >= len(normals) {
			return unsupportedCurrent("normal accumulation index %d exceeds physical vertex count %d", index, count)
		}
		n := &normals[index]
		n.X = float32(pc24.Add(float64(normal[0]), float64(n.X)))
		n.Y = float32(pc24.Add(float64(normal[1]), float64(n.Y)))
		n.Z = float32(pc24.Add(float64(normal[2]), float64(n.Z)))
		return nil
	}
	face := func(indices [3]uint16, groups bool) error {
		for _, i := range indices {
			if int(i) >= len(data.Vertices) {
				return unsupportedCurrent("face position index %d exceeds physical vertices", i)
			}
		}
		normal, err := currentMorphFaceNormalWith(data.Vertices[indices[0]], data.Vertices[indices[1]], data.Vertices[indices[2]], normalize)
		if err != nil {
			return err
		}
		for _, i := range indices {
			if err = add(i, normal); err != nil {
				return err
			}
		}
		if groups && data.MatchGroups != nil && len(data.MatchGroups) == count {
			for _, i := range indices {
				if int(i) >= len(data.MatchGroups) {
					return unsupportedCurrent("face match-group index %d exceeds physical table", i)
				}
				group := data.MatchGroups[i]
				for j := len(group) - 1; j >= 0; j-- {
					if err = add(group[j], normal); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if topology := data.SourceStrips; topology != nil {
		for i, length := range topology.Lengths {
			if length <= 2 {
				continue
			}
			if i >= len(topology.Strips) {
				return unsupportedCurrent("normal strip %d has no physical index range", i)
			}
			points := topology.Strips[i]
			for j := 2; j < int(length); j++ {
				if j >= len(points) {
					return unsupportedCurrent("normal strip %d index %d exceeds physical range", i, j)
				}
				indices := [3]uint16{points[j-2], points[j-1], points[j]}
				if j&1 != 0 {
					indices[1], indices[2] = indices[2], indices[1]
				}
				if indices[0] == indices[1] || indices[1] == indices[2] || indices[2] == indices[0] {
					continue
				}
				if err := face(indices, false); err != nil {
					return err
				}
			}
		}
	} else {
		for i := 0; i < int(data.TriangleCount); i++ {
			p := i * 3
			if p+3 > len(data.TriangleIndices) {
				return unsupportedCurrent("normal triangle %d has no physical index triple", i)
			}
			if err := face([3]uint16{data.TriangleIndices[p], data.TriangleIndices[p+1], data.TriangleIndices[p+2]}, true); err != nil {
				return err
			}
		}
	}
	return currentNormalizeNormalArrayWith(normals, normalize)
}

func updateCurrentMorphNormals(owner *CurrentGeometryData, table *[256]uint32) error {
	if owner == nil || owner.value == nil {
		return fmt.Errorf("normal update lacks physical GeometryData")
	}
	data := owner.Value()
	if err := owner.writeNormalSpace(func(normals []NIFVec3) error { return currentMorphNormalsAfterClear(data, normals, table) }); err != nil {
		return err
	}
	owner.orConsistency(2)
	return nil
}

func updateCurrentMorphNormalsVisit(owner *CurrentGeometryData, visit CurrentNormalTableVisitor) error {
	if owner == nil || owner.value == nil {
		return fmt.Errorf("normal update lacks physical GeometryData")
	}
	data := owner.Value()
	normalize := currentMorphVisitedNormalizer(visit)
	if err := owner.writeNormalSpace(func(normals []NIFVec3) error { return currentMorphNormalsAfterClearWith(data, normals, normalize) }); err != nil {
		return err
	}
	owner.orConsistency(2)
	return nil
}
