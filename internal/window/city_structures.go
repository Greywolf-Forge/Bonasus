//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"
import (
	"bonasusx5/internal/citylayout"
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"fmt"
	"math"
	"slices"
	"sort"
)

type CityStructureReport struct {
	Serial                                 uint64
	Name                                   string
	BodyClass                              int
	Generics, Buildings, Shapes, Triangles int
	Art                                    []string
	MaterialGaps                           []string                    `json:",omitempty"`
	Missing, Partial                       []string                    `json:",omitempty"`
	Wall                                   *citylayout.GateReport      `json:",omitempty"`
	PendingBuilders                        []citylayout.PendingBuilder `json:",omitempty"`
	Issue                                  string                      `json:",omitempty"`
}
type preparedCityStructure struct {
	input *lsystem.CitySources
	model *citylayout.Scene
	issue string
}
type CityStructures struct {
	repo citylayout.Repository
	city map[uint64]*preparedCityStructure
	cuts []cityCutSet
}
type nativeCityStructure struct {
	fogState                 *currentMapFogState
	light                    *preparedLight
	secondary                []*currentRigidLight
	prepared                 *preparedCityStructure
	figure                   spatialFigure
	motions                  []cityPartAnimation
	fog                      *C.x5_texture
	report                   CityStructureReport
	incomplete               bool
	visibilityKnown, visible bool
}

func cityBodyShader(g nap.CityShape, shadow bool, sp *spatialPart, fw, fh int) (string, int, error) {
	sh := g.Shape
	cull, err := spatialBodyRaster(sh, shadow)
	if err != nil {
		return "", 0, err
	}
	if !g.LocalEffects && len(sh.TextureFiles) > 5 && sh.TextureFiles[5] != "" {
		active := *sh
		active.TextureFiles = slices.Clone(sh.TextureFiles)
		active.TextureFiles[5] = ""
		sh = &active
	}

	if shadow {
		if !currentRigidSpecularQualified(sh) {
			return "", 0, fmt.Errorf("unbound specular shadow")
		}
		code, slot, err := sceneMaterialShader(sh, cull)
		if err != nil {
			return "", 0, err
		}
		return emitMapSpatialAt(code, fw, fh, false, false, true, "", "", false, "VERTEX"), slot, nil
	}
	return citySunShader(sh, sp, cull, fw, fh)
}

func cityBodyClass(settings *presentation.EngineSettings) (int, error) {
	var v [1]int32
	if _, err := settings.Integers("CityBucket", v[:]); err != nil {
		return 0, err
	}
	switch v[0] {
	case 0:
		return 0x10, nil
	case 1:
		return 0x04, nil
	}
	return 0, fmt.Errorf("invalid CityBucket %d", v[0])
}

func (l *Land) makeCityStructure(src *preparedCityStructure, class int) (native *nativeCityStructure, err error) {
	n := &nativeCityStructure{prepared: src, light: l.window.textures.light, report: CityStructureReport{BodyClass: class, Serial: src.input.Serial, Name: src.input.Context.NameKey, Issue: src.issue}}
	if src.model == nil {
		return n, nil
	}
	m := src.model
	n.report.Generics, n.report.Buildings = m.Generics, m.Buildings
	n.report.Missing, n.report.Partial = m.Missing, m.Partial
	n.report.PendingBuilders = m.Pending
	n.report.Wall = m.Wall
	defer func() {
		if err != nil {
			n.figure.release(l.window, true)
		}
	}()
	u := l.units
	included := map[string]bool{}
	for _, part := range m.Parts {
		if part.Path != "" && !included[part.Path] {
			included[part.Path] = true
			n.report.Art = append(n.report.Art, part.Path)
		}
		if part.Source.MotionIssue != "" {
			n.report.Partial = append(n.report.Partial, part.Path+": "+part.Source.MotionIssue)
			n.incomplete = true
		}
		var anim cityPartAnimation
		for j, geometry := range part.Source.Shapes {
			if geometry.Hidden {
				continue
			}
			shape := geometry.Shape
			if len(shape.Data.Vertices) == 0 || len(shape.Data.TriangleIndices) == 0 {
				continue
			}
			world, e := cityShapeTransform(src.input, part.Local, geometry.Local)
			if e != nil {
				return nil, e
			}
			shape, e = l.window.sceneShaderView(shape)
			if e != nil {
				return nil, fmt.Errorf("%s: %w", part.Path, e)
			}
			sp := spatialPart{bodyClass: class}
			if !part.Source.Shadow {
				shape = citySunView(shape)
			}
			geometry.Shape = shape
			code, slot, e := cityBodyShader(geometry, part.Source.Shadow, &sp, u.fogWidth, u.fogHeight)
			if e != nil {

				n.incomplete = true
				n.report.MaterialGaps = append(n.report.MaterialGaps, fmt.Sprintf("%s::%s: %v", part.Path, shape.Name, e))
				continue
			}

			var tex cachedTexture
			if slot >= 0 {
				tex, e = l.window.loadModelTexture(part.Art.Source.Path, shape.TextureFiles[slot])
				if e != nil {
					return nil, fmt.Errorf("%s::%s: %w", part.Path, shape.Name, e)
				}
			}
			code, layers, e := l.window.loadSceneLayers(part.Art.Source.Path, shape, &sp, code)
			if e != nil {
				return nil, e
			}
			sp.points = make([][3]float32, len(shape.Data.Vertices))
			l.placeCityVertices(sp.points, shape.Data.Vertices, world, src.input.PlotSize)
			n.figure.parts = append(n.figure.parts, sp)
			current := &n.figure.parts[len(n.figure.parts)-1]
			if e = l.createSpatialPart(shape, current, tex, code, slot); e != nil {
				return nil, fmt.Errorf("%s::%s: %w", part.Path, shape.Name, e)
			}
			if e = layers.bind(l.window, current, shape); e != nil {
				return nil, fmt.Errorf("%s::%s: %w", part.Path, shape.Name, e)
			}
			if current.currentLight != nil {
				rows, normalize, err := nap.FixedFunctionNormalRows(world)
				if err != nil {
					return nil, fmt.Errorf("%s::%s: %w", part.Path, shape.Name, err)
				}
				if err = l.bindSceneSun(current, shape, rows, normalize); err != nil {
					return nil, fmt.Errorf("%s::%s: %w", part.Path, shape.Name, err)
				}
				if current.currentLight.specularProgram {
					n.secondary = append(n.secondary, current.currentLight)
				}
			}
			n.report.Shapes++
			n.report.Triangles += len(shape.Data.TriangleIndices) / 3
			if geometry.Moving() {
				if anim.motion == nil {
					anim.motion, anim.root = part.Source.NewMotion(l.particleProcess), part.Local
				}
				anim.shapes = append(anim.shapes, cityAnimatedShape{
					source: j, part: len(n.figure.parts) - 1, slot: slot, material: shape, world: world,
				})
			}
		}
		if anim.motion != nil {
			n.motions = append(n.motions, anim)
		}
	}
	return n, nil
}

func (n *nativeCityStructure) setDisplayed(s *scene, visible bool) {
	if n.visibilityKnown && n.visible == visible {
		return
	}
	for i := range n.figure.parts {
		part := &n.figure.parts[i]
		if part.visible != visible {
			s.set(part.node, "set_visible", visible)
			part.visible = visible
		}
	}
	n.visible, n.visibilityKnown = visible, true
}

func cityBodyDisplayed(mask presentation.RenderMask, displayed bool) bool {
	return displayed && mask.Shows(0x200008) && mask&0xc0 != 0
}

func (l *Land) PrepareCityLayouts(owner *CityStructures, rows []presentation.WorldCity, clocks *presentation.CityEntityTimes, random *graphicscrt.Stream) error {
	l.spatial.cities = owner
	if len(rows) == 0 && owner.city == nil {
		return nil
	}
	if owner.city == nil {
		pool, err := l.window.SharedGeometryResidency()
		if err != nil {
			return err
		}
		profile, err := pool.SkinCPUProjection()
		if err != nil {
			return err
		}
		owner.city = make(map[uint64]*preparedCityStructure)
		owner.repo.Catalog = l.window.textures.catalog
		owner.repo.SkinCPU = profile
	}
	for id := range owner.city {
		if _, ok := clocks.Read(id); !ok {
			owner.clearCuts(id)
			delete(owner.city, id)
		}
	}
	var dirty []presentation.WorldCity
	for _, r := range rows {

		if _, alive := clocks.Read(r.Serial); !alive {
			continue
		}
		old := owner.city[r.Serial]
		if r.Layout != nil && (old == nil || old.input != r.Layout) {
			dirty = append(dirty, r)
		}
	}
	sort.SliceStable(dirty, func(i, j int) bool { return dirty[i].LayoutOrder < dirty[j].LayoutOrder })
	for _, row := range dirty {
		old := owner.city[row.Serial]
		var previous *citylayout.Scene
		if old != nil {
			previous = old.model
		}
		in := row.Layout
		owner.clearCuts(row.Serial)
		circles := l.spatialCircles([2]float32{in.BodyOrigin[0], in.BodyOrigin[1]}, citylayout.QueryRadius(in.PlotSize), 2)
		model, e := owner.repo.Generate(in, l.source, random, circles, previous, func(c lsystem.Circle) error { return owner.addCut(row.Serial, in.BodyOrigin, c) })
		prepared := &preparedCityStructure{input: in, model: model}
		if e != nil {
			prepared.issue = e.Error()
		}
		owner.city[row.Serial] = prepared
	}
	return nil
}

func (l *Land) SetCityStructures(owner *CityStructures, rows []presentation.WorldCity, mask presentation.RenderMask, clocks *presentation.CityEntityTimes) ([]lsystem.CityLayoutResult, error) {
	if len(rows) == 0 && owner.city == nil {
		return nil, nil
	}
	if l.units == nil {
		return nil, fmt.Errorf("city layout has no common World3D")
	}
	class, err := cityBodyClass(l.window.engine)
	if err != nil {
		return nil, err
	}
	u := l.units
	if u.structures == nil {
		u.structures = make(map[uint64]*nativeCityStructure)
	}
	live := make(map[uint64]bool, len(rows))
	var results []lsystem.CityLayoutResult
	var reports []CityStructureReport
	if _, err := l.syncSpatialFog(l.source); err != nil {
		return nil, err
	}
	s := scene{w: l.window}
	for _, row := range rows {
		prepared := owner.city[row.Serial]
		if prepared == nil {
			continue
		}
		live[row.Serial] = true
		n := u.structures[row.Serial]
		if n == nil || n.prepared != prepared || n.report.BodyClass != class || n.needsSun(l.window.textures.light) {
			next, e := l.makeCityStructure(prepared, class)
			if e != nil {
				return nil, e
			}
			if n != nil {
				n.figure.release(l.window, true)
			}
			n = next
			u.structures[row.Serial] = n
			if prepared.issue == "" {
				results = append(results, lsystem.CityLayoutResult{
					Source: prepared.input, Buildings: prepared.model.BuildingPoints,
					Complete: !n.incomplete && len(prepared.model.Partial) == 0 && len(prepared.model.Pending) == 0,
				})
			}
		}
		clk, ok := clocks.Read(row.Serial)
		n.setDisplayed(&s, cityBodyDisplayed(mask, ok && clk.Displayed))
		for i := range n.figure.parts {
			sp := &n.figure.parts[i]
			if n.fogState != u.fogState && sp.mesh != nil {
				if err := l.bindUnitMapFog(sp, [3]float32{}); err != nil {
					return nil, fmt.Errorf("City map fog: %w", err)
				}
			}
		}
		if err := l.projectFigureImages(&n.figure, row.X, row.Y); err != nil {
			return nil, err
		}
		n.fog, n.fogState = u.fog, u.fogState
		reports = append(reports, n.report)
	}
	for id, n := range u.structures {
		if !live[id] {
			n.figure.release(l.window, true)
			delete(u.structures, id)
		}
	}
	l.report.CityStructures = reports
	return results, s.err
}

type cityCutSet struct {
	serial uint64
	body   nap.SpatialBody
}

func (s *CityStructures) clearCuts(id uint64) {
	for i, v := range s.cuts {
		if v.serial == id {
			s.cuts = slices.Delete(s.cuts, i, i+1)
			return
		}
	}
}

func (s *CityStructures) addCut(id uint64, at [3]float32, c lsystem.Circle) error {
	if c.Kind != 7 || c.Radius < 0 {
		return fmt.Errorf("invalid city spatial cut %+v", c)
	}
	r := math.Hypot(float64(c.Center[0])-float64(at[0]), float64(c.Center[1])-float64(at[1])) + float64(c.Radius)
	if !(r < math.MaxFloat32) {
		return fmt.Errorf("invalid city spatial bound %g", r)
	}
	if len(s.cuts) == 0 || s.cuts[len(s.cuts)-1].serial != id {
		s.cuts = append(s.cuts, cityCutSet{serial: id, body: nap.SpatialBody{Bound: lsystem.SceneBound{Center: at}}})
	}
	b := &s.cuts[len(s.cuts)-1].body
	b.Bound.Radius = max(b.Bound.Radius, math.Nextafter32(float32(r), math.MaxFloat32))
	b.Circles = append(b.Circles, c)
	return nil
}
