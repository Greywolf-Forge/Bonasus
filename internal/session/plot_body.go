//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "plot_builder.h"
#include "plot_art.h"
#include "formation.h"
#include "terrain_view.h"
#include "entities.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"unsafe"
)

func (h *services) plotDefinition(p gamecore.Provider) (*lsystem.Definition, error) {
	return h.sceneDefinition(p, lsystem.PlotLSystemVirtualPath, "PLOT_ROOT", &h.entities.plotDefinition)
}

func (h *services) cityDefinition(p gamecore.Provider) (*lsystem.Definition, error) {
	return h.sceneDefinition(p, lsystem.CityLSystemVirtualPath, "CITY_ROOT", &h.cityLibrary.definition)
}

func (h *services) sceneDefinition(p gamecore.Provider, path, root string, cache **lsystem.Definition) (*lsystem.Definition, error) {
	if *cache != nil {
		return *cache, nil
	}
	doc, e := lsystem.Read(h.catalog, path, h.codePage)
	if e != nil {
		return nil, e
	}
	var d C.x5_plot_domains
	var f C.x5_failure
	if C.x5_plot_domains_v1(p.Handle, p.Base, &d, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_plot_domains_drop(d.owner)
	ds := lsystem.AttributeDomains{Precision: lsystem.DefinitionPrecision24, ArtStyleCount: int(d.styles)}
	for _, field := range []struct {
		names C.x5_plot_names
		into  *[]string
	}{{d.eras, &ds.Eras}, {d.bonuses, &ds.Bonuses}, {d.improvements, &ds.Improvements}} {
		for _, s := range unsafe.Slice(field.names.items, int(field.names.count)) {
			v, e := h.codePage.Decode([]byte(C.GoString(s)))
			if e != nil {
				return nil, e
			}
			*field.into = append(*field.into, v)
		}
	}
	memo := make(map[string]int32)
	var failure error
	ds.TypesEnum = func(word string) int32 {
		if x, ok := memo[word]; ok {
			return x
		}
		str := C.CString(word)
		defer C.free(unsafe.Pointer(str))
		var r C.int
		if C.x5_plot_enum_v1(p.Handle, p.Base, str, &r, &f) == 0 {
			failure = errors.New(C.GoString(&f.text[0]))
			return -1
		}
		memo[word] = int32(r)
		return int32(r)
	}
	def, e := lsystem.Compile(doc, root, ds)
	if failure != nil {
		return nil, failure
	}
	if e != nil {
		return nil, e
	}
	if root == "PLOT_ROOT" {
		if text, ok := h.engineSettings.Text("LSystemPlotJitter"); ok {
			f, err := strconv.ParseFloat(text, 32)
			if err != nil || !(f > 0 && f <= math.MaxFloat32) {
				return nil, fmt.Errorf("invalid plot priority jitter %q", text)
			}
			def.PlotGrowth.PriorityJitter = float32(f)
		}
		var offset [1]int32
		if set, err := h.engineSettings.Integers("LSystemCropAreaOffset", offset[:]); err != nil {
			return nil, err
		} else if set {
			if offset[0] <= 0 {
				return nil, fmt.Errorf("invalid plot crop area offset %d", offset[0])
			}
			def.PlotGrowth.CropAreaOffset = offset[0]
		}
		h.entities.plotImprovements = make(map[string]int, len(ds.Improvements))
		for i, s := range ds.Improvements {
			if _, exists := h.entities.plotImprovements[s]; !exists {
				h.entities.plotImprovements[s] = i
			}
		}
	}
	*cache = def
	return def, nil
}
func (h *services) plotAlpha(p gamecore.Provider, pos C.x5_plot_position) (bool, error) {
	if h.entities.initialAlpha != nil {
		return *h.entities.initialAlpha, nil
	}
	var v C.x5_surface_data
	var f C.x5_failure
	if C.x5_surface_observe(p.Handle, p.Base, pos.width, pos.height, &v, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_surface_drop(v.owner)
	tiles := make([]terrain.Tile, int(v.plot_count))
	for i, t := range unsafe.Slice(v.plots, len(tiles)) {
		tiles[i].Terrain = int(t.terrain)
	}
	mats := make([]terrain.Material, int(v.material_count))
	for i, m := range unsafe.Slice(v.materials, len(mats)) {
		mats[i] = terrain.Material{Order: int(m.order), Alpha: m.alpha != 0, Tag: C.GoString(m.tag), Diffuse: C.GoString(m.base_texture)}
	}
	alpha, e := terrain.InitialAlpha(int(pos.width), int(pos.height), pos.wrap_x != 0, pos.wrap_y != 0, tiles, mats)
	if e == nil {
		h.entities.initialAlpha = &alpha
	}
	return alpha, e
}

//export x5_pb_create
func x5_pb_create(token C.uintptr_t) unsafe.Pointer {
	h := entityHost(token)
	if h == nil {
		return nil
	}
	if h.err != nil {
		return nil
	}
	if !h.plots.live {
		h.fail(errors.New("PlotBuilder created outside graphical world"))
		return nil
	}
	p := activeClient.Load().provider
	var f C.x5_failure
	var draw C.float
	if C.x5_layout_draw_v1(p.Handle, p.Base, &draw, 1, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
		return nil
	}
	ptr, e := h.entities.allocate(0, C.X5_PLOT_PARENT)
	if e != nil {
		h.fail(e)
		return nil
	}
	scaled := float32(float32(draw) * float32(.1))
	bias := float32(scaled - float32(.05))
	h.entities.byHolder[ptr].rate = 1 + bias
	return ptr
}

//export x5_pb_init
func x5_pb_init(token C.uintptr_t, ptr unsafe.Pointer, sdk C.uintptr_t) {
	h := entityHost(token)
	if h == nil || h.err != nil {
		return
	}
	if e := h.bindPlot(activeClient.Load().provider, ptr, sdk); e != nil {
		h.fail(fmt.Errorf("PlotBuilder init: %w", e))
	}
}

func plotSizedProxyRadius(p gamecore.Provider, size float32) (float32, error) {
	radius := size * float32(.8)
	if radius < 1 {
		return detailFloat(p, "EFFECT_DEFAULT_SIZE")
	}
	return radius, nil
}

func (h *services) bindPlot(p gamecore.Provider, ptr unsafe.Pointer, sdk C.uintptr_t) error {
	b := h.entities.byHolder[ptr]
	if b == nil || b.Kind != C.X5_PLOT_PARENT || b.sdk != 0 || h.entities.bySDK[uintptr(sdk)] != nil {
		return errors.New("duplicate or missing PlotBuilder entity")
	}
	var pos C.x5_plot_position
	var f C.x5_failure
	if C.x5_plot_position_v1(p.Handle, p.Base, sdk, &pos, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	b.sdk = uintptr(sdk)
	h.entities.bySDK[b.sdk] = ptr
	def, e := h.plotDefinition(p)
	if e != nil {
		return e
	}
	alpha, e := h.plotAlpha(p, pos)
	if e != nil {
		return e
	}
	if h.landscape == nil {
		return errors.New("no active height owner")
	}
	point := [3]float32{float32(pos.point_x), float32(pos.point_y), 0}
	point[2], e = h.landscape.HeightAt(point, true)
	if e != nil {
		return e
	}
	radius, e := plotSizedProxyRadius(p, float32(pos.size))
	if e != nil {
		return e
	}
	descriptor := lsystem.SceneBound{Center: point, Radius: radius}
	ground, e := h.entities.allocate(0, C.X5_PLOT_GROUND)
	if e != nil {
		return e
	}
	g := h.entities.byHolder[ground]
	b.ground = ground
	g.parent = ptr
	g.rate = 1
	b.X, b.Y, b.Visible, b.Positioned = int(pos.x), int(pos.y), true, true
	g.X, g.Y, g.Visible, g.Positioned = b.X, b.Y, true, true
	v := terrain.PlotBody{ParentFlags: 0x21, GroundFlags: 0x21, ParentDescriptor: descriptor, GroundDescriptor: descriptor, Serial: b.Serial, Ground: g.Serial, Point: point, At: terrain.ArtPoint{X: b.X, Y: b.Y}, Rate: b.rate, PlotSize: float32(pos.size), ParentClass: 14, GroundClass: 3, Definition: def.Geometry.Source.SHA256}
	if alpha {
		v.ParentClass, v.GroundClass = 1, 1
	}
	h.entities.bindPlotBody(ptr, b, &v)
	if h.render.plotPoseDomain == terrain.PlotPoseSource {
		return h.constructPlotCurrent(p, b)
	}
	return nil
}

func (r *entityRegistry) bindPlotBody(ptr unsafe.Pointer, parent *entityBinding, body *terrain.PlotBody) {
	if r.plotHolders == nil {
		r.plotHolders = make(map[uint64]unsafe.Pointer)
	}
	r.plotHolders[parent.Serial] = ptr
	parent.PlotBody = body
	r.visualRevision++
}

func (h *services) plotBodies(p gamecore.Provider, pendingOnly bool) ([]terrain.PlotBody, error) {
	if h.render.plotPoseDomain == terrain.PlotPoseSource && pendingOnly {
		return nil, errors.New("SOURCE Plot census cannot initiate the legacy layout scanner")
	}
	var live []*entityBinding
	for _, ptr := range h.entities.plotHolders {
		b := h.entities.byHolder[ptr]
		if b == nil || b.PlotBody == nil {
			return nil, errors.New("expired plot parent binding")
		}
		if !b.Removed {
			live = append(live, b)
		}
	}
	if len(live) == 0 {
		return nil, nil
	}
	sort.Slice(live, func(i, j int) bool { return live[i].Serial < live[j].Serial })
	if h.render.plotPoseDomain == terrain.PlotPoseSource {
		return h.sourcePlotBodies(p, live)
	}
	inputs := make([]C.x5_plot_request, len(live))
	for i, b := range live {
		if b.sdk == 0 || h.entities.byHolder[h.entities.bySDK[b.sdk]] != b {
			return nil, errors.New("expired SDK plot layout binding")
		}
		inputs[i].plot = C.uintptr_t(b.sdk)
		if pendingOnly && (b.plotRebuild == plotIdle || b.plotRebuild == plotPlacementPending) {
			inputs[i].only_if_dirty = 1
		}
	}
	rows := make([]C.x5_plot_view, len(live))
	var f C.x5_failure
	if C.x5_plot_views_v2(p.Handle, p.Base, unsafe.SliceData(inputs), C.size_t(len(inputs)), unsafe.SliceData(rows), &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return nil, e
	}
	var light string
	var frozen bool
	var e error
	if !pendingOnly {
		var rawLight *C.char
		if C.x5_plot_light_v1(p.Handle, p.Base, &rawLight, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		light, e = h.codePage.Decode([]byte(C.GoString(rawLight)))
		if e != nil {
			return nil, e
		}
		frozen, e = ClientOption(p, true, 5)
		if e != nil {
			return nil, e
		}
	}
	sun, e := h.currentSunCapture(p)
	if e != nil {
		return nil, e
	}
	unitLight, mechLight, e := h.currentNamedLightCaptures(p)
	if e != nil {
		return nil, e
	}
	host := h.plotHostState(sun, unitLight, mechLight)
	out := make([]terrain.PlotBody, 0, len(live))
	for i, b := range live {
		r := rows[i]
		if inputs[i].only_if_dirty != 0 && r.dirty == 0 && r.different == 0 {
			continue
		}
		bonus, e := h.codePage.Decode([]byte(C.GoString(r.bonus_type)))
		if e != nil {
			return nil, e
		}
		imp, e := h.codePage.Decode([]byte(C.GoString(r.improvement_type)))
		if e != nil {
			return nil, e
		}
		v := *b.PlotBody
		v.Host = host
		v.Frozen, v.UnitLight = frozen, light
		v.Layout = terrain.PlotLayout{Bonus: int(r.bonus), Improvement: int(r.improvement), BonusType: bonus, ImprovementType: imp, BonusImproved: r.bonus_improved != 0, BonusWorked: r.bonus_worked != 0, ImprovementWorked: r.improvement_worked != 0, Dirty: r.dirty != 0, StateDifferent: r.different != 0}
		v.Layout.Goals, e = h.entities.plotDefinition.SelectPlotGoals(bonus, imp, plotFacts(p, inputs[i].plot, v.Layout))
		if e != nil {
			return nil, e
		}

		out = append(out, v)
	}
	return out, nil
}

func plotFacts(p gamecore.Provider, plot C.uintptr_t, v terrain.PlotLayout) lsystem.PlotFacts {
	var f C.x5_failure
	fact := func(field C.int, player int) (int, error) {
		var value C.int
		if C.x5_plot_fact_v1(p.Handle, p.Base, plot, field, C.int(player), &value, &f) == 0 {
			return 0, errors.New(C.GoString(&f.text[0]))
		}
		return int(value), nil
	}
	playerFact := func(field C.int) (int, error) {
		id, e := fact(C.X5_PB_OWNER, -1)
		if e != nil {
			return 0, e
		}
		if id < 0 {
			id, e = fact(C.X5_PB_ACTIVE, -1)
		} else {
			id, e = fact(C.X5_PB_OWNER, -1)
		}
		if e != nil {
			return 0, e
		}
		return fact(field, id)
	}
	return lsystem.PlotFacts{Bonus: v.Bonus, Improvement: v.Improvement, BonusImproved: v.BonusImproved, BonusWorked: v.BonusWorked, ImprovementWorked: v.ImprovementWorked,
		Era: func() (int, error) { return playerFact(C.X5_PB_ERA) }, Style: func() (int, error) { return playerFact(C.X5_PB_STYLE) }, Irrigated: func() (bool, error) { value, e := fact(C.X5_PB_IRRIGATION, -1); return value != 0, e }}
}
