//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "terrain_view.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"unsafe"
)

func CaptureTerrain(p gamecore.Provider) (*terrain.Surface, error) {
	return captureTerrain(p, false, false)
}

func CaptureMinimapTerrain(p gamecore.Provider) (*terrain.Surface, error) {
	return captureTerrain(p, true, false)
}
func captureTerrain(p gamecore.Provider, minimap, bootstrap bool) (*terrain.Surface, error) {
	fog, err := CaptureVisibility(p)
	if err != nil {
		return nil, err
	}
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if minimap && !h.plots.live {
		return nil, errors.New("minimap capture requires the active graphical landscape")
	}
	size := fog.Size()
	var data C.x5_surface_data
	var failure C.x5_failure
	if C.x5_surface_observe(p.Handle, p.Base, C.int32_t(size.X), C.int32_t(size.Y), &data, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_surface_drop(data.owner)
	if err := Check(p); err != nil {
		return nil, err
	}
	var rivers []terrain.ArtPoint
	plots := make([]terrain.Tile, int(data.plot_count))
	for i, v := range unsafe.Slice(data.plots, len(plots)) {
		if v.river_mask != 0 {
			rivers = append(rivers, terrain.ArtPoint{X: i % size.X, Y: i / size.X})
		}
		plots[i] = terrain.Tile{Kind: int(v.kind), Terrain: int(v.terrain), Water: v.water != 0, Lake: v.lake != 0,
			NorthRiver: v.north_river != 0, WestRiver: v.west_river != 0}
	}
	mats := make([]terrain.Material, int(data.material_count))
	all := unsafe.Slice(data.variants, int(data.variant_count))
	decode := func(v *C.char) (string, error) {
		if v == nil {
			return "", nil
		}
		return h.codePage.Decode([]byte(C.GoString(v)))
	}
	for i, v := range unsafe.Slice(data.materials, len(mats)) {
		m := &mats[i]
		for _, ref := range []struct {
			src *C.char
			dst *string
		}{{v._type, &m.Type}, {v.tag, &m.Tag}, {v.base_texture, &m.Diffuse}, {v.grid_texture, &m.Grid}, {v.detail, &m.Detail}} {
			*ref.dst, err = decode(ref.src)
			if err != nil {
				return nil, fmt.Errorf("terrain %d path: %w", i, err)
			}
		}
		m.Order = int(v.order)
		m.Alpha = v.alpha != 0
		for j, b := range v.blends {
			if uint64(b.first) > uint64(len(all)) || uint64(b.count) > uint64(len(all))-uint64(b.first) {
				return nil, errors.New("invalid native terrain blend list")
			}
			for _, q := range all[int(b.first):int(b.first+b.count)] {
				m.Blend[j] = append(m.Blend[j], terrain.Variant{Slot: int(q.slot), Rotation: int(q.rotation)})
			}
		}
	}
	surface, err := terrain.NewSurface(fog, plots, mats)
	if err != nil {
		return nil, err
	}
	if h.render.live && !minimap {
		effect, err := h.publishCurrentFog(fog)
		if err != nil {
			return nil, err
		}
		surface = surface.WithFogEffect(effect)
	}
	if h.plots.live {
		if h.entities.initialAlpha == nil {
			wx, wy := fog.Wrapping()
			alpha, e := terrain.InitialAlpha(size.X, size.Y, wx, wy, plots, mats)
			if e != nil {
				return nil, e
			}
			h.entities.initialAlpha = &alpha
		}
		surface = surface.WithInitialAlpha(*h.entities.initialAlpha)
	}
	surface = surface.WithGrid(h.plots.gridMode).WithMapDisplay(h.mapDisplay())
	if minimap {
		surface = surface.ForMinimapBase()
	}
	surface, err = surface.WithDetailGeometry(int(data.nominal_vertices_x), int(data.nominal_vertices_y))
	if err != nil {
		return nil, err
	}
	if data.render_water != 0 {
		base, e := decode(data.water_base)
		if e != nil {
			return nil, e
		}
		coast, e := decode(data.water_coast)
		if e != nil {
			return nil, e
		}
		surface, e = surface.WithWater(terrain.WaterMaterial{Base: base, Coast: coast, Scale: float32(data.water_scale), U: float32(data.water_u), V: float32(data.water_v), Alpha: float32(data.water_alpha)})
		if e != nil {
			return nil, e
		}
	}

	if !minimap {
		surface = surface.WithTerrainPlanes(h.plots.planes)
	}

	if bootstrap {
		if relief, ok := h.landscape.(*terrain.Relief); ok {
			return h.surfaceWithWater(surface, relief, false)
		}
		return nil, errors.New("initial camera lacks its constructed Landscape")
	}
	models, e := TileInstances(p)
	if e != nil {
		return nil, e
	}
	if h.render.live {
		light, err := h.currentUnitLightCapture(p)
		if err != nil {
			return nil, err
		}
		surface = surface.WithSceneLight(light)
	}
	surface = surface.WithTileArt(models).WithRoutes(h.routeInstances()).WithFeatures(h.featureInstances())
	if !minimap {
		if h.plots.live {
			yields, e := h.visibleYieldLayer(p)
			if e != nil {
				return nil, e
			}
			surface = surface.WithYieldLayer(yields)
			bridges, e := h.bridgeScene(p)
			if e != nil {
				return nil, e
			}
			culture, e := CultureBorders(p, surface)
			if e != nil {
				return nil, e
			}
			surface = surface.WithBridges(bridges).WithWalls(h.walls.groups).WithCulture(culture)
		}
		bodies, e := h.plotBodies(p, false)
		if e != nil {
			return nil, e
		}
		surface = surface.WithPlotBodies(bodies)
		if h.entities.forestDefaultRadius == nil && len(bodies) != 0 {
			d, e := detailFloat(p, "EFFECT_DEFAULT_SIZE")
			if e != nil {
				return nil, e
			}
			h.entities.forestDefaultRadius = &d
		}
		if d := h.entities.forestDefaultRadius; d != nil {
			surface = surface.WithPlotCircles(&h.entities.plotCircles, *d)
		}
		marks, e := h.currentPlotMarks(p)
		if e != nil {
			return nil, e
		}
		surface = surface.WithPlotMarks(marks)
	}
	surface, err = h.captureRivers(p, surface, rivers)
	if err != nil {
		return nil, err
	}
	if relief, ok := h.landscape.(*terrain.Relief); ok {
		return h.surfaceWithWater(surface, relief, minimap)
	}
	if !minimap && h.plots.waterOption.Assets != nil {
		return nil, errors.New("selected WORLD water requires landscape relief")
	}
	return surface.WithUnavailableHeight(h.windowLandscapeUnavailable), nil
}
