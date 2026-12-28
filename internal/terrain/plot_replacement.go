// SPDX-License-Identifier: MIT
package terrain

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"errors"
	"math"
)

type PlotReplacement struct {
	Local     lsystem.DefinitionTransform
	Bound     lsystem.SceneBound
	RelativeZ []float32     `json:"-"`
	Shape     nap.RestShape `json:"-"`
}

func (h *Relief) plotReplacement(shape nap.RestShape, local, owner lsystem.DefinitionTransform, reference, offset float32, useZ bool) (*PlotReplacement, error) {
	world, e := lsystem.ComposeSceneWorldTransform(owner, local, lsystem.DefinitionPrecision24)
	if e != nil {
		return nil, e
	}
	geometry, e := h.ContourModel(shape, world, reference, offset, useZ)
	if e != nil {
		return nil, e
	}
	return &PlotReplacement{Local: local, Bound: geometry.Bound, RelativeZ: geometry.RelativeZ, Shape: geometry.Shape}, nil
}

func (h *Relief) ContourModel(shape nap.RestShape, world lsystem.DefinitionTransform, reference, offset float32, useZ bool) (*nap.PlotContourGeometry, error) {
	geometry, e := nap.CopyPlotContourGeometry(shape, useZ)
	if e != nil {
		return nil, e
	}
	geometry.RegisterWorld(world, reference)
	if e := h.deformPlotGeometry(geometry, world, offset); e != nil {
		return nil, e
	}
	return geometry, nil
}

func (h *Relief) deformPlotGeometry(out *nap.PlotContourGeometry, world lsystem.DefinitionTransform, offset float32) error {
	return h.deformPlotGeometryAt(out, world, offset, nil)
}

func (h *Relief) deformPlotGeometryAt(out *nap.PlotContourGeometry, world lsystem.DefinitionTransform, offset float32, metadata *nap.PlotMetadata) error {
	const pc = lsystem.DefinitionPrecision24
	inverse, e := lsystem.InverseInstanceTransform(world, pc)
	if e != nil {
		return e
	}
	d := out.Shape.Data
	count := len(d.Vertices)
	if len(out.RelativeZ) != count {
		return errors.New("Plot contour registration has a different vertex count")
	}
	vertices := make([][3]float32, count)
	for i, v := range d.Vertices {
		vertices[i] = [3]float32{v.X, v.Y, v.Z}
	}
	if metadata == nil && h.recipe == nil {
		return errors.New("no Plot contour landscape geometry")
	}
	deform := func(target []nap.NIFVec3) error {

		span := h.contourSpan()
		if h.recipe == nil {
			return errors.New("no Plot contour landscape geometry")
		}
		if len(target) != count {
			return errors.New("Plot contour storage changed its physical vertex count")
		}
		wrap := [2]bool{h.recipe.wrapX, h.recipe.wrapY}
		for i, v := range vertices {
			var red bool
			if d.HasVertexColors {
				c := d.VertexColors[i]
				red = math.Float32bits(c.X) == 0x3f800000 && c.Y == 0 && c.Z == 0
			}
			if !red {
				point := lsystem.InstancePoint(world, v, pc)
				sample := point
				outside := sample[0] < -span[0]*.5 || sample[0] > span[0]*.5 || sample[1] < -span[1]*.5 || sample[1] > span[1]*.5
				if outside {
					for k, end := range span {
						if wrap[k] {
							sample[k], e = nearestPeriod(sample[k], 0, end)
							if e != nil {
								return e
							}
						} else {
							sample[k] = min(end*.5, max(-end*.5, sample[k]))
							point[k] = sample[k]
						}
					}
				}
				raw, e := h.AtWorld(sample)
				if e != nil {
					return e
				}
				if !raw.Inside && h.water <= raw.Z {
					return errors.New("registered Plot contour lacks reached raw normal")
				}

				point[2] = float32(pc24.Add(pc24.Add(float64(max(raw.Z, h.water)), float64(offset)), float64(out.RelativeZ[i])))
				v = lsystem.InstancePoint(inverse, point, pc)
				vertices[i] = v
			}
			target[i] = nap.NIFVec3{X: v[0], Y: v[1], Z: v[2]}
		}
		return nil
	}
	if metadata != nil {
		if err := metadata.WriteCurrentContourVertices(out, deform); err != nil {
			return err
		}
	} else {
		out.Shape.Data.Vertices = make([]nap.NIFVec3, count)
		if err := deform(out.Shape.Data.Vertices); err != nil {
			return err
		}
	}

	if metadata == nil {
		out.Shape.Data.ConsistencyType |= 0x4001
	}
	finishContour(out, vertices)
	return nil
}

func finishContour(out *nap.PlotContourGeometry, local [][3]float32) {
	out.Bound = sceneVertexBound(local)
	center := out.Bound.Center
	out.Shape.Data.Bounds = nap.NIFBoundingSphere{
		Center: nap.NIFVec3{X: center[0], Y: center[1], Z: center[2]}, Radius: out.Bound.Radius,
	}
	out.InstallContourDepth()
}

func (h *Relief) PreparePlotContours(b *PlotBody, v *PlotLayout, groundOffset func() (float32, error)) (string, error) {
	owner := lsystem.DefinitionTransform{Rotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1, Translation: b.Point}
	var offset *float32
	for i := range v.Placed {
		a := &v.Placed[i]
		if a.PlacedModel == nil {
			return "Plot contour source CURRENT unavailable", nil
		}
		if a.Piece == nil {
			state, reason, e := a.PlacedModel.RegisterPlacedMetadata(a.Placement, owner)
			a.Metadata = state
			if e != nil || reason != "" {
				return reason, e
			}
			v.ParentContour = v.ParentContour || state.HasGeometry()
			v.ParentNodes = v.ParentNodes || state.HasNodes()
			continue
		}
		sh, local, matched, useZ, reason, e := a.PlacedModel.ContourGeometrySource(a.Piece, a.Placement, a.ForceContour)
		if e != nil || reason != "" {
			return reason, e
		}
		if !matched {
			continue
		}
		if a.Piece.Attachment != nap.PlotShadow {
			return "Plot contour requires an additional attachment owner", nil
		}
		if offset == nil {
			value, e := groundOffset()
			if e != nil {
				return "", e
			}
			offset = &value
		}
		a.Replacement, e = h.plotReplacement(sh, local, owner, b.Point[2], *offset, useZ)
		if e != nil {
			return "", e
		}
		v.ParentContour = true
	}
	for i := range v.Placed {
		if state := v.Placed[i].Metadata; state != nil {
			if e := state.BeginGeometry(v.ParentContour); e != nil {
				return "", e
			}
		}
	}
	for i := range v.Placed {
		a := &v.Placed[i]
		if a.Metadata == nil {
			continue
		}
		if a.Metadata.HasGeometry() && offset == nil {
			value, e := groundOffset()
			if e != nil {
				return "", e
			}
			offset = &value
		}
		if e := a.Metadata.DeformGeometry(func(g *nap.PlotContourGeometry, w lsystem.DefinitionTransform) error {
			return h.deformPlotGeometry(g, w, *offset)
		}); e != nil {
			return "", e
		}
		v.ParentContour = v.ParentContour || a.Metadata.HasGeometry()
	}
	for i := range v.Placed {
		a := &v.Placed[i]
		if a.Metadata != nil {
			if e := a.Metadata.AlignNodes(h.sampleCurrentTerrain); e != nil {
				return "", e
			}
			v.ParentNodes = v.ParentNodes || a.Metadata.HasNodes()
			continue
		}
		if a.Replacement != nil {
			continue
		}
		nodes, reason, e := a.PlacedModel.AlignPlotContourLeaves(a.Piece, a.Placement, owner, h.contourNodeHeight)
		if e != nil || reason != "" {
			return reason, e
		}
		if len(nodes) != 0 {
			if a.Piece != nil && a.Piece.Attachment != nap.PlotBuildings {
				return "Plot contour leaf needs a separate BODY node store", nil
			}
			a.NodeTranslations = &nodes
			v.ParentNodes = true
		}
	}
	for i := range v.Placed {
		a := &v.Placed[i]
		if a.Metadata != nil {
			if e := a.Metadata.FinishNodes(v.ParentNodes); e != nil {
				return "", e
			}
		}
	}
	for i := range v.Placed {
		a := &v.Placed[i]
		if a.Metadata != nil {
			if why, e := a.Metadata.ResetActor(a.PlacedModel.Clip); why != "" || e != nil {
				return why, e
			}
		}
	}
	return "", nil
}

func (h *Relief) contourNodeHeight(point [3]float32) (float32, error) {
	if h.recipe == nil {
		return 0, errors.New("missing Plot contour node domain")
	}
	span := h.contourSpan()
	for i, wrap := range [2]bool{h.recipe.wrapX, h.recipe.wrapY} {
		if wrap {
			v, e := nearestPeriod(point[i], 0, span[i])
			if e != nil {
				return 0, e
			}
			point[i] = v
		}
	}
	return h.HeightAt(point, true)
}

func (x *PlotReplacement) AttachmentShape() nap.RestShape {
	sh := x.Shape
	const pc = lsystem.DefinitionPrecision24
	sh.Positions = make([]nap.NIFVec3, len(sh.Data.Vertices))
	for i, v := range sh.Data.Vertices {
		p := lsystem.InstancePoint(x.Local, [3]float32{v.X, v.Y, v.Z}, pc)
		sh.Positions[i] = nap.NIFVec3{X: p[0], Y: p[1], Z: p[2]}
	}
	sh.Normals = make([]nap.NIFVec3, len(sh.Data.Normals))
	for i, v := range sh.Data.Normals {
		p := lsystem.RotateInstanceVector(x.Local.Rotation, [3]float32{v.X, v.Y, v.Z}, pc)
		sh.Normals[i] = nap.NIFVec3{X: p[0], Y: p[1], Z: p[2]}
	}
	return sh
}
