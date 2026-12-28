//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "terrain.h"
*/
import "C"

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"hash/fnv"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

type Elements struct {
	Features, Bonuses, Improvements map[int]int
	RiverEdges                      int
	SHA256                          string
}
type Terrain struct {
	Rebuilt                 *Layout   `json:",omitempty"`
	Elements                *Elements `json:",omitempty"`
	ReferenceFNV64          string
	Plots, Land, Areas      int
	PlotTypes, TerrainTypes map[int]int
	MapSeed                 uint32
	TileSHA256              string
}

func (h *services) closeGenerator(p gamecore.Provider) error {
	if h.generator == nil {
		return nil
	}
	var failure C.x5_failure
	if C.x5_generator_close_v1(p.Handle, p.Base, h.generator, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	h.generator = nil
	return nil
}

func GenerateTerrain(p gamecore.Provider) (res Terrain, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return res, e
	}
	if !h.mapAllocated || h.mapScript == nil || h.generator != nil {
		return res, errors.New("terrain requires a freshly initialized SDK map")
	}
	var stats C.x5_generation
	var failure C.x5_failure

	var owned unsafe.Pointer
	ok := C.x5_generator_open_v1(p.Handle, p.Base, &owned, &stats, &failure)
	h.generator = owned
	if ok == 0 {
		return res, errors.New(C.GoString(&failure.text[0]))
	}
	m := h.mapScript
	m.plotKinds, m.terrainKinds = int32(stats.plot_kinds), int32(stats.terrain_kinds)
	res, err = runGenerator(p, h, false, &stats)
	if err == nil {
		m.terrainReady = true
	}
	return res, err
}

func AddMapElements(p gamecore.Provider) (res Terrain, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return res, e
	}
	m := h.mapScript
	if m == nil || !m.terrainReady || m.elementsStarted || h.generator == nil || !h.playersStarted {
		return res, errors.New("game elements require generated terrain and the original player roster")
	}
	m.elementsStarted = true
	var stats C.x5_generation
	res, err = runGenerator(p, h, true, &stats)
	m.elementsReady = err == nil
	return res, err
}

func runGenerator(p gamecore.Provider, h *services, elements bool, stats *C.x5_generation) (res Terrain, err error) {
	m := h.mapScript
	var mode C.int
	if elements {
		mode = 1
	}
	var failure C.x5_failure
	if C.x5_generator_generate_v1(p.Handle, p.Base, h.generator, mode, &failure) == 0 {
		h.fail(errors.New(C.GoString(&failure.text[0])))
	}
	if e := Check(p); e != nil {
		return res, e
	}
	grid, e := allocatedLayout(p)
	if e != nil {
		return res, e
	}
	tiles := make([]C.x5_tile, grid.InitialAreas.Plots)
	ok := C.x5_generator_snapshot_v1(p.Handle, p.Base, h.generator, unsafe.SliceData(tiles), C.size_t(len(tiles)), stats, &failure)
	if ok == 0 {
		h.fail(errors.New(C.GoString(&failure.text[0])))
	}
	if e := Check(p); e != nil {
		return res, e
	}
	result := Terrain{Plots: len(tiles), Land: int(stats.land), Areas: int(stats.areas), MapSeed: uint32(stats.seed), PlotTypes: map[int]int{}, TerrainTypes: map[int]int{}}
	digest := sha256.New()
	ref := fnv.New64a()
	word := func(v int) { var b [4]byte; binary.LittleEndian.PutUint32(b[:], uint32(v)); ref.Write(b[:]) }
	bit := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	if grid.Width != m.grid.Width || grid.Height != m.grid.Height ||
		grid.WrapX != m.grid.WrapX || grid.WrapY != m.grid.WrapY ||
		grid.TopLatitude != m.grid.TopLatitude || grid.BottomLatitude != m.grid.BottomLatitude {
		m.grid = grid
		result.Rebuilt = &grid
	}
	word(grid.Width)
	word(grid.Height)
	word(bit(grid.WrapX))
	word(bit(grid.WrapY))
	word(grid.TopLatitude)
	word(grid.BottomLatitude)
	if elements {
		result.Elements = &Elements{Features: map[int]int{}, Bonuses: map[int]int{}, Improvements: map[int]int{}}
	}
	ext := sha256.New()
	var row [12]byte
	for i, t := range tiles {
		if t.plot < 0 || int32(t.plot) >= m.plotKinds || t.area < 0 || t.terrain < 0 || int32(t.terrain) >= m.terrainKinds {
			return res, fmt.Errorf("incomplete SDK tile %d: plot %d terrain %d area %d", i, t.plot, t.terrain, t.area)
		}
		result.PlotTypes[int(t.plot)]++
		result.TerrainTypes[int(t.terrain)]++
		binary.LittleEndian.PutUint32(row[:4], uint32(t.plot))
		binary.LittleEndian.PutUint32(row[4:8], uint32(t.terrain))
		binary.LittleEndian.PutUint32(row[8:12], uint32(t.area))
		digest.Write(row[:])
		word(i % grid.Width)
		word(i / grid.Width)
		ref.Write(row[:])
		if el := result.Elements; el != nil {
			if t.feature >= 0 {
				el.Features[int(t.feature)]++
			}
			if t.bonus >= 0 {
				el.Bonuses[int(t.bonus)]++
			}
			if t.improvement >= 0 {
				el.Improvements[int(t.improvement)]++
			}
			el.RiverEdges += int(t.rivers&1) + int((t.rivers>>1)&1)
			ext.Write(row[:])
			var props [16]byte
			for j, value := range [...]C.int32_t{t.feature, t.bonus, t.improvement, t.rivers} {
				binary.LittleEndian.PutUint32(props[4*j:], uint32(value))
			}
			ext.Write(props[:])
		}
	}
	result.ReferenceFNV64 = fmt.Sprintf("%016x", ref.Sum64())
	if result.Elements != nil {
		result.Elements.SHA256 = hex.EncodeToString(ext.Sum(nil))
	}
	result.TileSHA256 = hex.EncodeToString(digest.Sum(nil))
	return result, nil
}
