//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type cityPartAnimation struct {
	motion *nap.CityMotion
	root   lsystem.DefinitionTransform
	shapes []cityAnimatedShape
}

type cityAnimatedShape struct {
	source, part, slot int
	material           *nap.RestShape
	world              lsystem.DefinitionTransform
}

func cityShapeTransform(in *lsystem.CitySources, root, local lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error) {
	world, err := lsystem.ComposeInstanceTransform(root, local, lsystem.DefinitionPrecision24)
	if err != nil {
		return world, err
	}
	for axis := range world.Translation {
		world.Translation[axis] += in.BodyOrigin[axis]
	}
	return world, nil
}

func (l *Land) placeCityVertices(points [][3]float32, vertices []nap.NIFVec3, world lsystem.DefinitionTransform, plot float32) bool {
	changed := false
	for i, v := range vertices {
		at := lsystem.InstancePoint(world, [3]float32{v.X, v.Y, v.Z}, lsystem.DefinitionPrecision24)
		next := [3]float32{float32(l.report.Width)*.5 + at[0]/plot, at[2] / plot, float32(l.report.Height)*.5 - at[1]/plot}
		if points[i] != next {
			points[i] = next
			changed = true
		}
		l.units.minY = min(l.units.minY, next[1])
		l.units.maxY = max(l.units.maxY, next[1])
	}
	return changed
}

func (l *Land) sampleCityStructure(body *nativeCityStructure, at float32, imageShift vec3) error {
	in := body.prepared.input
	s := scene{w: l.window}
	for i := range body.motions {
		a := &body.motions[i]
		if a.motion.RequiresCamera() {
			view := l.MapProjection()
			root := a.root
			for axis := range root.Translation {
				root.Translation[axis] += in.BodyOrigin[axis]
			}
			root.Translation = shiftedMapPoint(root.Translation, imageShift, in.PlotSize)
			forward, up, right := view.CameraAxes()
			if err := a.motion.SetCamera(root, view.CameraEye(in.PlotSize), forward, up, right); err != nil {
				return err
			}
		}
		if err := a.motion.Sample(at, &l.units.inlineTime); err != nil {
			return err
		}
		for j := range a.shapes {
			binding := &a.shapes[j]
			g, err := a.motion.Geometry(binding.source)
			if err != nil {
				return err
			}
			world, err := cityShapeTransform(in, a.root, g.Local)
			if err != nil {
				return err
			}
			p := &body.figure.parts[binding.part]
			if len(g.Shape.Data.Vertices) != len(p.points) {
				return errors.New("city pose changed its vertex count")
			}
			if p.currentLight != nil && (world.Rotation != binding.world.Rotation || world.Scale != binding.world.Scale) {
				rows, normalize, err := nap.FixedFunctionNormalRows(world)
				if err != nil {
					return err
				}
				s.setNormalRows(p, rows, normalize)
				if s.err != nil {
					return s.err
				}
			}
			binding.world = world
			moved := l.placeCityVertices(p.points, g.Shape.Data.Vertices, world, in.PlotSize)
			if err := p.uploadPose(binding.material, binding.slot, moved, g.Shape.Data.Normals); err != nil {
				return err
			}
		}
	}
	return nil
}
