//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"image"
	"slices"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type emptyWaterView struct {
	outcome      WaterEndOutcome
	camera, port nodeRef
	source       *terrain.Surface
	applied      presentation.WorldFrame
	mapped       *mappedTerrain
	frame        *presentation.WorldFrame
	grid         *terrain.Relief
}

func (l *Land) observeEmptyWater(rec *currentWaterRecording) (emptyWaterView, error) {
	var zero emptyWaterView
	if l == nil || rec == nil || rec.owner != l || rec.regions == nil || len(rec.regions) != 0 ||
		l.units == nil || l.units.camera == nil || l.units.port == nil ||
		l.mapped == nil || l.mapped.frame == nil || l.mapped.chunks == nil ||
		l.waterClock == nil || l.source == nil {
		return zero, errors.New("Water without regions requires a mapped landscape and its live camera")
	}
	if rec.publication == nil || l.appliedUnits.publication != rec.publication || l.unitFrameIncarnation == 0 {
		return zero, errors.New("Empty Water view lost its current publication")
	}
	if ok, err := l.currentWaterUVFrameAdmission(rec.publication); err != nil || !ok {
		return zero, errors.Join(err, errors.New("Empty Water view lost its exact applied frame"))
	}
	grid, _ := l.source.LightingSource()
	if grid == nil || grid != l.waterClock.grid || grid.PlotGrid().X <= 0 || grid.PlotGrid().Y <= 0 {
		return zero, errors.New("Empty Water view lost its actual relief")
	}
	f := *l.mapped.frame
	images, err := grid.CameraImages(f, [2]float32{float32(f.Target[0]), float32(f.Target[1])})
	if err != nil {
		return zero, err
	}

	areas, _ := installedGroundAreas(nil, f, grid, images, l.mapped.lead, l.mapped.sampled)
	if len(images) == 0 || !slices.Equal(areas, l.mapped.areas) {
		return zero, errors.New("Water lacks the exact applied landscape footprint")
	}
	outcome := WaterEndNoSurface
	if len(areas) == 0 {
		if len(l.mapped.chunks) != 0 {
			return zero, errors.New("Water outside the map retained terrain")
		}
	} else {
		if err := l.checkEmptyWaterMeshes(areas); err != nil {
			return zero, err
		}
		outcome = WaterEndNoMesh
	}
	return emptyWaterView{outcome: outcome, camera: l.units.camera, port: l.units.port, mapped: l.mapped, frame: l.mapped.frame, applied: f, grid: grid, source: l.source}, nil
}

func (l *Land) checkEmptyWaterMeshes(areas []groundImageArea) error {
	material, ok := l.source.WaterSource()
	if !ok || l.source.IsCaptureFog() || l.fullWater == nil || l.fullWater.source != material {
		return errors.New("Water mesh check lost the ordinary landscape material")
	}
	coast := l.fullWater.textures.coast.info
	atlas := terrain.Atlas{Width: int(coast.Width), Height: int(coast.Height)}
	if atlas.Width <= 0 || atlas.Height <= 0 {
		return errors.New("Water mesh check lacks its coast atlas")
	}
	count := 0
	err := visitGroundPlacements(areas, func(key image.Point, shifts []vec3) error {
		region := l.mapped.chunks[key]
		_, part, err := region.groundParts()
		if err != nil {
			return err
		}
		if part != nil || region.waterQuads != 0 || region.refs <= 0 || region.shift != shifts[0] || len(region.copies) != len(shifts)-1 {
			return errors.New("Water mesh check lost a live placement without water")
		}
		for i, c := range region.copies {
			if c.root == nil || c.shift != shifts[i+1] {
				return errors.New("Water mesh check lost a mapped copy")
			}
		}
		mesh, err := l.source.SpatialWaterRegion(groundRegionBounds(key), atlas)
		if err != nil {
			return err
		}
		if mesh.Quads != 0 || len(mesh.Indices) != 0 || len(mesh.Points) != 0 || len(mesh.UV) != 0 {
			return errors.New("Water source emits a mesh missing from mapped terrain")
		}
		count++
		return nil
	})
	if err != nil {
		return err
	}
	if count == 0 || count != len(l.mapped.chunks) {
		return errors.New("Water mesh check found incomplete or stale residency")
	}
	return nil
}

func (l *Land) checkEmptyWater(rec *currentWaterRecording, end bool) error {
	if _, err := waterGeometryOwner(rec, end); err != nil {
		return err
	}
	now, err := l.observeEmptyWater(rec)
	if err != nil {
		return err
	}

	if !end {
		target, err := l.waterConsumerTarget(l.fullWater)
		if err != nil || target != rec.target {
			return errors.Join(err, errors.New("Empty Water view changed its DRAW viewport"))
		}
	}
	if rec.emptyView == nil || *rec.emptyView != now || rec.geometry.attempted {
		return errors.New("Empty Water recording changed its camera, geometry or landscape")
	}
	return nil
}
