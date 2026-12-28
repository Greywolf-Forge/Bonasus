// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type PlotGroundOffsets struct{ Plains, Hills float32 }

func (h *Relief) ContourPlotBatch(b *PlotBatch, world lsystem.DefinitionTransform, up [3]float32, offsets PlotGroundOffsets) error {
	if len(b.Vertices) == 0 || (b.Attachment != nap.PlotShadow && b.Attachment != nap.PlotGround) {
		return errors.New("invalid joined ground contour owner")
	}
	hills := float32(pc24.Mul(float64(offsets.Hills), float64(math.Float32frombits(0x405aba88))))
	out, err := h.contourBatchVertices(b.Vertices, world, up, offsets.Plains, hills)
	if err != nil {
		return err
	}
	b.Vertices = out
	b.Bound = sceneVertexBound(out)
	b.Consistency = (b.Consistency & 0x0fff) | 0x4001
	b.Material.Raster.Depth = &nap.NIFZBufferPropertyRaw{Flags: 13, TestFunction: 3}
	return nil
}

func (h *Relief) contourBatchVertices(vertices [][3]float32, world lsystem.DefinitionTransform, up [3]float32, base, slopeFactor float32) ([][3]float32, error) {
	const precision = lsystem.DefinitionPrecision24
	inverse, err := lsystem.InverseInstanceTransform(world, precision)
	if err != nil {
		return nil, err
	}
	span := h.contourSpan()
	half := [2]float32{span[0] * .5, span[1] * .5}
	out := make([][3]float32, len(vertices))
	for i, local := range vertices {
		p := lsystem.InstancePoint(world, local, precision)
		raw, err := h.AtWorld(p)
		if err != nil {
			return nil, err
		}
		height := max(raw.Z, h.water)
		outside := p[0] < -half[0] || p[0] > half[0] || p[1] < -half[1] || p[1] > half[1]
		var offset float32
		if outside {
			for k := range half {
				p[k] = min(half[k], max(-half[k], p[k]))
			}
		} else {
			if !raw.Inside {
				return nil, errors.New("missing raw normal within batch contour domain")
			}
			term := func(k int) float64 { return pc24.Mul(float64(raw.Normal[k]), float64(up[k])) }
			dot := pc24.Add(pc24.Add(term(2), term(1)), term(0))
			slope := pc24.Add(pc24.Mul(-float64(slopeFactor), dot), float64(slopeFactor))
			offset = float32(pc24.Add(pc24.Add(slope, float64(height)), float64(base)))
		}
		p[2] = float32(pc24.Add(float64(offset), float64(local[2])))
		out[i] = lsystem.InstancePoint(inverse, p, precision)
		if !finite(out[i][0]) || !finite(out[i][1]) || !finite(out[i][2]) {
			return nil, errors.New("nonfinite batch contour vertex")
		}
	}
	return out, nil
}

func (h *Relief) ContourCityBatch(shape nap.RestShape, group, local lsystem.DefinitionTransform) (*nap.RestShape, error) {
	const pc = lsystem.DefinitionPrecision24
	inverse, err := lsystem.InverseInstanceTransform(local, pc)
	if err != nil {
		return nil, err
	}
	g, err := nap.CopyPlotContourGeometry(shape, false)
	if err != nil {
		return nil, err
	}
	d := &g.Shape.Data
	input := make([][3]float32, len(d.Vertices))
	matrix := pc24.ScaledRotation(local.Rotation, local.Scale)
	for i, v := range d.Vertices {
		input[i] = pc24.TransformPoint(matrix, [3]float32{v.X, v.Y, v.Z}, &local.Translation)
	}
	output, err := h.contourBatchVertices(input, group, [3]float32{0, 0, 1}, 1, math.Float32frombits(0x415dc29e))
	if err != nil {
		return nil, err
	}
	for i, point := range output {
		v := lsystem.InstancePoint(inverse, point, pc)
		if !finite(v[0]) || !finite(v[1]) || !finite(v[2]) {
			return nil, errors.New("nonfinite local city shadow vertex")
		}
		input[i] = v
		d.Vertices[i] = nap.NIFVec3{X: v[0], Y: v[1], Z: v[2]}
	}
	d.ConsistencyType = (d.ConsistencyType & 0x0fff) | 0x4001
	finishContour(g, input)
	return &g.Shape, nil
}
