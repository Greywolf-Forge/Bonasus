//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type sceneCircles struct {
	bodies []nap.SpatialBody
	cities *CityStructures
}

func (s *sceneCircles) add(b nap.SpatialBody) {
	if len(b.Circles) != 0 {
		s.bodies = append(s.bodies, b)
	}
}

func (l *Land) spatialCircles(center [2]float32, radius float32, mask uint32) []lsystem.Circle {
	enabled := l.window.textures.catalog.CutTrees()
	if !enabled && mask&^1 == 0 {
		return nil
	}
	var records []lsystem.Circle
	collect := func(b nap.SpatialBody) {
		dx, dy := float64(center[0]-b.Bound.Center[0]), float64(center[1]-b.Bound.Center[1])
		total := float64(radius) + float64(b.Bound.Radius)
		if dx*dx+dy*dy > total*total {
			return
		}
		for _, c := range b.Circles {
			if c.Intersects(center, radius, mask, enabled) {
				records = append(records, c)
			}
		}
	}
	for _, b := range l.spatial.bodies {
		collect(b)
	}
	if l.spatial.cities != nil {
		for _, c := range l.spatial.cities.cuts {
			collect(c.body)
		}
	}
	if enabled && mask&1 != 0 && l.units != nil {
		for _, g := range l.units.wallGroups {
			if g.Clock.Read().Phase == presentation.WallRetired {
				continue
			}
			for _, line := range g.Lines {
				for _, b := range line.Batches {
					collect(b.Spatial)
				}
			}
		}
	}
	return records
}
func (l *Land) treeCircles(b lsystem.SceneBound) []lsystem.Circle {
	return l.spatialCircles([2]float32{b.Center[0], b.Center[1]}, b.Radius, 1)
}
