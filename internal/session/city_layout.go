//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "city_layout.h"
#include "plot_art.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/terrain"
	"errors"
	"maps"
	"slices"
	"strings"
	"unsafe"
)

func (h *services) cityLayoutSource(p gamecore.Provider, b *entityBinding) (*lsystem.CitySources, error) {
	if b == nil || b.Removed || b.CityBody == nil || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
		return nil, errors.New("CITY_ROOT outside live CityEntity lifetime")
	}
	var packet C.x5_city_objects
	var f C.x5_failure
	if C.x5_city_objects_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &packet, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_city_objects_drop(packet.owner)
	if err := Check(p); err != nil {
		return nil, err
	}
	name, err := wideText(packet.name, packet.name_units)
	if err != nil {
		return nil, err
	}
	src := &lsystem.CitySources{Context: lsystem.CityContext{NameKey: name, Era: int(packet.era), Style: int(packet.style)}, Generics: int32(packet.generics)}
	for _, r := range unsafe.Slice(packet.buildings, int(packet.count)) {
		tag, err := h.codePage.Decode([]byte(C.GoString(r.lsystem)))
		if err != nil {
			return nil, err
		}
		src.Buildings = append(src.Buildings, lsystem.CityBuilding{Type: int32(r.id), LSystem: tag})
	}
	def, err := h.cityDefinition(p)
	if err != nil {
		return nil, err
	}
	src.Serial = b.Serial
	src.Definition = def
	src.Plot = [2]int32{int32(b.CityBody.X), int32(b.CityBody.Y)}
	src.BodyOrigin = b.CityBody.Origin
	src.PlotSize = h.entities.cityBar.plotSize
	if h.cityLayoutDetail == nil {
		h.cityLayoutDetail, err = cityDetailSources(p, h)
		if err != nil {
			return nil, err
		}
		h.genericCityDirectory, err = MiscPath(p, "GENERIC_BUILDING_DIR")
		if err != nil {
			return nil, err
		}
	}
	src.GenericDirectory = h.genericCityDirectory
	src.Plan, err = def.SelectCityGoals(src.Buildings, src.Context, func(id int32) (float32, error) {
		var result C.float
		if C.x5_city_visibility_priority_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), C.int32_t(id), &result, &f) == 0 {
			return 0, errors.New(C.GoString(&f.text[0]))
		}
		return float32(result), Check(p)
	})
	if err != nil {
		return nil, err
	}
	if src.Plan.HasSpecialLayout && h.cityLayoutDetail.Coast == nil {
		h.cityLayoutDetail.Coast, err = cityCoastDetails(p, h)
		if err != nil {
			return nil, err
		}
	}
	src.Detail = *h.cityLayoutDetail
	if !src.Plan.HasSpecialLayout {
		src.Detail.Coast = nil
	}
	var plot uintptr
	if len(src.Plan.Goals) != 0 {
		plot, err = cityLayoutPlot(p, b.sdk)
		if err != nil {
			return nil, err
		}
		src.ContourOffset, err = h.plotContourOffset(p, plot)
		if err != nil {
			return nil, err
		}
	}
	src.Art = make(map[int32]lsystem.CityBuildingArt, len(src.Plan.Goals))
	for _, goal := range src.Plan.Goals {
		ref := def.Nodes[goal.Node].Art[goal.Ordinal]
		if layout, ok := lsystem.CityScalarText(ref.Attributes, "szSpecialLayout"); ok && strings.EqualFold(layout, "CityRiver") && src.RiverBank == 0 {
			src.RiverBank, err = lsystem.FirstCityRiverBank(func(d int) (bool, error) {
				var value C.int
				if C.x5_plot_river_fact_v1(p.Handle, p.Base, C.uintptr_t(plot), C.int(d), C.X5_PLOT_CROSSING, &value, &f) == 0 {
					return false, errors.New(C.GoString(&f.text[0]))
				}
				return value != 0, Check(p)
			})
			if err != nil {
				return nil, err
			}
		}
		if kind, ok := lsystem.CityScalarText(ref.Attributes, "szBuilder"); ok {
			switch {
			case strings.EqualFold(kind, "WallBuilder") && src.Wall == nil:
				src.Wall, err = h.cityWallSources(p, b.sdk)
			case strings.EqualFold(kind, "AqueductBuilder") && src.Aqueduct == nil:
				src.Aqueduct, err = h.cityAqueductSources(p, b.sdk, src.Plot)
			}
			if err != nil {
				return nil, err
			}
		}
		if _, ok := src.Art[goal.Building]; ok {
			continue
		}
		var art C.x5_city_art
		if C.x5_city_building_model_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), C.int32_t(goal.Building), &art, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		nif, e := h.codePage.Decode([]byte(C.GoString(art.nif)))
		if e != nil {
			return nil, e
		}
		kfm, e := h.codePage.Decode([]byte(C.GoString(art.kfm)))
		if e != nil {
			return nil, e
		}
		src.Art[goal.Building] = lsystem.CityBuildingArt{NIF: nif, KFM: kfm, Scale: float32(art.scale), Animated: art.animated != 0}
	}
	return src, Check(p)
}

func (h *services) cityWallSources(p gamecore.Provider, city uintptr) (*lsystem.CityWallSources, error) {
	var packet C.x5_city_wall
	var f C.x5_failure
	if C.x5_city_wall_v1(p.Handle, p.Base, C.uintptr_t(city), &packet, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_city_wall_drop(packet.points)
	if err := Check(p); err != nil {
		return nil, err
	}
	v := &lsystem.CityWallSources{Override: packet.overridden != 0, ActiveEra: C.GoString(packet.active_era)}
	for _, q := range unsafe.Slice(packet.points, int(packet.count)) {
		v.Points = append(v.Points, [2]float32{float32(q.x), float32(q.y)})
	}
	var err error
	if v.PostMask, err = MiscPath(p, "ART_POST_MASK"); err != nil {
		return nil, err
	}
	if v.SegmentMask, err = MiscPath(p, "ART_WALL_MASK"); err != nil {
		return nil, err
	}
	faders := map[string]*float32{"WALL_OFFSET_AMOUNT": &v.Offset}
	if !v.Override {
		if v.Outline, err = h.wallOutline(p); err != nil {
			return nil, err
		}
		if v.Outline != nil && v.Outline.GateWidth > 0 {
			if err = h.wallRoads(p, city, v); err != nil {
				return nil, err
			}
		}
		faders["WALL_TWEAK_X"] = &v.Tweak[0]
		faders["WALL_TWEAK_Y"] = &v.Tweak[1]
	}
	if err := readCityDetailValues(p, h, faders); err != nil {
		return nil, err
	}
	return v, nil
}

func cityLayoutPlot(p gamecore.Provider, city uintptr) (uintptr, error) {
	var value C.uintptr_t
	var f C.x5_failure
	if C.x5_city_layout_plot_v1(p.Handle, p.Base, C.uintptr_t(city), &value, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	return uintptr(value), Check(p)
}

func cityDetailSources(p gamecore.Provider, h *services) (*lsystem.CityDetails, error) {
	var d lsystem.CityDetails
	err := readCityDetailValues(p, h, map[string]*float32{
		"CITY_LAYOUT_SIZE": &d.LayoutSize, "CITY_TWIST": &d.Twist, "CITY_BUILDING_SCALE": &d.BuildingScale,
		"CITY_LAYOUT_NODE_WATERINESS": &d.NodeWater, "CITY_LAYOUT_PRODUCTION_WATERINESS": &d.ProductionWater,
		"CITY_LAYOUT_REGIONQUERY_SWELL": &d.RegionSwell, "CITY_TREECUT_ZONE_BEGIN": &d.TreecutThreshold,
	})
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func cityCoastDetails(p gamecore.Provider, h *services) (*lsystem.CitySpecialSources, error) {
	var coast lsystem.CitySpecialSources
	err := readCityDetailValues(p, h, map[string]*float32{
		"CITY_LAYOUT_COAST_FINDER_RADIUS": &coast.Radius, "CITY_LAYOUT_COAST_FINDER_DENSITY": &coast.Density,
		"CITY_LAYOUT_COAST_FINDER_FILTER_SIZE": &coast.FilterSize, "CITY_LAYOUT_COAST_FINDER_NOISE": &coast.Noise,
		"CITY_LAYOUT_COAST_FINDER_CLOSENESS": &coast.Closeness, "CITY_LAYOUT_COAST_FINDER_WATER_CLOSENESS": &coast.WaterCloseness,
	})
	if err != nil {
		return nil, err
	}
	return &coast, nil
}

func readCityDetailValues(p gamecore.Provider, h *services, f map[string]*float32) error {
	names := slices.Sorted(maps.Keys(f))
	curves, e := h.detailCurves(p, names)
	if e != nil {
		return e
	}
	for name, dst := range f {
		*dst = curves[name][0].Value
	}
	return nil
}

func sameCityLayout(a, b *lsystem.CitySources) bool {
	return a != nil && b != nil && a.Definition == b.Definition && a.Serial == b.Serial && a.BodyOrigin == b.BodyOrigin && a.ContourOffset == b.ContourOffset && a.Context == b.Context && a.Generics == b.Generics && a.PlotSize == b.PlotSize && a.RiverBank == b.RiverBank && a.Wall.Equal(b.Wall) && a.Aqueduct.Equal(b.Aqueduct) && slices.Equal(a.Buildings, b.Buildings) && slices.Equal(a.Plan.Goals, b.Plan.Goals) && slices.Equal(a.Plan.Unbound, b.Plan.Unbound) && maps.Equal(a.Art, b.Art)
}

type cityLayoutGround struct{ relief, region uint64 }

func (h *services) cityGroundRevision() cityLayoutGround {
	current, _ := h.landscape.(*terrain.Relief)
	if current != h.cityLayoutRelief {
		h.cityLayoutRelief = current
		h.cityLayoutReliefRevision++
	}
	return cityLayoutGround{h.cityLayoutReliefRevision, h.plots.cityRegionRevision}
}

func (a *cityBarArt) acceptLayout(result lsystem.CityLayoutResult) bool {
	src := result.Source
	if src == nil {
		return false
	}
	b := a.bodies[src.Serial]
	if b == nil || b.Removed || b.Serial != src.Serial || b.cityLayout != src {
		return false
	}
	b.cityBuildingPoints = result.Buildings
	return result.Complete
}

func PollCityLayouts(p gamecore.Provider, turn int, results []lsystem.CityLayoutResult) (bool, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return false, e
	}
	if len(h.entities.cityBar.bodies) == 0 {
		return false, nil
	}
	done := map[*lsystem.CitySources]bool{}
	for _, result := range results {
		if h.entities.cityBar.acceptLayout(result) {
			done[result.Source] = true
		}
	}
	var out C.x5_dirty_cities
	var f C.x5_failure
	if C.x5_dirty_cities_v1(p.Handle, p.Base, &out, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	if out.count == 0 {
		return false, Check(p)
	}
	defer C.x5_dirty_cities_drop(out.owner)
	ground := h.cityGroundRevision()
	changed := false
	for order, pointer := range unsafe.Slice(out.ids, int(out.count)) {
		b := h.entities.byHolder[h.entities.bySDK[uintptr(pointer)]]
		if b == nil || b.CityBody == nil || b.Removed {
			continue
		}
		previous := b.cityLayout
		ack := done[previous]
		if previous != nil && b.cityLayoutWaiting && b.cityLayoutGround == ground && !ack && b.cityLayoutRetryTurn == turn {
			continue
		}
		capture, e := h.cityLayoutSource(p, b)
		if e != nil {
			return false, e
		}
		b.cityLayoutRetryTurn = turn
		if b.cityLayoutWaiting && b.cityLayoutGround == ground && sameCityLayout(previous, capture) {
			if ack {
				if C.x5_city_layout_finish_v1(p.Handle, p.Base, pointer, &f) == 0 {
					return false, errors.New(C.GoString(&f.text[0]))
				}
				b.cityLayoutWaiting = false
			}
			continue
		}
		b.cityBuildingPoints = nil
		b.cityLayout, b.cityLayoutWaiting, b.cityLayoutOrder, b.cityLayoutGround = capture, true, order, ground
		changed = true
	}
	return changed, Check(p)
}
