// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/lsystem"
)

type currentContourProjectionBuffers struct {
	data     *CurrentGeometryData
	vertices []NIFVec3
	colors   []NIFVec4
}

func (b currentContourProjectionBuffers) red(index int) (bool, error) {
	if b.colors == nil {
		return false, nil
	}
	if err := b.data.live(); err != nil {
		return false, err
	}
	if index < 0 || index >= len(b.colors) {
		return false, unsupportedCurrent("contour projection has no saved color for vertex %d", index)
	}
	color := &b.colors[index]
	return math.Float32bits(color.X) == 0x3f800000 && color.Y == 0 && color.Z == 0, nil
}

func (b currentContourProjectionBuffers) vertex(index int) (NIFVec3, error) {
	if err := b.data.live(); err != nil {
		return NIFVec3{}, err
	}
	if index < 0 || index >= len(b.vertices) {
		return NIFVec3{}, unsupportedCurrent("contour projection has no saved vertex %d", index)
	}
	return b.vertices[index], nil
}

func (b currentContourProjectionBuffers) store(index int, value NIFVec3) error {
	if err := b.data.live(); err != nil {
		return err
	}
	if index < 0 || index >= len(b.vertices) {
		return unsupportedCurrent("contour projection has no destination for vertex %d", index)
	}
	b.data.modified |= currentGeometryVertices
	b.vertices[index].X = value.X
	b.vertices[index].Y = value.Y
	b.vertices[index].Z = value.Z
	return nil
}

func (b currentContourProjectionBuffers) bound(count int, issuer *EffectIssuer) (NIFBoundingSphere, error) {
	if count == 0 {
		if issuer == nil || issuer.next.Load() < 1 {
			return NIFBoundingSphere{}, unsupportedCurrent("empty contour bound requires initialized defaults")
		}
		return NIFBoundingSphere{Center: issuer.ConstructionProfile().AVOrigin}, nil
	}
	vertices := make([][3]float32, count)
	for i := range vertices {
		value, err := b.vertex(i)
		if err != nil {
			return NIFBoundingSphere{}, err
		}
		vertices[i] = [3]float32{value.X, value.Y, value.Z}
	}
	bound := lsystem.FitSceneVertexBound(vertices)
	return NIFBoundingSphere{Center: NIFVec3{X: bound.Center[0], Y: bound.Center[1], Z: bound.Center[2]}, Radius: bound.Radius}, nil
}
