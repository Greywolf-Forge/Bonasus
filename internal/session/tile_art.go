//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "tile_art.h"
*/
import "C"

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"slices"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/terrain"
)

type tileCell struct {
	at   terrain.ArtPoint
	plot bool
}
type tileArtStore struct {
	cells  map[tileCell][]terrain.TileInstance
	pieces map[[3]int][]terrain.ArtModel
	waves  map[int][]string
}

func (h *services) featureModels(p gamecore.Provider, a terrain.TileInstance) ([]terrain.ArtModel, error) {
	store := &h.plots.tiles
	id := [3]int{a.Feature, a.Variety, a.Mask}
	if models, ok := store.pieces[id]; ok {
		return models, nil
	}
	var rows *C.x5_art_model
	var count C.int
	var f C.x5_failure
	if C.x5_art_piece(p.Handle, p.Base, C.int(a.Feature), C.int(a.Variety), C.int(a.Mask), &rows, &count, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_art_models_drop(rows)
	models := make([]terrain.ArtModel, int(count))
	for i, row := range unsafe.Slice(rows, int(count)) {
		path, err := h.codePage.Decode([]byte(C.GoString(row.path)))
		if err != nil {
			return nil, err
		}
		if path == "" || row.rotation < 0 || row.rotation > 3 {
			return nil, fmt.Errorf("invalid tile model for feature %d, variety %d, mask %d", a.Feature, a.Variety, a.Mask)
		}
		models[i] = terrain.ArtModel{Path: path, Rotation: int(row.rotation), Animated: row.animated != 0, RiverArt: row.river_art != 0}
	}
	store.pieces[id] = models
	return models, nil
}
func (h *services) waveModels(shape int) ([]string, error) {
	if paths, ok := h.plots.tiles.waves[shape]; ok {
		return paths, nil
	}
	var paths []string
	for i := 1; ; i++ {
		path := fmt.Sprintf("Art/Terrain/waves/CoastWave%d_%02d.nif", shape, i)
		r, _, err := h.catalog.Open(path)
		if errors.Is(err, fs.ErrNotExist) {
			break
		}
		if err != nil {
			return nil, err
		}
		if err = r.Close(); err != nil {
			return nil, err
		}
		paths = append(paths, path)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("missing first CoastWave%d model in active assets", shape)
	}
	h.plots.tiles.waves[shape] = paths
	return paths, nil
}
func (h *services) chooseTileModel(p gamecore.Provider, area terrain.ArtNeighborhood, a *terrain.TileInstance) error {
	x, y := a.At.X, a.At.Y
	if a.Family == terrain.WaveTile {
		if area.WrapX && x == area.Width {
			x = 0
		}
		if area.WrapY && y == area.Height {
			y = 0
		}
		first, second := h.graphicsCRT.Pair(graphicscrt.Coordinate(x, y))
		shape, rotation := terrain.WaveShape(a.Mask)
		models, err := h.waveModels(shape)
		if err != nil {
			return err
		}
		a.Model = terrain.ArtModel{Path: models[int(first)%len(models)], Rotation: rotation}
		a.Phase = float32(second) * math.Float32frombits(0x39b00160)
		return nil
	}
	models, err := h.featureModels(p, *a)
	if err != nil {
		return err
	}
	index := 0
	if a.Family != terrain.TreeTile {
		first := h.graphicsCRT.First(graphicscrt.Coordinate(x, y))
		index = int(first) % len(models)
	}
	a.Model = models[index]
	if a.Family == terrain.PlotTile {
		point, err := h.sdkPlotPoint(p, x, y, 0, 0)
		if err != nil {
			return err
		}
		land, ok := h.landscape.(*terrain.Relief)
		if !ok || land == nil {
			return errors.New("PlotTile lacks its landscape water plane")
		}
		a.PlotPoint, err = h.plotGraphicsProcess.placePlotTile(point, land.WaterElevation, land.HeightAt)
		return err
	}
	return nil
}
func (h *services) rebuildTile(p gamecore.Provider, x, y int) error {
	if !h.plots.live {
		return errors.New("tile rebuild outside the active graphical world")
	}
	var o C.x5_art_area
	var f C.x5_failure
	if C.x5_art_read(p.Handle, p.Base, C.int(x), C.int(y), &o, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	area := terrain.ArtNeighborhood{Width: int(o.width), Height: int(o.height), WrapX: o.wrap_x != 0, WrapY: o.wrap_y != 0, Cells: make(map[terrain.ArtPoint]terrain.ArtCell)}
	for _, row := range o.cells {
		if row.present != 0 {
			v := terrain.ArtCell{X: int(row.x), Y: int(row.y), Water: row.water != 0, Lake: row.lake != 0, Feature: int(row.feature), Variety: int(row.variety), Family: int(row.family)}
			area.Cells[terrain.ArtPoint{X: v.X, Y: v.Y}] = v
		}
	}
	t := &h.plots.tiles
	if t.cells == nil {
		t.cells = make(map[tileCell][]terrain.TileInstance)
		t.pieces = make(map[[3]int][]terrain.ArtModel)
		t.waves = make(map[int][]string)
	}
	changes := terrain.TileChanges(area, x, y)
	for _, q := range changes {
		for i := range q.Instances {
			if err := h.chooseTileModel(p, area, &q.Instances[i]); err != nil {
				return err
			}
		}
	}

	for _, q := range changes {
		k := tileCell{q.At, q.Plot}
		if len(q.Instances) == 0 {
			delete(t.cells, k)
		} else {
			t.cells[k] = q.Instances
		}
	}
	h.entities.visualRevision++
	return h.markPlotTexture(x, y)
}

//export x5_rebuild_tile
func x5_rebuild_tile(token C.uintptr_t, x, y C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if err := h.rebuildTile(activeClient.Load().provider, int(x), int(y)); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}
func TileInstances(p gamecore.Provider) ([]terrain.TileInstance, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	var list []terrain.TileInstance
	for _, a := range h.plots.tiles.cells {
		list = append(list, a...)
	}
	slices.SortFunc(list, func(a, b terrain.TileInstance) int {
		if c := cmp.Compare(a.At.Y, b.At.Y); c != 0 {
			return c
		}
		if c := cmp.Compare(a.At.X, b.At.X); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Family, b.Family); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Feature, b.Feature); c != 0 {
			return c
		}
		return cmp.Compare(a.Variety, b.Variety)
	})
	return list, nil
}
