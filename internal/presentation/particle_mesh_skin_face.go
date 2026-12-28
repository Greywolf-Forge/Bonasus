// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (b *volumeBirth) meshSkinFace(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter,
	geometry particleMeshGeometryRef, helper *particleMeshHelper, position, velocity *[3]float32) (bool, error) {
	if geometry.detached.present || geometry.physical.IsNull() {
		return false, errors.New("Mesh skinned face requires its live physical Geometry")
	}
	triBased, err := geometry.physical.PhysicalTriBased()
	if err != nil || !triBased {
		return false, err
	}
	if helper == nil {
		return false, errors.New("Mesh skinned face dereferenced a NULL helper")
	}
	if helper.constructed != 1 || helper.snapshot || helper.terminal || helper.retired || helper.references == 0 || helper.partitionRetainPending {
		return false, errors.New("Mesh skinned face requires its completed live helper")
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
	var points, normals [3][3]float32
	for index, vertex := range corners {
		points[index], normals[index], err = skin.MeshVertex(geometry.physical, block, int32(vertex), func() ([3]float32, error) {
			globals, ok := b.process.Globals()
			if !ok {
				return [3]float32{}, errors.New("Mesh skinned face has no process globals")
			}
			return globals.ConstructorOrigin, nil
		})
		if err != nil {
			return false, err
		}
	}
	*position = meshAverage3(points[0], points[1], points[2])
	if p.VelocityMode == 0 {
		if b.process == nil {
			return false, errors.New("Mesh skinned face has no process normal table")
		}

		var normal [3]float32
		normal[0] = float32(pc24.Add(pc24.Add(float64(normals[1][0]), float64(normals[0][0])), float64(normals[2][0])))
		normal[1] = float32(pc24.Add(float64(normals[2][1]), pc24.Add(float64(normals[1][1]), float64(normals[0][1]))))
		normal[2] = float32(pc24.Add(float64(normals[2][2]), float64(float32(pc24.Add(float64(normals[1][2]), float64(normals[0][2]))))))
		reciprocal := pc24.Div(1, 3)
		for axis := range normal {
			divisor := reciprocal
			if axis != 2 {
				divisor = float64(float32(divisor))
			}
			normal[axis] = float32(pc24.Mul(float64(normal[axis]), divisor))
		}
		normal = meshNormalizeApprox(normal, &b.process.meshNormalTable)
		length := float32(meshLength(*velocity))
		for axis := range velocity {
			velocity[axis] = float32(pc24.Mul(float64(normal[axis]), float64(length)))
		}
	}
	if p.EmissionMode == 3 {
		var ab, ac [3]float32
		for axis := range ab {
			ab[axis] = float32(pc24.Sub(float64(points[1][axis]), float64(points[0][axis])))
		}
		for axis := range ac {
			ac[axis] = float32(pc24.Sub(float64(points[2][axis]), float64(points[0][axis])))
		}
		reciprocal := float64(math.Float32frombits(0x38000100))
		u := float32(pc24.Mul(float64(b.meshDraw(c)), reciprocal))
		for axis := range ab {
			ab[axis] = float32(pc24.Mul(float64(ab[axis]), float64(u)))
		}
		factor := pc24.Mul(float64(b.meshDraw(c)), reciprocal)
		v := float32(pc24.Mul(factor, pc24.Sub(1, float64(u))))
		for axis := range ac {
			ac[axis] = float32(pc24.Mul(float64(ac[axis]), float64(v)))
		}
		var pair [3]float64
		for axis := range pair {
			pair[axis] = pc24.Add(float64(ab[axis]), float64(points[0][axis]))
			if axis == 2 {
				pair[axis] = float64(float32(pair[axis]))
			}
		}
		for axis := range position {
			position[axis] = float32(pc24.Add(pair[axis], float64(ac[axis])))
		}
	}
	return true, nil
}
