//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "river.h"
#include "plot_scene.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/userprofile"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"unsafe"
)

type riverState struct {
	height   *terrain.Relief
	holder   unsafe.Pointer
	corners  [4]*terrain.HeightPlot
	riverArt [4]bool
	flood    [4]string
	xy       [2]float32
	bias     float32
}

func (h *services) readRiver(p gamecore.Provider, x, y int) (riverState, error) {
	var s riverState
	grid, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return s, errors.New("river requires the active landscape")
	}
	var v C.x5_river_view
	var f C.x5_failure
	if C.x5_river_source(p.Handle, p.Base, C.int(x), C.int(y), &v, &f) == 0 {
		return s, errors.New(C.GoString(&f.text[0]))
	}
	s.height = grid
	s.holder = v.holder
	s.bias = float32(v.z_bias)
	s.xy = [2]float32{float32(v.plot_x) + float32(v.plot_size)*.5, float32(v.plot_y) - float32(v.plot_size)*.5}
	for i, row := range v.corners {
		if row.present == 0 {
			continue
		}
		q := row.height
		s.corners[i] = &terrain.HeightPlot{Kind: int(q.kind), DirectionWE: int(q.direction_we), DirectionNS: int(q.direction_ns), Water: q.water != 0, NorthRiver: q.north != 0, WestRiver: q.west != 0}
		s.riverArt[i] = row.river_art != 0
		if row.flood_texture != nil {
			v, err := h.codePage.Decode([]byte(C.GoString(row.flood_texture)))
			if err != nil {
				return s, err
			}
			s.flood[i] = v
		}
	}
	return s, nil
}
func (s *riverState) setFlood(r *terrain.RiverInstance) {
	var mask int
	var path string

	for j, i := range [4]int{1, 0, 3, 2} {
		if s.riverArt[i] {
			mask |= 1 << j
			path = s.flood[i]
		}
	}
	r.FloodCell = terrain.RiverFloodCell(mask, r.Choice.Rotation)
	if path != "" {
		r.FloodTexture = path
	}
}
func (s *riverState) position(r *terrain.RiverInstance) error {
	p := [3]float32{s.xy[0], s.xy[1], 0}
	z, err := s.height.HeightAt(p, true)
	if err != nil {
		return err
	}
	p[2] = z
	r.Root, r.Bias = p, s.bias
	return nil
}
func (h *services) initRiver(p gamecore.Provider, v *PlotVisual, ptr unsafe.Pointer) error {
	s, err := h.readRiver(p, v.X, v.Y)
	if err != nil {
		return err
	}
	if s.holder != ptr {
		return errors.New("SDK river backlink differs from active holder")
	}
	if v.river != nil {
		return nil
	}
	choice, err := s.height.ChooseRiver(v.X, v.Y, s.corners)
	if err != nil {
		return err
	}
	if choice == nil {
		return fmt.Errorf("SDK constructed river without any mask at %d,%d", v.X, v.Y)
	}
	r := &terrain.RiverInstance{Choice: *choice, Serial: v.Serial, At: terrain.ArtPoint{X: v.X, Y: v.Y}}
	s.setFlood(r)
	if err = s.position(r); err != nil {
		return err
	}
	v.Point = r.Root
	v.Positioned++
	v.river = r
	h.plots.cityRegionRevision++
	return nil
}

func (h *services) riverInstances() []terrain.RiverInstance {
	var out []terrain.RiverInstance
	for _, v := range h.plots.handles {
		if v.river != nil && !v.Hidden {
			out = append(out, *v.river)
		}
	}
	slices.SortFunc(out, func(a, b terrain.RiverInstance) int { return cmp.Compare(a.Serial, b.Serial) })
	return out
}

func withRiver(token C.uintptr_t, ptr unsafe.Pointer, floodOnly bool) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	v := h.plots.handles[ptr]
	if v == nil || v.Kind != C.X5_P_RIVER {
		return 0
	}
	s, err := h.readRiver(activeClient.Load().provider, v.X, v.Y)
	if err == nil && (s.holder != ptr || v.river == nil) {
		err = errors.New("river update reached detached holder")
	}
	if err == nil {
		if floodOnly {
			s.setFlood(v.river)
		} else {
			before := v.river.Root
			err = s.position(v.river)
			if err == nil {
				if !v.Hidden && before != v.river.Root {
					h.plots.cityRegionRevision++
				}
				v.Point = v.river.Root
				v.Positioned++
			}
		}
	}
	if err != nil {
		h.fail(err)
		return -1
	}
	h.entities.visualRevision++
	return 1
}

//export x5_river_flood
func x5_river_flood(t C.uintptr_t, p unsafe.Pointer) C.int { return withRiver(t, p, true) }

//export x5_river_position
func x5_river_position(t C.uintptr_t, p unsafe.Pointer) C.int { return withRiver(t, p, false) }

//export x5_river_rebuild
func x5_river_rebuild(token C.uintptr_t, x, y, heights, textures C.int) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	s, e := h.readRiver(activeClient.Load().provider, int(x), int(y))
	if e != nil {
		h.fail(e)
		return 0
	}
	current := h.plots.handles[s.holder]
	if current == nil || current.river == nil {
		h.fail(errors.New("river rebuild without an initialized symbol"))
		return 0
	}
	if heights != 0 {
		g, e := s.height.RebuildRiverPatch(int(x), int(y), s.corners, &current.river.Choice)
		if e != nil {
			h.fail(e)
			return 0
		}
		h.landscape = g
	}
	if heights != 0 || textures != 0 {
		h.entities.visualRevision++
	}
	return 1
}

//export x5_force_trees
func x5_force_trees(token C.uintptr_t, x, y C.int) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	if err := h.forceTreeOffsets(int(x), int(y)); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

func (h *services) forceTreeOffsets(cx, cy int) error {
	grid, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return errors.New("tree offsets outside a landscape")
	}
	w, sz := grid.PlotDimensions()
	if cx < 0 || cy < 0 || cx >= w || cy >= sz {
		return errors.New("tree offset outside canonical map")
	}
	row := sz - 1 - cy

	for _, at := range [4]terrain.ArtPoint{{X: cx, Y: row}, {X: cx + 1, Y: row}, {X: cx + 1, Y: row + 1}, {X: cx, Y: row + 1}} {
		values := h.plots.tiles.cells[tileCell{at: at}]
		for i := range values {
			if values[i].Family == terrain.TreeTile {
				values[i].ForceTreeOffsets = true
			}
		}
	}
	h.entities.visualRevision++
	return nil
}

func BindRenderQuality(p gamecore.Provider, q int32) error {
	if e := Check(p); e != nil {
		return e
	}
	activeClient.Load().host.plots.renderQuality = &q
	return nil
}
func (h *services) captureRivers(p gamecore.Provider, s *terrain.Surface, anchors []terrain.ArtPoint) (*terrain.Surface, error) {
	rows := h.riverInstances()

	if !h.plots.live {
		if _, ok := h.landscape.(*terrain.Relief); !ok {
			return s, nil
		}
		for _, at := range anchors {
			if !s.RiverExposed(at) {
				continue
			}
			st, e := h.readRiver(p, at.X, at.Y)
			if e != nil {
				return nil, e
			}
			choice, e := st.height.ChooseRiver(at.X, at.Y, st.corners)
			if e != nil {
				return nil, e
			}
			if choice == nil {
				return nil, fmt.Errorf("SDK river mask at %v has no edges", at)
			}
			r := terrain.RiverInstance{At: at, Choice: *choice}
			st.setFlood(&r)
			if e = st.position(&r); e != nil {
				return nil, e
			}
			rows = append(rows, r)
		}
	}
	if len(rows) == 0 {
		return s, nil
	}
	var v C.x5_river_material
	var f C.x5_failure
	if C.x5_river_art(p.Handle, p.Base, &v, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	q := int32(userprofile.DefaultRenderQuality)
	if h.plots.renderQuality != nil {
		q = *h.plots.renderQuality
	}
	normal := v.normal_medium
	if q == 0 {
		normal = v.normal
	}
	art := terrain.RiverArt{}
	for _, field := range []struct {
		src *C.char
		dst *string
	}{{v.base, &art.Base}, {normal, &art.Normal}, {v.flood, &art.Flood}, {v.mask, &art.Mask}} {
		var err error
		*field.dst, err = h.codePage.Decode([]byte(C.GoString(field.src)))
		if err != nil {
			return nil, err
		}
	}
	return s.WithRivers(rows, art), nil
}
