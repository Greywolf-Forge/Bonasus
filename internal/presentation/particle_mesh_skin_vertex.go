// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (b *volumeBirth) meshSkinVertex(c *graphicscrt.Cursor, p *nap.NIFMeshEmitter,
	geometry particleMeshGeometryRef, helper *particleMeshHelper, position, velocity *[3]float32) (bool, error) {
	if geometry.detached.present || geometry.physical.IsNull() {
		return false, errors.New("Mesh skinned vertex requires its live physical Geometry")
	}
	triBased, err := geometry.physical.PhysicalTriBased()
	if err != nil || !triBased {
		return false, err
	}
	if helper == nil {
		return false, errors.New("Mesh skinned vertex dereferenced a NULL helper")
	}
	if helper.constructed != 1 || helper.snapshot || helper.terminal || helper.retired || helper.references == 0 || helper.partitionRetainPending {
		return false, errors.New("Mesh skinned vertex requires its completed live helper")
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
	vertexDraw := b.meshDraw(c)
	block, err := part.MeshBlock(index)
	if err != nil {
		return false, err
	}
	vertices, err := block.VertexCount()
	if err != nil {
		return false, err
	}
	vertex := meshIndex(vertexDraw, int32(vertices)-1)

	skin, err := geometry.physical.PhysicalSkinReference()
	if err != nil || skin.IsNull() {
		return false, err
	}
	point, normal, err := skin.MeshVertex(geometry.physical, block, vertex, func() ([3]float32, error) {
		globals, ok := b.process.Globals()
		if !ok {
			return [3]float32{}, errors.New("Mesh skinned vertex has no process globals")
		}
		return globals.ConstructorOrigin, nil
	})
	if err != nil {
		return false, err
	}
	*position = point
	if p.VelocityMode == 0 {
		hasNormals, err := geometry.physical.PhysicalGeometryNormalsPresent()
		if err != nil {
			return false, err
		}
		if hasNormals {
			length := float32(meshLength(*velocity))
			for axis := range velocity {
				velocity[axis] = float32(pc24.Mul(float64(normal[axis]), float64(length)))
			}
		}
	}
	return true, nil
}
