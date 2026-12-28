//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "formation.h"
#include "entities.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type unitParentPosition struct {
	point  [3]float32
	placed bool
}

type UnitBody struct {
	runtime                                         *unitBodyRuntime
	Current                                         *presentation.UnitCurrentBody `json:",omitempty"`
	MoveSequences                                   [3]int
	Generation                                      uint64
	formationType                                   string
	animationSpeed                                  float32
	idleEvent                                       int
	Health                                          *presentation.UnitHealthBar
	InitialSequence, Inactive                       int
	Unit                                            UnitRef
	Serial                                          uint64
	X, Y, Formation, Event, SourceAlive, SourceSize int
	PlotSize                                        float32
	Single                                          bool
	Warmups                                         []float32
	Members                                         []formation.Figure
}
type CityBody struct {
	Effects                                  presentation.CityEffects
	Billboard                                *presentation.CityBillboard
	Owner, ID, X, Y, Style, Size, Population int
	Serial                                   uint64
	Origin                                   [3]float32
}

func (h *services) ensureFormations(p gamecore.Provider) error {
	if h.entities.formations == nil {
		rows, err := readFormations(p, h)
		if err != nil {
			return err
		}
		h.entities.formations = rows
	}
	return nil
}

func readFormations(p gamecore.Provider, h *services) (formation.Catalog, error) {
	var c C.x5_form_catalog
	var f C.x5_failure
	if C.x5_form_catalog_v1(p.Handle, p.Base, &c, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_form_catalog_drop(c.owner)
	result := make(formation.Catalog, 0, int(c.count))
	for i, v := range unsafe.Slice(c.rows, int(c.count)) {
		name, e := h.codePage.Decode([]byte(C.GoString(v._type)))
		if e != nil {
			return nil, e
		}
		row := formation.Template{ID: i, Type: name}
		for _, id := range unsafe.Slice(v.events, int(v.event_count)) {
			row.Events = append(row.Events, int(id))
		}
		for _, a := range unsafe.Slice(v.entries, int(v.entry_count)) {
			row.Entries = append(row.Entries, formation.Entry{X: float32(a.x), Y: float32(a.y), Radius: float32(a.radius), Facing: float32(a.facing), Variance: float32(a.variance)})
		}
		result = append(result, row)
	}
	return result, nil
}

func layoutDraw(p gamecore.Provider, n int) ([]formation.Draw, error) {
	draws := make([]formation.Draw, n)
	var f C.x5_failure
	if C.x5_layout_draw_v1(p.Handle, p.Base, (*C.float)(unsafe.Pointer(unsafe.SliceData(draws))), C.size_t(n)*3, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	return draws, nil
}

func formationGenerator(p gamecore.Provider, place formation.Placement) formation.Generator {
	return formation.Generator{
		RandomFloat: func() (float32, error) {
			var draw [1]float32
			err := drawFigureFloats(p, draw[:])
			return draw[0], err
		},
		PlotSize: func() (float32, error) { return place.PlotSize, nil },
	}
}
func sourcePlacement(v C.x5_placement) formation.Placement {
	return formation.Placement{Origin: [3]float32{float32(v.xw), float32(v.yw), float32(v.zw)}, PlotSize: float32(v.plot_size), South: float32(v.south), Facing: float32(v.facing), Spacing: float32(v.spacing), SelectionIndex: int(v.index), SelectionCount: int(min(v.count, v.limit))}
}

func setupUnitBody(p gamecore.Provider, h *services, b *entityBinding) (*UnitBody, error) {
	if !h.catalog.DynamicUnitPaging() {
		return nil, errors.New("immediate model setup requires a unit constructor")
	}
	var raw C.x5_unit_layout
	var f C.x5_failure
	if C.x5_unit_layout_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &raw, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_unit_layout_drop(raw.storage)
	if e := Check(p); e != nil {
		return nil, e
	}
	required := make([]int, 0, int(raw.group_count))
	for _, n := range unsafe.Slice(raw.required, int(raw.group_count)) {
		required = append(required, int(n))
	}
	single := raw.single != 0
	groups, e := formation.Groups(int(raw.group_size), required, single, func(draws []float32) error { return drawFigureFloats(p, draws) })
	if e != nil {
		return nil, e
	}
	active, e := formation.PhysicalAlive(int(raw.group_size), int(raw.after_damage), single)
	if e != nil {
		return nil, e
	}

	if raw.has_combat_unit != 0 || raw.combat_timer > 0 {
		active = len(groups)
	}
	if e := h.ensureFormations(p); e != nil {
		return nil, e
	}
	name, e := h.codePage.Decode([]byte(C.GoString(raw.formation)))
	if e != nil {
		return nil, e
	}
	place := sourcePlacement(raw.place)
	result, e := h.entities.formations.Cold(name, int(raw.idle_event), func() (int, error) { return currentFormationEvent(p, b, int(raw.idle_event)) }, place, groups, active, formationGenerator(p, place),
		func(n int) ([]formation.Draw, error) { return layoutDraw(p, n) }, func(order []int) ([]float32, error) { return positionWarmups(p, order) })
	if e != nil {
		return nil, e
	}
	if e := h.placeOnTerrain(result.Members[:active]); e != nil {
		return nil, e
	}
	body := &UnitBody{
		formationType: name, idleEvent: int(raw.idle_event), animationSpeed: float32(raw.animation_speed),
		Unit: UnitRef{int(raw.owner), int(raw.id)}, Serial: b.Serial,
		X: int(raw.place.x), Y: int(raw.place.y), PlotSize: place.PlotSize,
		MoveSequences: [3]int{int(raw.move_sequences[0]), int(raw.move_sequences[1]), int(raw.move_sequences[2])}, InitialSequence: int(raw.initial_sequence), Formation: result.Formation, Event: result.Event,
		SourceAlive: int(raw.after_damage), SourceSize: int(raw.group_size), Single: single,
		Warmups: result.Warmups, Members: result.Members, Inactive: result.Inactive,
	}
	return body, h.positionUnitParent(b, place.Origin)
}

func currentFormationEvent(p gamecore.Provider, b *entityBinding, idle int) (int, error) {
	var f C.x5_failure
	event := idle
	var state C.x5_motion_source
	if C.x5_entity_source_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), C.X5_M_NOTIFY, -1, truth(b.Selected), 1, &state, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return 0, e
	}
	if state.group >= 0 && state.owner >= 0 {
		current := currentUnitMission(state, b.Selected)
		if current == int(state.build_order) {
			event = int(state.build_event)
		} else if current != int(state.idle) {
			var id, ticks C.int32_t
			if C.x5_entity_event_v1(p.Handle, p.Base, C.int(current), &id, &ticks, &f) == 0 {
				return 0, errors.New(C.GoString(&f.text[0]))
			}
			event = int(id)
		}
	}
	return event, Check(p)
}

func (h *services) setupEntity(b *entityBinding) error {
	live := activeClient.Load()
	if live == nil || live.host != h {
		return errors.New("entity setup outside its SDK lifetime")
	}
	p := live.provider
	if b.Kind == UnitEntity {
		if h.render.live {
			return h.setupCurrentUnitBody(p, b)
		}
		body, e := setupUnitBody(p, h, b)
		if e != nil {
			return e
		}
		body.Health, e = newUnitHealth(p)
		if e != nil {
			return e
		}
		if h.entities.bodyGeneration == ^uint64(0) {
			return errors.New("unit body generation overflow")
		}
		var previous uint64
		if b.UnitBody != nil {
			previous = b.UnitBody.Generation
			if err := b.UnitBody.runtime.retire(); err != nil {
				return err
			}
		}
		h.entities.bodyGeneration++
		body.Generation = h.entities.bodyGeneration
		b.UnitBody = body
		h.entities.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitSetup, Serial: b.Serial, Generation: body.Generation, PreviousGeneration: previous, Members: len(body.Members)})
		b.Removed = false
		if h.render.live {
			if err := h.newUnitBodyRuntime(b, func() (float32, error) {
				return detailFloat(p, "EFFECT_DEFAULT_SIZE")
			}); err != nil {
				return err
			}
		}
	} else {
		var raw C.x5_city_layout
		var f C.x5_failure
		if C.x5_city_layout_v1(p.Handle, p.Base, C.uintptr_t(b.sdk), &raw, &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
		if e := Check(p); e != nil {
			return e
		}
		h.entities.cityTimeFeed.Post(presentation.CityTimeEvent{Serial: b.Serial, Op: presentation.CityTimeSetup, MissionTicks: int32(raw.found_time)})
		b.cityFontPending = false
		b.CityBody = &CityBody{Owner: int(raw.owner), ID: int(raw.id), Serial: b.Serial, X: int(raw.x), Y: int(raw.y), Style: int(raw.style), Size: int(raw.size), Population: int(raw.population), Origin: [3]float32{float32(raw.xw), float32(raw.yw), float32(raw.zw)}}
	}
	h.entities.visualRevision++
	b.Removed = false
	return nil
}

func (h *services) positionUnitParent(b *entityBinding, point [3]float32) error {
	if h.landscape == nil {
		b.unitParent = unitParentPosition{}
		return nil
	}
	point[2] = 0
	z, err := h.landscape.HeightAt(point, true)
	if err != nil {
		return err
	}
	point[2] += z
	b.unitParent = unitParentPosition{point: point, placed: true}
	return nil
}

func (h *services) placeOnTerrain(slots []formation.Figure) error {
	for i := range slots {
		if h.landscape != nil {
			ground := slots[i].Point
			ground[2] = 0
			z, e := h.landscape.HeightAt(ground, true)
			if e != nil {
				return e
			}
			slots[i].Point[2] = z
		} else {
			slots[i].Point[2] = 0
		}
	}
	return nil
}

func positionWarmups(p gamecore.Provider, order []int) ([]float32, error) {
	source := make([]float32, len(order))
	if e := drawFigureFloats(p, source); e != nil {
		return nil, e
	}
	times := make([]float32, len(order))
	for i, member := range order {
		times[member] = float32(pc24.Add(pc24.Mul(float64(source[i]), 3), 1))
	}
	return times, nil
}

func (b *UnitBody) VisibleMembers() []formation.Figure {
	return b.Members[:len(b.Members)-b.Inactive]
}

func (h *services) positionEntity(b *entityBinding, x, y int) error {
	return h.placeUnitFormation(b, x, y, false)
}

func (h *services) placeUnitFormation(b *entityBinding, x, y int, moving bool) error {
	if b.UnitBody == nil {
		return nil
	}
	if b.UnitBody.runtime != nil {
		return h.unitPartial(b, nil, h.placeCurrentUnit(b, x, y, moving))
	}
	p := activeClient.Load().provider
	var raw C.x5_placement
	var f C.x5_failure
	if C.x5_unit_place_at(p.Handle, p.Base, C.uintptr_t(b.sdk), C.int(x), C.int(y), &raw, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return e
	}
	previous := b.UnitBody
	next := *previous
	next.X, next.Y = x, y
	place := sourcePlacement(raw)
	if e := h.positionUnitParent(b, place.Origin); e != nil {
		return e
	}
	visible := previous.VisibleMembers()
	if len(visible) == 0 {
		b.UnitBody = &next
		h.entities.visualRevision++
		return nil
	}
	moving = moving && (raw.group_index == 0 || (b.Selected && raw.group_index >= 0 && raw.group_index < raw.limit))
	if moving {
		next.Event = previous.idleEvent
	}
	row, err := h.entities.formations.Select(previous.formationType, next.Event, len(visible), formationGenerator(p, place))
	if err != nil {
		return err
	}
	next.Formation = row.ID
	groups := make([]int, len(visible))
	for i, member := range visible {
		groups[i] = member.MeshGroup
	}
	draws, e := layoutDraw(p, len(groups))
	if e != nil {
		return e
	}
	order := make([]int, len(groups))
	placed, e := formation.Layout(row, place, groups, draws, visible, false, order)
	if e != nil {
		return e
	}
	if !moving {
		warmups, err := positionWarmups(p, order)
		if err != nil {
			return err
		}
		next.Warmups = append(warmups, previous.Warmups[len(visible):]...)
	}
	if e = h.placeOnTerrain(placed); e != nil {
		return e
	}
	next.Members = append(placed, previous.Members[len(visible):]...)
	if h.entities.unitPresentation != nil {
		h.entities.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitMove, Serial: b.Serial, Generation: previous.Generation, Travel: &formation.Travel{Place: !moving, FromPlot: [2]int{previous.X, previous.Y}, ToPlot: [2]int{x, y}, PlotSize: place.PlotSize, From: visible, To: next.VisibleMembers(), Speed: previous.animationSpeed * place.PlotSize}})
	}
	b.UnitBody = &next
	h.entities.visualRevision++
	return nil
}
