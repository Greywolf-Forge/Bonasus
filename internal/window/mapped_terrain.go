//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
	"image"
	"math"
)

const groundRegionSide = 4

type mappedTerrain struct {
	chunks  map[image.Point]*groundRegion
	areas   []groundImageArea
	lead    image.Point
	sampled bool
	frame   *presentation.WorldFrame
}
type MappedTerrainReport struct {
	Regions, RegionImages, Triangles, Draws int
	Builds, Retires, Reuses                 uint64
}

func groundRegionBounds(key image.Point) image.Rectangle {
	first := key.Mul(groundRegionSide)
	return image.Rectangle{Min: first, Max: first.Add(image.Pt(groundRegionSide, groundRegionSide))}
}

func (l *Land) retainGround(previous *Land) error {
	if l.mapped == nil || previous.mapped == nil {
		return nil
	}
	r, old := l.report.MappedTerrain, previous.report.MappedTerrain
	r.Builds, r.Reuses, r.Retires = old.Builds, old.Reuses, old.Retires
	if !l.source.SameGroundAssets(previous.source) {
		r.Retires += uint64(len(previous.mapped.chunks))
		return nil
	}
	if err := l.retainWaterTargets(previous); err != nil {
		return err
	}

	if l.mapFogState == nil {
		l.mapFogState, l.mapFog = previous.mapFogState, previous.mapFog
	}
	fog, err := l.prepareMapFog(l.source)
	if err != nil {
		return err
	}
	sameFog := fog == previous.mapFogState
	l.report.Textures = append(l.report.Textures, previous.report.Textures...)
	l.report.Details = append(l.report.Details, previous.report.Details...)
	if l.report.Grid && previous.report.Grid {
		l.report.GridTextures = append(l.report.GridTextures, previous.report.GridTextures...)
	}
	if oldWater := previous.report.Water; oldWater != nil {
		water := *oldWater
		water.Patches, water.SuppressedWavePatches = 0, 0
		l.report.Water = &water
	}
	for key, p := range previous.mapped.chunks {
		if !l.source.SameGroundPlots(previous.source, groundRegionBounds(key)) {
			r.Retires++
			continue
		}
		if !sameFog && len(p.ground.parts) > 0 {
			if e := l.rebindGroundFog(p.plotPatch, fog); e != nil {
				return e
			}
		}
		if previous.report.Grid != l.report.Grid {
			if err := l.bindGroundGrid(p, l.report.Grid); err != nil {
				return err
			}
		}
		l.mapped.chunks[key] = p
		delete(previous.mapped.chunks, key)
		l.accountGround(p, 1)
		r.Reuses++
	}
	if len(previous.mapped.chunks) == 0 {
		l.mapped.areas = previous.mapped.areas
		l.mapped.lead = previous.mapped.lead
		l.mapped.sampled = previous.mapped.sampled
	}
	return l.rebindFullWaterRegions()
}

func (l *Land) rebindGroundFog(p *plotPatch, fog *currentMapFogState) error {
	for i := range p.ground.parts {
		if err := l.bindSpatialMapFog(&p.ground.parts[i], fog, fog.frame); err != nil {
			return err
		}
	}
	return nil
}

func regionKeys(anchors image.Rectangle) image.Rectangle {
	if anchors.Empty() {
		return image.Rectangle{}
	}
	return image.Rect(anchors.Min.X/groundRegionSide, anchors.Min.Y/groundRegionSide, (anchors.Max.X-1)/groundRegionSide+1, (anchors.Max.Y-1)/groundRegionSide+1)
}

func groundPanLead(prev *presentation.WorldFrame, next presentation.WorldFrame, plot float64) (lead image.Point) {
	if prev == nil || !prev.PhysicalMain || !next.PhysicalMain || prev.Orthographic || next.Orthographic ||
		prev.FlightMouse || next.FlightMouse || prev.CameraRequestSerial != next.CameraRequestSerial ||
		prev.Width != next.Width || prev.Height != next.Height || prev.Right != next.Right || prev.Forward != next.Forward || !(plot > 0) {
		return
	}
	x, y := next.Target[0]-prev.Target[0], next.Target[1]-prev.Target[1]
	if math.Hypot(x, y) > boundPanPlots*plot {
		return
	}
	for i, axis := range []*int{&lead.X, &lead.Y} {
		d := next.Target[i] - prev.Target[i]
		if math.Abs(d) >= plot/2 {
			*axis = int(math.Copysign(1, d))
		}
	}
	return
}

func leadingGroundArea(areas []groundImageArea, lead, grid image.Point) []groundImageArea {
	if len(areas) != 1 || lead == (image.Point{}) {
		return areas
	}
	a := areas[0]

	limit := regionKeys(image.Rectangle{Max: grid.Add(image.Pt(1, 1))})
	a.keys = a.keys.Union(a.keys.Add(lead)).Intersect(limit)
	return []groundImageArea{a}
}

func installedGroundAreas(previous []groundImageArea, frame presentation.WorldFrame, h *terrain.Relief, images []terrain.CameraImage, lead image.Point, sampled bool) ([]groundImageArea, bool) {
	pan := groundPanEnabled(frame)
	if !pan || len(images) != 1 {
		return projectGroundFootprint(previous, frame, h, images, pan)
	}
	grid, plot := h.PlotGrid(), float64(h.PlotSize())
	floor, ceiling := h.CaptureHeightRange()
	query := images[0].Frame
	anchors := query.TerrainAnchors(grid, plot, float64(floor), float64(ceiling))
	if anchors.Empty() {
		return nil, len(previous) == 0
	}
	base := groundImageArea{regionKeys(anchors), cameraImageShift(frame, query, plot)}
	area := leadingGroundArea([]groundImageArea{base}, lead, grid)[0]
	pad := 1
	if sampled {

		pad = groundRegionSide
		anchors = anchors.Union(anchors.Add(lead.Mul(sampledPanPlots - pad)))
	}
	fringe := anchors.Inset(-pad).Intersect(image.Rectangle{Max: grid.Add(image.Pt(1, 1))})
	area.keys = area.keys.Union(regionKeys(fringe))
	if len(previous) == 1 && previous[0] == area {
		return previous, true
	}
	return []groundImageArea{area}, false
}

func groundPanEnabled(f presentation.WorldFrame) bool {
	return silvestris.GPU() && f.PhysicalMain && !f.Orthographic && !f.FlightMouse
}

func (m *mappedTerrain) panLead(frame presentation.WorldFrame, plot float64) image.Point {
	prev := m.frame
	if prev == nil || (prev.Target == frame.Target && prev.Eye == frame.Eye &&
		prev.Right == frame.Right && prev.Forward == frame.Forward && prev.Up == frame.Up &&
		prev.Width == frame.Width && prev.Height == frame.Height && prev.CameraRequestSerial == frame.CameraRequestSerial &&
		frame.PhysicalMain && !frame.Orthographic && !frame.FlightMouse) {
		return m.lead
	}
	return groundPanLead(m.frame, frame, plot)
}

func (l *Land) syncGround(frame presentation.WorldFrame, h *terrain.Relief, images []terrain.CameraImage) error {
	m := l.mapped
	var lead image.Point
	if silvestris.GPU() && len(images) == 1 {
		lead = m.panLead(frame, float64(h.PlotSize()))
	}
	m.sampled = l.stageHeavyUnits()
	areas, same := installedGroundAreas(m.areas, frame, h, images, lead, m.sampled)
	if len(areas) == 0 {
		lead = image.Point{}
	}
	m.lead = lead
	if same && (len(areas) > 0 || len(m.chunks) == 0) {
		return nil
	}
	err := visitGroundPlacements(areas, func(key image.Point, shifts []vec3) error {
		p := m.chunks[key]
		if p == nil {
			patch, err := l.buildGroundRegion(l.source, groundRegionBounds(key), mappedGroundLayer, l.report.HeightSource.SampleStep)
			if err != nil {
				return err
			}
			p = &groundRegion{plotPatch: patch}
			m.chunks[key] = p
			l.report.MappedTerrain.Builds++
		} else {
			l.accountGround(p, -1)
		}
		if err := p.place(l, shifts); err != nil {
			return err
		}
		l.accountGround(p, 1)
		return nil
	})
	if err != nil {
		return err
	}
	for key, p := range m.chunks {
		if groundImageContains(areas, key) {
			continue
		}
		l.accountGround(p, -1)
		p.release(l.window)
		delete(m.chunks, key)
		l.report.MappedTerrain.Retires++
	}
	previous := m.areas
	m.areas = areas
	if hasExtraImage(previous) || hasExtraImage(areas) {
		if err := l.projectCultureImages(); err != nil {
			m.areas = previous
			return err
		}
	}

	return l.animateTileArt(0)
}

func (l *Land) accountGround(p *groundRegion, sign int) {
	r := l.report.MappedTerrain
	r.Regions += sign
	drawn := sign * (1 + len(p.copies))
	r.RegionImages += drawn
	r.Draws += drawn * len(p.ground.parts)
	r.Triangles += drawn * (p.ground.report.Triangles + 2*p.waterQuads)
	l.report.Quads += sign * p.quads
	l.report.Patches += sign * p.patches
	l.report.DrawCalls += drawn * len(p.ground.parts)
	if w := l.report.Water; w != nil {
		w.Patches += sign * p.waterQuads
		w.SuppressedWavePatches += sign * p.suppressed
	}
}

func (l *Land) fitDisclosed() {
	f := l.source.Fog()
	size := f.Size()
	low, high := size, image.Pt(-1, -1)
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if state, _ := f.AtPlot(x, y); state == 0 {
				continue
			}
			low.X, low.Y = min(low.X, x), min(low.Y, y)
			high.X, high.Y = max(high.X, x), max(high.Y, y)
		}
	}
	if high.X < 0 {
		low, high = image.Point{}, size.Sub(image.Pt(1, 1))
	}
	x0, y0 := float32(low.X), float32(size.Y-1-high.Y)
	x1, y1 := float32(high.X+1), float32(size.Y-low.Y)
	width, height := float32(l.viewport[0]), float32(l.viewport[1])
	l.scale = min(width/(x1-x0+2), height/(y1-y0+2))
	l.x = width*.5 - (x0+x1)*.5*l.scale
	l.y = height*.5 - (y0+y1)*.5*l.scale
}
