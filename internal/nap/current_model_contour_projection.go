// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type CurrentContourHeight struct {
	Water, Height float32
	Normal        [3]float32
	NormalWritten bool
}

type CurrentContourTerrain struct {
	Extent         func() ([4]float32, error)
	Wrap           func(axis int) (bool, error)
	WrapCoordinate func(axis int, rect [4]float32, reference, value float32) (float32, error)
	Height         func(point [3]float32) (CurrentContourHeight, error)
}

type CurrentModelContourProjectionCall struct {
	Tree        *CurrentTree
	CurrentRoot func() int
	Terrain     CurrentContourTerrain
	CutKind     func() (uint32, error)
	Diagnostic  func(string) error
}

func (m *CurrentModelMetadata) ProjectContourGeometry(c CurrentModelContourProjectionCall) (bool, error) {
	if m == nil {
		return false, errors.New("contour projection lacks its physical model owner")
	}
	if m.state.contours == nil {
		return false, nil
	}
	if c.Tree == nil || c.Tree != m.state.CurrentTree {
		return false, errors.New("contour projection belongs to another CURRENT tree")
	}
	if c.CurrentRoot == nil {
		return false, unsupportedCurrent("model contour: model root is missing")
	}
	if root := c.CurrentRoot(); root >= 0 {
		ref, err := c.Tree.AVReference(root)
		if err != nil {
			return false, err
		}
		if err := ref.Update(0, false); err != nil {
			return false, err
		}
	}

	rows := m.state.contours
	if rows == nil {
		return false, unsupportedCurrent("model contour: header retired during root update")
	}
	cut := false
	for i := 0; i < len(rows); i++ {
		if rows[i].contourRecord == nil {
			return false, unsupportedCurrent("model contour: record was never initialized")
		}
		cut = rows[i].contourRecord.Byte12 != 0 || cut
	}
	if cut {
		m.ClearCutTrees()
		m.state.cuts = new(PlotCutRegistration)
	}
	for i := 0; ; i++ {

		if m.state.contours == nil {
			return false, unsupportedCurrent("model contour: header is retired")
		}
		if i >= len(m.state.contours) {
			break
		}
		if err := m.projectCurrentContour(c, m.state.contours[i]); err != nil {
			return false, err
		}
	}
	return true, nil
}

type currentContourProjectionRow struct {
	model    *CurrentModelMetadata
	geometry *PlotContourGeometry
	scalars  *CurrentContourRecordState
	relative []float32
}

func (r currentContourProjectionRow) record() (*CurrentContourRecordState, error) {
	if r.geometry != nil && r.scalars != nil {
		for i := range r.model.state.contours {
			current := &r.model.state.contours[i]
			if current.PlotContourGeometry == r.geometry && current.contourRecord == r.scalars {
				return r.scalars, nil
			}
		}
	}
	return nil, unsupportedCurrent("model contour: projection record is inactive")
}

func (r currentContourProjectionRow) relativeZ(index int) (float32, error) {
	if _, err := r.record(); err != nil {
		return 0, err
	}
	if index < 0 || index >= len(r.relative) {
		return 0, unsupportedCurrent("model contour: vertex %d has no relative Z coordinate", index)
	}
	return r.relative[index], nil
}

func currentContourData(ref CurrentAVReference) (*CurrentGeometryData, error) {
	data, err := ref.PhysicalGeometryData()
	if err != nil {
		return nil, err
	}
	if err := data.live(); err != nil {
		return nil, err
	}
	if data.value == nil || !data.current.loaded ||
		(data.current.kind != "NiTriShapeData" && data.current.kind != "NiTriStripsData") {
		return nil, unsupportedCurrent("model contour: static geometry data is unavailable")
	}
	return data, nil
}

func (m *CurrentModelMetadata) projectCurrentContour(c CurrentModelContourProjectionCall, row PlotContourRegistration) error {
	g := row.PlotContourGeometry
	if g == nil {
		return unsupportedCurrent("model contour: geometry or height data is missing")
	}
	r := currentContourProjectionRow{m, g, row.contourRecord, g.RelativeZ}
	ref, err := c.Tree.AVReference(row.Object)
	if err != nil {
		return err
	}
	life, err := currentAVLifetimeOf(ref.node)
	if err != nil {
		return err
	}
	if life.terminal || ref.node.shape != &g.Shape {
		return unsupportedCurrent("model contour: registered geometry was lost")
	}

	world, err := c.Tree.World(row.Object)
	if err != nil {
		return err
	}
	const precision = lsystem.DefinitionPrecision24
	inverse, err := lsystem.InverseInstanceTransform(world, precision)
	if err != nil {
		return err
	}
	data, err := ref.PhysicalGeometryData()
	if err != nil {
		return err
	}
	if data == nil {
		if c.Diagnostic == nil {
			return unsupportedCurrent("model contour: no handler for a missing contour")
		}
		return c.Diagnostic("WARNING: Null contour model data for contouring!\n")
	}
	data, err = currentContourData(ref)
	if err != nil {
		return err
	}
	if !data.private || !data.current.commonContour || data.source != nil ||
		data.sourceRecord != -1 || data.allocation == nil {
		return unsupportedCurrent("model contour: contour allocation is missing")
	}
	buffers := currentContourProjectionBuffers{data: data, vertices: data.value.Vertices, colors: data.value.VertexColors}
	data.maskConsistency(0x0fff, 0)
	if c.Terrain.Extent == nil {
		return unsupportedCurrent("model contour: terrain is unavailable")
	}
	rect, err := c.Terrain.Extent()
	if err != nil {
		return err
	}
	data, err = currentContourData(ref)
	if err != nil {
		return err
	}
	count := int(data.value.VertexCount)
	var normal [3]float32
	normalKnown := false
	for i := 0; i < count; i++ {
		red, err := buffers.red(i)
		if err != nil {
			return err
		}
		if red {
			continue
		}
		vertex, err := buffers.vertex(i)
		if err != nil {
			return err
		}
		point := lsystem.InstancePoint(world, [3]float32{vertex.X, vertex.Y, vertex.Z}, precision)
		relative, err := r.relativeZ(i)
		if err != nil {
			return err
		}
		sample := point
		inside := sample[0] >= rect[0] && sample[0] <= rect[1] && sample[1] >= rect[3] && sample[1] <= rect[2]
		if !inside {
			for axis := 0; axis < 2; axis++ {
				if c.Terrain.Wrap == nil {
					return unsupportedCurrent("model contour: map wrap query is missing")
				}
				wrap, err := c.Terrain.Wrap(axis)
				if err != nil {
					return err
				}
				if wrap {
					scalars, err := r.record()
					if err != nil {
						return err
					}
					wrap = scalars.Byte13 == 0
				}
				lo, hi := rect[0], rect[1]
				if axis == 1 {
					lo, hi = rect[3], rect[2]
				}
				if wrap {
					reference := float32(pc24.Mul(pc24.Add(float64(hi), float64(lo)), .5))
					if c.Terrain.WrapCoordinate == nil {
						return unsupportedCurrent("model contour: wrap period is missing")
					}
					sample[axis], err = c.Terrain.WrapCoordinate(axis, rect, reference, sample[axis])
					if err != nil {
						return err
					}
				} else {
					if sample[axis] < lo {
						sample[axis] = lo
					} else if sample[axis] > hi {
						sample[axis] = hi
					}
					point[axis] = sample[axis]
				}
			}
		}
		if c.Terrain.Height == nil {
			return unsupportedCurrent("model contour: water and elevation queries are missing")
		}
		height, err := c.Terrain.Height(sample)
		if err != nil {
			return err
		}
		if height.NormalWritten {
			normal, normalKnown = height.Normal, true
		}
		z := height.Height
		if height.Water > height.Height {
			z = height.Water
			basis, err := c.Tree.ReadCurrentProcessBasis()
			if err != nil {
				return err
			}
			normal, normalKnown = [3]float32{basis.Z.X, basis.Z.Y, basis.Z.Z}, true
		}
		if !normalKnown {
			return unsupportedCurrent("model contour: terrain normal is uninitialized")
		}
		basis, err := c.Tree.ReadCurrentProcessBasis()
		if err != nil {
			return err
		}
		dot := pc24.Add(pc24.Add(pc24.Mul(float64(normal[2]), float64(basis.Z.Z)),
			pc24.Mul(float64(normal[1]), float64(basis.Z.Y))),
			pc24.Mul(float64(normal[0]), float64(basis.Z.X)))
		scalars, err := r.record()
		if err != nil {
			return err
		}
		slope := float64(math.Float32frombits(scalars.Word0C))
		offset := pc24.Add(pc24.Add(pc24.Mul(-slope, dot), slope), float64(scalars.ZOffset))
		point[2] = float32(pc24.Add(pc24.Add(float64(z), offset), float64(relative)))
		point = lsystem.InstancePoint(inverse, point, precision)
		if err := buffers.store(i, NIFVec3{X: point[0], Y: point[1], Z: point[2]}); err != nil {
			return err
		}
	}
	scalars, err := r.record()
	if err != nil {
		return err
	}
	if scalars.Byte12 != 0 {
		for i := 0; i < count; i += 4 {
			vertex, err := buffers.vertex(i)
			if err != nil {
				return err
			}
			rotated := lsystem.RotateInstanceVector(world.Rotation, [3]float32{vertex.X, vertex.Y, vertex.Z}, precision)

			center := [2]float32{
				float32(pc24.Add(float64(world.Translation[0]), pc24.Mul(float64(world.Scale), float64(rotated[0])))),
				float32(pc24.Add(float64(world.Translation[1]), pc24.Mul(float64(world.Scale), float64(rotated[1])))),
			}
			circle := new(lsystem.Circle)
			if c.CutKind == nil {
				return unsupportedCurrent("model contour: model has no cut type query")
			}
			kind, err := c.CutKind()
			if err != nil {
				return err
			}
			circle.Radius, circle.Center, circle.Kind = 10, center, kind

			cuts := m.state.cuts
			if cuts == nil {
				return unsupportedCurrent("model contour: cannot append to a missing cut list")
			}
			cuts.circles = append(cuts.circles, circle)
		}
	}
	data, err = currentContourData(ref)
	if err != nil {
		return err
	}
	data.orConsistency(1)
	data, err = currentContourData(ref)
	if err != nil {
		return err
	}
	data.maskConsistency(0x0fff, 0x4000)
	data, err = currentContourData(ref)
	if err != nil {
		return err
	}
	bound, err := buffers.bound(int(data.value.VertexCount), c.Tree.effects)
	if err != nil {
		return err
	}
	data, err = currentContourData(ref)
	if err != nil {
		return err
	}
	if err := data.StoreBound(bound); err != nil {
		return err
	}
	scalars, err = r.record()
	if err != nil {
		return err
	}
	if scalars.Byte10 == 0 {
		property, err := c.Tree.effects.NewCurrentProperty("NiZBufferProperty")
		if err != nil {
			return err
		}
		if err := property.MaskFlags(0xffff, 1); err != nil {
			return err
		}
		scalars, err = r.record()
		if err != nil {
			return err
		}
		set := uint16(0)
		if scalars.Byte11 != 0 {
			set = 2
		}
		if err := property.MaskFlags(0xfffd, set); err != nil {
			return err
		}
		tree, object, err := ref.Resolve()
		if err != nil {
			return err
		}
		list, err := tree.mutablePropertyList(object)
		if err != nil {
			return err
		}
		if err := list.beginPropertyTypeRemoval(0x0b); err != nil {
			return err
		}

		tree, object, err = ref.Resolve()
		if err != nil {
			return err
		}
		if err := tree.AttachPropertyReference(object, property); err != nil {
			return err
		}
		tree, object, err = ref.Resolve()
		if err != nil {
			return err
		}
		if err := tree.PrepareUnitProperties(object); err != nil {
			return err
		}
	}
	return ref.Update(0, true)
}
