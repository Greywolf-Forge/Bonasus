//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "wall_rng.h"
#include "wall.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/save"
	"bonasusx5/internal/terrain"
	"errors"
	"math"
	"slices"
)

type wallTemplate struct {
	ref      nap.AssetRef
	geometry presentation.WallTemplate
	shape    *nap.RestShape
}

func (h *services) wallTemplate(path string) (wallTemplate, error) {
	if prior, ok := h.walls.templates[path]; ok {
		return prior, nil
	}
	file, selector, e := nap.BuilderReference(path)
	if e != nil {
		return wallTemplate{}, e
	}
	rig, ref, e := nap.LoadRig(h.catalog, file)
	if e != nil {
		return wallTemplate{}, e
	}
	shape, t, e := terrain.BuilderGeometry(rig, selector)
	if e != nil {
		return wallTemplate{}, e
	}
	result := wallTemplate{ref: ref, geometry: t, shape: shape}
	if h.walls.templates == nil {
		h.walls.templates = make(map[string]wallTemplate)
	}
	h.walls.templates[path] = result
	return result, nil
}

func (s *wallState) reserveSerial() (uint64, error) {
	if s.serial == math.MaxUint64 {
		return 0, errors.New("wall entity identity exhausted")
	}
	s.serial++
	return s.serial, nil
}
func (h *services) buildWallGroup(p gamecore.Provider, owner, city int32, lines []save.WallLine, motion presentation.WallMotion, r *terrain.Relief, src presentation.WallPathSources) (terrain.WallGroup, error) {
	id, e := h.walls.reserveSerial()
	if e != nil {
		return terrain.WallGroup{}, e
	}
	group := terrain.WallGroup{Serial: id, Owner: owner, City: city, Clock: presentation.NewWallClock(motion)}
	if len(lines) == 0 {
		return group, nil
	}
	art := &terrain.WallArt{PlotSize: r.PlotSize(), Sun: r.SunlightPath()}
	for _, v := range []struct {
		tag  string
		path *string
	}{{"ART_GREAT_WALL_SEGMENT", &art.Segment}, {"ART_GREAT_WALL_POST", &art.Post}, {"ART_GREAT_WALL_SHADOW_TEXTURE", &art.Shadow}} {
		*v.path, e = MiscPath(p, v.tag)
		if e != nil {
			return group, e
		}
	}
	sun, ok := h.walls.lights[art.Sun]
	if !ok {
		sun, e = nap.StaticLights(h.catalog, art.Sun)
		if e != nil {
			return group, e
		}
		if h.walls.lights == nil {
			h.walls.lights = make(map[string]nap.StaticLightRig)
		}
		h.walls.lights[art.Sun] = sun
	}
	segment, e := h.wallTemplate(art.Segment)
	if e != nil {
		return group, e
	}
	post, e := h.wallTemplate(art.Post)
	if e != nil {
		return group, e
	}
	art.Prototype, art.SegmentRef, art.PostRef, art.Light = segment.shape, segment.ref, post.ref, sun
	normalize := func(v [3]float32) ([3]float32, error) { return src.Unwrap(v, [3]float32{}) }
	for _, line := range lines {
		off, e := presentation.OffsetGreatWallPath(presentation.WallPath{Points: line.Points, Closed: line.Closed})
		if e != nil {
			return group, e
		}
		body := terrain.WallBody{Art: art}
		if body.Parent, e = h.walls.reserveSerial(); e != nil {
			return group, e
		}
		if body.Shadow, e = h.walls.reserveSerial(); e != nil {
			return group, e
		}
		body.Beam, e = presentation.MakeWallShadow(off, sun.Direction)
		if e != nil {
			return group, e
		}

		parts, e := func() ([]presentation.WallPart, error) {
			var f C.x5_failure
			rng := C.x5_city_rng_new(p.Handle, p.Base, &f)
			if rng == nil {
				return nil, errors.New(C.GoString(&f.text[0]))
			}
			defer C.x5_city_rng_drop(rng)
			builder := presentation.WallBuilderSources{WorldUp: [3]float32{0, 0, 1}, ResetRotation: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Normalize: normalize, Draw: func(n uint16) (uint16, error) {
				var x C.ushort
				if C.x5_city_rng_draw(rng, C.ushort(n), &x, &f) == 0 {
					return 0, errors.New(C.GoString(&f.text[0]))
				}
				body.SDKDraws++
				return uint16(x), nil
			}}
			return presentation.BuildWallParent(off, art.PlotSize, segment.geometry, post.geometry, builder)
		}()
		if e != nil {
			return group, e
		}
		body.Batches, e = terrain.JoinWallParts(parts, segment.shape, post.shape)
		if e != nil {
			return group, e
		}
		group.Lines = append(group.Lines, body)
	}
	return group, nil
}
func (h *services) syncWallArchive() error { return h.updateWallArchive(true) }
func (h *services) updateWallArchive(saving bool) error {
	s := &h.walls
	for i := len(s.groups) - 1; i >= 0; i-- {
		motion := s.groups[i].Clock.Read()
		if !saving && motion.Phase != presentation.WallRetired {
			continue
		}
		if e := s.archive.SetMotion(i, motion.Phase, motion.Height); e != nil {
			return e
		}
		if motion.Phase == presentation.WallRetired {
			if e := s.archive.EraseRetiredGroup(i); e != nil {
				return e
			}
			rows := slices.Clone(s.groups)
			s.groups = slices.Delete(rows, i, i+1)
			h.entities.visualRevision++
		}
	}
	return nil
}

func (h *services) wallLandscape() (r *terrain.Relief, src presentation.WallPathSources, err error) {
	r, ok := h.landscape.(*terrain.Relief)
	if !ok || r == nil || h.plots.fog == nil {
		return nil, src, errors.New("Great Wall requires the active graphical relief and plot map")
	}
	wx, wy := h.plots.fog.Wrapping()
	src, err = r.WallTerrain(wx, wy, h.markPlotTexture)
	return
}

func (h *services) loadWallModels(p gamecore.Provider) error {
	s := &h.walls
	if !h.plots.live || (s.restored && len(s.pending) == 0) {
		return nil
	}
	if s.loading {
		return errors.New("Great Wall manager reentered graphical initialization")
	}
	s.loading = true
	defer func() { s.loading = false }()
	if !s.restored {
		err := s.restoreGroups(func(i int, row save.WallGroup) (terrain.WallGroup, error) {
			r, src, err := h.wallLandscape()
			if err != nil {
				return terrain.WallGroup{}, err
			}
			lines, _, err := s.archive.Geometry(i)
			if err != nil {
				return terrain.WallGroup{}, err
			}
			return h.buildWallGroup(p, row.Owner, row.City, lines, presentation.WallMotion{Phase: row.Phase, Height: row.Height}, r, src)
		})
		if err != nil {
			return err
		}
	}
	for len(s.pending) != 0 {
		req := s.pending[0]
		var f C.x5_failure
		if C.x5_replay_wall(p.Handle, p.Base, C.uintptr_t(activeClient.Load().token), C.uintptr_t(req.sdk), C.int32_t(req.Owner), C.int32_t(req.City), &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		s.pending[0] = WallRequest{}
		s.pending = s.pending[1:]
	}
	s.pending = nil
	return nil
}

func (s *wallState) restoreGroups(build func(int, save.WallGroup) (terrain.WallGroup, error)) error {
	before := s.serial
	rows := s.archive.Groups()
	groups := make([]terrain.WallGroup, len(rows))
	for i, row := range rows {
		var err error
		groups[i], err = build(i, row)
		if err != nil {
			s.serial = before
			return err
		}
	}
	s.groups, s.restored = groups, true
	return nil
}

func (s *wallState) sinkClocks(owner, city int32) {
	for _, group := range s.groups {
		if group.Owner == owner && group.City == city {
			group.Clock.Sink()
		}
	}
}

func (h *services) changeWall(p gamecore.Provider, r WallRequest) error {
	s := &h.walls
	if s.changing {
		return errors.New("Great Wall manager reentered a graphical change")
	}
	s.changing = true
	defer func() { s.changing = false }()
	if s.opaque {
		return errors.New("Great Wall group mutation requires the active Sign/Line interface layout")
	}
	owner, city := int32(r.Owner), int32(r.City)
	if !r.Add {
		if err := h.syncWallArchive(); err != nil {
			return err
		}
		s.archive.Sink(owner, city)
		s.sinkClocks(owner, city)
		return nil
	}
	if r.TraceError != "" {
		return errors.New(r.TraceError)
	}
	relief, src, err := h.wallLandscape()
	if err != nil {
		return err
	}
	paths, err := presentation.MakeGreatWallPath(r.Border, src)
	if err != nil {
		return err
	}
	lines := make([]save.WallLine, len(paths))
	for i, line := range paths {
		lines[i] = save.WallLine{Points: line.Points, Closed: line.Closed}
	}
	border := make([][3]int32, len(r.Border))
	for i, v := range r.Border {
		border[i] = [3]int32{int32(v.X), int32(v.Y), int32(v.Incoming)}
	}
	m := presentation.WallMotion{Phase: presentation.WallRising, Height: -40}
	before := s.serial
	group, err := h.buildWallGroup(p, int32(r.Owner), int32(r.City), lines, m, relief, src)
	if err != nil {
		s.serial = before
		return err
	}
	if err = h.syncWallArchive(); err != nil {
		s.serial = before
		return err
	}
	archive := s.archive
	if archive == nil {
		archive = new(save.WallArchive)
	}
	if err = archive.ReplaceCityGroup(owner, city, m.Phase, m.Height, lines, border); err != nil {
		s.serial = before
		return err
	}
	s.archive = archive
	s.sinkClocks(owner, city)

	next := make([]terrain.WallGroup, len(s.groups), len(s.groups)+1)
	copy(next, s.groups)
	s.groups = append(next, group)
	h.entities.visualRevision++
	return nil
}
