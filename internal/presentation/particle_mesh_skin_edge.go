// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (b *volumeBirth) meshSkinEdge(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter,
	geometry particleMeshGeometryRef, helper *particleMeshHelper, position, velocity *[3]float32) (bool, error) {
	if geometry.detached.present || geometry.physical.IsNull() {
		return false, errors.New("Mesh skinned edge requires its live physical Geometry")
	}
	triBased, err := geometry.physical.PhysicalTriBased()
	if err != nil || !triBased {
		return false, err
	}
	if helper == nil {
		return false, errors.New("Mesh skinned edge dereferenced a NULL helper")
	}
	if helper.constructed != 1 || helper.snapshot || helper.terminal || helper.retired || helper.references == 0 || helper.partitionRetainPending {
		return false, errors.New("Mesh skinned edge requires its completed live helper")
	}
	part := helper.partition
	if part.IsNull() {
		return false, nil
	}
	count, err := part.MeshBlockCount()
	if err != nil {
		return false, err
	}
	index := meshIndex(b.meshDraw(c), int32(count))
	if index >= int32(count) {
		index = int32(count) - 1
	}
	block, err := part.MeshBlock(index)
	if err != nil {
		return false, err
	}
	triangles, err := block.TriangleCount()
	if err != nil {
		return false, err
	}
	if triangles == 0 {

		return b.meshSkinVertex(c, p, geometry, helper, position, velocity)
	}
	triangle := meshIndex(b.meshDraw(c), int32(triangles))
	if triangle >= int32(triangles) {
		triangle = int32(triangles) - 1
	}
	skin, err := geometry.physical.PhysicalSkinReference()
	if err != nil || skin.IsNull() {
		return false, err
	}
	corners, err := block.TriangleVertices(triangle)
	if err != nil {
		return false, err
	}
	var indices [2]uint16
	switch b.meshDraw(c) % 3 {
	case 0:
		indices = [2]uint16{corners[0], corners[1]}
	case 1:
		indices = [2]uint16{corners[1], corners[2]}
	case 2:
		indices = [2]uint16{corners[0], corners[2]}
	}
	var points, normals [2][3]float32
	for index, vertex := range indices {
		points[index], normals[index], err = skin.MeshVertex(geometry.physical, block, int32(vertex), func() ([3]float32, error) {
			globals, ok := b.process.Globals()
			if !ok {
				return [3]float32{}, errors.New("Mesh skinned edge has no process globals")
			}
			return globals.ConstructorOrigin, nil
		})
		if err != nil {
			return false, err
		}
	}
	*position = meshAverage2(points[0], points[1])
	if p.VelocityMode == 0 {
		if b.process == nil {
			return false, errors.New("Mesh skinned edge has no process normal table")
		}
		var normal [3]float32
		for axis := range normal {
			normal[axis] = float32(pc24.Add(float64(normals[1][axis]), float64(normals[0][axis])))
		}

		for axis := range normal {
			normal[axis] = float32(pc24.Mul(float64(normal[axis]), .5))
		}
		normal = meshNormalizeApprox(normal, &b.process.meshNormalTable)
		length := float32(meshLength(*velocity))
		for axis := range velocity {
			velocity[axis] = float32(pc24.Mul(float64(normal[axis]), float64(length)))
		}
	}
	if p.EmissionMode == 4 {
		var delta [3]float32
		for axis := range delta {
			delta[axis] = float32(pc24.Sub(float64(points[1][axis]), float64(points[0][axis])))
		}

		factor := pc24.Mul(float64(b.meshDraw(c)), float64(math.Float32frombits(0x38000100)))
		var scaled [3]float64
		for axis := range scaled {
			scaled[axis] = pc24.Mul(float64(delta[axis]), factor)
			if axis != 0 {
				scaled[axis] = float64(float32(scaled[axis]))
			}
		}

		for axis := range position {
			position[axis] = float32(pc24.Add(scaled[axis], float64(points[0][axis])))
		}
	}
	return true, nil
}
