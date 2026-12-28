// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type ffontCompanionRectangle [4]float32

func (r *ffontCompanionRectangle) center() (x, z float32) {
	x = float32(ffontMul(ffontAdd(float64(r[0]), float64(r[1])), .5))
	z = float32(ffontMul(ffontAdd(float64(r[2]), float64(r[3])), .5))
	r[0] = float32(ffontSub(float64(r[0]), float64(x)))
	r[1] = float32(ffontSub(float64(r[1]), float64(x)))
	r[2] = float32(ffontSub(float64(r[2]), float64(z)))
	r[3] = float32(ffontSub(float64(r[3]), float64(z)))
	return x, z
}

func newFFontCompanionStrip(tree *nap.CurrentTree, rect *ffontCompanionRectangle) (nap.CurrentAVReference, error) {
	return newFFontCompanionStripCall(tree, rect, nap.CurrentTextureReference{}, nil).run()
}

func updateFFontCompanionRectangle(
	issuer *nap.EffectIssuer,
	base nap.CurrentAVReference,
	geometry *nap.CurrentAVSlot,
	stored, incoming *ffontCompanionRectangle,
	center, force bool,
) (bool, error) {
	if issuer == nil || geometry == nil || stored == nil || incoming == nil {
		return false, errors.New("FFont rectangle update lacks its physical caller operands")
	}
	old := *stored
	position := issuer.ConstructionProfile().AVOrigin

	if incoming[2] < incoming[3] {
		incoming[2], incoming[3] = incoming[3], incoming[2]
	}
	*stored = *incoming
	if center {
		position.X, position.Z = stored.center()
		position.Y = 0
	}

	if old[2] == stored[2] && old[3] == stored[3] &&
		old[0] == stored[0] && old[1] == stored[1] && !force {
		return false, nil
	}
	shape := geometry.Borrow()
	data, err := shape.PhysicalGeometryData()
	if err != nil {
		return false, err
	}
	if data == nil {
		return false, errors.New("FFont rectangle update reached NULL Geometry Data")
	}

	positions := data.Value().Vertices
	if err := data.WriteGeneratedTriStripPositions(func(p []nap.NIFVec3) error {
		for _, vertex := range []struct {
			index int
			value nap.NIFVec3
		}{
			{2, nap.NIFVec3{X: stored[0], Y: 0, Z: stored[2]}},
			{0, nap.NIFVec3{X: stored[0], Y: 0, Z: stored[3]}},
			{1, nap.NIFVec3{X: stored[1], Y: 0, Z: stored[3]}},
			{3, nap.NIFVec3{X: stored[1], Y: 0, Z: stored[2]}},
		} {
			if vertex.index >= len(p) {
				return errors.New("FFont rectangle reached outside its physical four-vertex P")
			}
			p[vertex.index] = vertex.value
		}
		return nil
	}); err != nil {
		return false, err
	}
	data, err = shape.PhysicalGeometryData()
	if err != nil {
		return false, err
	}
	if data == nil {
		return false, errors.New("FFont rectangle dirty store reached NULL Geometry Data")
	}
	if err := data.MaskConsistency(0xffff, 1); err != nil {
		return false, err
	}
	if center {
		if err := storeFFontCompanionPosition(base, [3]float32{
			position.X, position.Z, math.Float32frombits(0xbdcccccd),
		}); err != nil {
			return false, err
		}
	}
	data, err = shape.PhysicalGeometryData()
	if err != nil {
		return false, err
	}
	if data == nil {
		return false, errors.New("FFont rectangle count read reached NULL Geometry Data")
	}

	count := int(data.Value().VertexCount)
	if count > len(positions) {
		return false, errors.New("FFont rectangle bound count leaves its captured physical P")
	}
	points := make([][3]float32, count)
	for i, p := range positions[:count] {
		points[i] = [3]float32{p.X, p.Y, p.Z}
	}
	bound := lsystem.FitSceneVertexBound(points)
	data, err = shape.PhysicalGeometryData()
	if err != nil {
		return false, err
	}
	if data == nil {
		return false, errors.New("FFont rectangle bound store reached NULL Geometry Data")
	}
	if err := data.StoreBound(nap.NIFBoundingSphere{
		Center: nap.NIFVec3{X: bound.Center[0], Y: bound.Center[1], Z: bound.Center[2]},
		Radius: bound.Radius,
	}); err != nil {
		return false, err
	}
	if err := geometry.Borrow().Update(0, true); err != nil {
		return false, err
	}
	return true, nil
}
