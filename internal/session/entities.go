//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "entities.h"
*/
import "C"

import (
	"bonasusx5/internal/platform"
	"errors"
	"fmt"
	"runtime/cgo"
	"slices"
	"sort"
	"unsafe"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type EntityKind int

const (
	CityEntity       EntityKind = C.X5_CITY
	UnitEntity       EntityKind = C.X5_UNIT
	PlotParentEntity EntityKind = C.X5_PLOT_PARENT
	PlotGroundEntity EntityKind = C.X5_PLOT_GROUND
)

type EntityState struct {
	PlotBody                                     *terrain.PlotBody `json:",omitempty"`
	UnitBody                                     *UnitBody         `json:",omitempty"`
	CityBody                                     *CityBody         `json:",omitempty"`
	PreviousGraphicEra, GraphicEra               int
	EraRevision                                  uint64
	Serial                                       uint64
	LastMotion                                   EntityMotion
	SelectionMission                             int
	SelectionMissionRevision                     uint64
	Kind                                         EntityKind
	Visible, Selected, SiegeTower, PromotionGlow bool
	Positioned, Removed                          bool
	X, Y                                         int
	EnemyGlowRevision, PromotionLayersRevision   uint64
}

type EntitySnapshot struct {
	PlayerInfo                                          PlayerInfoPass
	Created, Destroyed, AbsentRiverUpdates, MotionCount uint64
	Live                                                []EntityState
}
type entityBinding struct {
	entityModelMetadata
	unitSpatialHost           *services
	unitSpatialOwner          *presentation.EntitySpatialOwner
	unitSpatial               *presentation.EntitySpatialEntry
	unitDamageOverride        float32
	unitRuntime               *unitBodyRuntime
	unitShared                bool
	unitFields                presentation.UnitEntityFields
	cityCurrent               *cityEntityRuntime
	unitTimeOrdinal           uint64
	cityLayout                *lsystem.CitySources
	cityBuildingPoints        map[int32][3]float32
	cityLayoutWaiting         bool
	cityLayoutGround          cityLayoutGround
	cityLayoutRetryTurn       int
	cityLayoutOrder           int
	unitParent                unitParentPosition
	cityFontPending           bool
	cityBillboard             cityBillboardPublication
	plotRegionMargin          float32
	plotRebuild               plotRebuildPhase
	plotPending               bool
	plotApplyPending          bool
	plotDelay                 float32
	plotVisible               plotVisibleState
	plotRandomWord            uint32
	plotRenderClass           int32
	plotFailure               error
	plotPoseActive            bool
	plotMaterializationActive bool
	plotFrameActive           bool
	plotDeparture             terrain.PlotDepartureCapture
	plotReply                 *terrain.PlotRegionReply
	plotBatches               *terrain.PlotBatchRows
	plotCurrent               *terrain.PlotCurrentBuilder
	plotSoundDebt             []entityAudioLease
	parent, ground            unsafe.Pointer
	rate                      float32
	EntityState
	sdk uintptr
}
type entityRegistry struct {
	fortifyPath                                     *int32
	beforePlotRetire                                func(*entityBinding) error
	time                                            entityTimeList[presentation.EntitySpatialModel]
	unitTimeOrdinal                                 uint64
	unitTextDisabled                                *bool
	bodyGeneration                                  uint64
	unitPresentation                                *formation.UnitPresentationFeed
	unitConstructed                                 bool
	cityTimeFeed                                    *presentation.CityTimeFeed
	effectAssets                                    *presentation.EffectAssets
	effectInfo                                      map[string]presentation.EffectModel
	currentEffects                                  map[string]*presentation.CurrentEffect
	infoDirtyWrites                                 [2]uint64
	cityBar                                         cityBarArt
	hideCityFX                                      bool
	infoPass                                        PlayerInfoPass
	plotHolders                                     map[uint64]unsafe.Pointer
	plotQueue                                       []*terrain.PlotRegionRequest
	plotCircles                                     terrain.PlotCircleRegistry
	forestDefaultRadius                             *float32
	plotDefinition                                  *lsystem.Definition
	plotDepartures                                  map[string]*nap.PlotAction
	plotImprovements                                map[string]int
	plotDetails                                     *lsystem.PlotDetail
	plotGroundOffsets                               *terrain.PlotGroundOffsets
	plotPool                                        *lsystem.InstancePool
	initialAlpha                                    *bool
	formations                                      formation.Catalog
	visualRevision                                  uint64
	byHolder                                        map[unsafe.Pointer]*entityBinding
	unitOrder                                       []*entityBinding
	bySDK                                           map[uintptr]unsafe.Pointer
	created, destroyed, absentRiverUpdates, motions uint64
	motionFeed                                      *EntityMotionFeed
	lastMotion                                      EntityMotion
}

func (r *entityRegistry) create(sdk uintptr, kind EntityKind) (unsafe.Pointer, error) {
	if sdk == 0 || (kind != UnitEntity && kind != CityEntity) || r.bySDK[sdk] != nil {
		return nil, errors.New("invalid or duplicate SDK city/unit binding")
	}
	return r.allocate(sdk, kind)
}
func (r *entityRegistry) allocate(sdk uintptr, kind EntityKind) (unsafe.Pointer, error) {
	if r.created == ^uint64(0) {
		return nil, errors.New("entity serial overflow")
	}
	if r.bySDK == nil {
		r.bySDK = make(map[uintptr]unsafe.Pointer)
		r.byHolder = make(map[unsafe.Pointer]*entityBinding)
	}

	ptr := C.malloc(1)
	r.created++
	if sdk != 0 {
		r.bySDK[sdk] = ptr
	}
	r.byHolder[ptr] = &entityBinding{EntityState: EntityState{Serial: r.created, Kind: kind, PreviousGraphicEra: -1, GraphicEra: -1}, sdk: sdk}
	if kind == CityEntity {
		r.cityTimeFeed.Post(presentation.CityTimeEvent{Serial: r.created, Op: presentation.CityTimeCreate})
	} else if kind == PlotParentEntity || kind == PlotGroundEntity {
		b := r.byHolder[ptr]
		b.unitFields = presentation.NewUnitEntityFields()
		if kind == PlotParentEntity {
			b.plotDelay = -1
			b.plotVisible = newPlotVisibleState()
			b.plotRandomWord = 7
		}
	} else if kind == UnitEntity {
		r.unitOrder = nil
		b := r.byHolder[ptr]
		b.unitFields = presentation.NewUnitEntityFields()
		b.unitDamageOverride = -1
		b.unitRuntime = newUnitParentRuntime(b)
		r.unitConstructed = true
		r.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitCreate, Serial: r.created})
	}
	return ptr, nil
}

func (r *entityRegistry) removeBody(b *entityBinding) error {
	if b.UnitBody != nil && b.UnitBody.runtime != nil {
		if err := b.UnitBody.runtime.retire(); err != nil {
			return err
		}
	}
	if b.UnitBody != nil {
		r.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitRemove, Current: b.UnitBody.runtime != nil, Serial: b.Serial, Generation: b.UnitBody.Generation})
	}
	if b.Kind == PlotParentEntity || b.Kind == PlotGroundEntity {
		r.plotCircles.Remove(b.Serial)
	}
	if b.UnitBody != nil || b.CityBody != nil || b.Kind == PlotParentEntity || b.Kind == PlotGroundEntity {
		r.visualRevision++
	}
	delete(r.cityBar.bodies, b.Serial)
	b.unitParent = unitParentPosition{}
	b.UnitBody = nil
	b.CityBody = nil
	b.cityBuildingPoints = nil
	b.cityBillboard = cityBillboardPublication{}
	b.cityFontPending = false
	b.Removed = true
	return nil
}

func (r *entityRegistry) destroy(ptr unsafe.Pointer) (EntityKind, error) {
	b := r.byHolder[ptr]
	if b == nil {
		return 0, errors.New("SDK attempted to destroy an unknown entity")
	}
	if b.parent != nil {
		return 0, errors.New("Ground must be released by its owning PlotBuilder")
	}
	if b.Kind == PlotParentEntity {
		if err := r.retirePlotPublication(b); err != nil {
			return 0, err
		}
		if err := b.retirePlotSounds(); err != nil {
			return 0, err
		}
	}
	if b.plotCurrent != nil && b.Kind == PlotParentEntity {
		if err := b.plotCurrent.FinishPendingReset(b.plotBatches); err != nil {
			return 0, err
		}

		if err := b.plotCurrent.BeginParentRelease(); err != nil {
			return 0, err
		}
	}
	if b.ground != nil {
		child := r.byHolder[b.ground]
		if child == nil || child.Kind != PlotGroundEntity || child.parent != ptr {
			return 0, errors.New("invalid Plot/Ground lifetime")
		}
		r.plotCircles.Remove(b.Serial)
		child.parent = nil
		if _, err := r.destroy(b.ground); err != nil {
			child.parent = ptr
			return 0, err
		}

		b.ground = nil
	}
	if b.plotCurrent != nil && b.Kind == PlotGroundEntity {
		if err := b.plotCurrent.ReleaseGround(); err != nil {
			return 0, err
		}
		b.plotCurrent = nil
	}
	if b.plotBatches != nil {

		if err := b.plotBatches.Release(); err != nil {
			return 0, err
		}
		b.plotBatches = nil
	}
	if b.plotCurrent != nil && b.Kind == PlotParentEntity {
		if err := b.plotCurrent.ReleaseParent(); err != nil {
			return 0, err
		}
		b.plotCurrent = nil
	}
	if b.Kind == CityEntity {
		r.cityTimeFeed.Post(presentation.CityTimeEvent{Serial: b.Serial, Op: presentation.CityTimeDestroy})
	}
	if b.Kind == UnitEntity {
		if err := b.retireUnitRuntime(); err != nil {
			return 0, err
		}
	}
	var destroyCurrent bool
	var destroyGeneration uint64
	if b.UnitBody != nil && b.UnitBody.runtime != nil {
		destroyCurrent, destroyGeneration = true, b.UnitBody.Generation
	}
	if err := r.removeBody(b); err != nil {
		return 0, err
	}
	if b.sdk != 0 {
		delete(r.bySDK, b.sdk)
	}
	if b.Kind == UnitEntity {
		r.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitDestroy, Current: destroyCurrent, Serial: b.Serial, Generation: destroyGeneration})
		r.unitOrder = nil
	}
	delete(r.plotHolders, b.Serial)
	delete(r.byHolder, ptr)
	C.free(ptr)
	r.destroyed++
	return b.Kind, nil
}
func (r *entityRegistry) finish() error {
	r.unitOrder = nil
	if r.effectAssets != nil {
		r.effectAssets.Close()
		r.effectAssets = nil
	}
	r.effectInfo = nil
	r.currentEffects = nil
	n := len(r.byHolder)
	if n == 0 {
		return nil
	}
	var failure error
	for p, b := range r.byHolder {
		if b.Kind == PlotParentEntity || b.Kind == PlotGroundEntity {

			if b.parent != nil {
				if r.byHolder[b.parent] == nil {
					failure = errors.Join(failure, errors.New("Plot Ground lost its owning entity during finish"))
				}
				continue
			}
			if _, err := r.destroy(p); err != nil {
				failure = errors.Join(failure, err)
			}
			continue
		}
		if b.Kind == UnitEntity {
			if err := b.retireUnitRuntime(); err != nil {
				failure = errors.Join(failure, err)
				continue
			}
		}
		C.free(p)
		delete(r.byHolder, p)
		if b.sdk != 0 {
			delete(r.bySDK, b.sdk)
		}
	}
	return errors.Join(fmt.Errorf("GC.uninit left %d live native entity bindings", n), failure)
}
func (r *entityRegistry) snapshot() EntitySnapshot {
	v := EntitySnapshot{PlayerInfo: r.infoPass, MotionCount: r.motions, Created: r.created, Destroyed: r.destroyed, AbsentRiverUpdates: r.absentRiverUpdates}
	for _, b := range r.byHolder {
		state := b.EntityState
		if b.Kind == UnitEntity {
			state.Selected = b.unitFields.Flags&0x80 != 0
		}
		state.UnitBody = snapshotUnitBody(state.UnitBody)
		if state.CityBody != nil {
			city := *state.CityBody
			city.Billboard = city.Billboard.Clone()
			city.Effects.Names = slices.Clone(city.Effects.Names)
			city.Effects.Models = slices.Clone(city.Effects.Models)
			state.CityBody = &city
		}
		if state.PlotBody != nil {
			plot := *state.PlotBody
			state.PlotBody = &plot
		}
		v.Live = append(v.Live, state)
	}
	sort.Slice(v.Live, func(i, j int) bool { return v.Live[i].Serial < v.Live[j].Serial })
	return v
}

func Entities(p gamecore.Provider) (EntitySnapshot, error) {
	if err := Check(p); err != nil {
		return EntitySnapshot{}, err
	}
	return activeClient.Load().host.entities.snapshot(), nil
}
func entityHost(token C.uintptr_t) *services {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed {
		h.fail(errors.New("SDK entity callback outside owning session"))
		return nil
	}
	return h
}

//export x5_host_done
func x5_host_done(token C.uintptr_t) C.int {
	if h := entityHost(token); h != nil && h.done {
		return 1
	}
	return 0
}

//export x5_entity_create
func x5_entity_create(token C.uintptr_t, object C.uintptr_t, kind C.int) unsafe.Pointer {
	h := entityHost(token)
	if h == nil {
		return nil
	}
	p, e := h.entities.create(uintptr(object), EntityKind(kind))
	if e != nil {
		h.fail(e)
	}
	return p
}

//export x5_entity_destroy
func x5_entity_destroy(token C.uintptr_t, ptr unsafe.Pointer) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	k, err := h.destroyEntity(ptr)
	if err != nil {
		h.fail(err)
	}
	return C.int(k)
}

func (h *services) destroyEntity(ptr unsafe.Pointer) (EntityKind, error) {
	if binding := h.entities.byHolder[ptr]; binding != nil && binding.Kind == UnitEntity {

		if binding.UnitBody != nil && binding.UnitBody.runtime != nil {
			if err := binding.UnitBody.runtime.retire(); err != nil {
				return 0, err
			}
		} else {
			var provider gamecore.Provider
			if client := activeClient.Load(); client != nil && client.host == h {
				provider = client.provider
			}
			if err := h.retireUnitSelection(provider, binding, true); err != nil {
				return 0, err
			}
		}
	}
	k, err := h.entities.destroy(ptr)
	if err == nil && k == UnitEntity {
		err = h.invalidateUnitIndicators()
	}
	return k, err
}

//export x5_entity_missing
func x5_entity_missing(token C.uintptr_t, which *C.char) {
	if h := entityHost(token); h != nil {
		h.fail(fmt.Errorf("unavailable SDK entity operation: %s", C.GoString(which)))
	}
}

//export x5_entity_update
func x5_entity_update(token C.uintptr_t, ptr unsafe.Pointer, op, x, y C.int) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	if op == C.X5_E_RIVER_NULL && ptr == nil {
		h.entities.absentRiverUpdates++
		return 0
	}

	if v := h.plots.handles[ptr]; v != nil && v.flag != nil {
		f := flagRecord(h, ptr)
		if f == nil {
			return 0
		}
		switch op {
		case C.X5_E_SELECTED:
			return truth(f.state.Selected)
		case C.X5_E_VISIBLE:
			if f.hidden != (x == 0) {
				f.hidden = x == 0
				h.entities.visualRevision++
			}
			return 0
		}
		h.fail(fmt.Errorf("unsupported generic SDK entity operation %d on a flag", op))
		return 0
	}
	b := h.entities.byHolder[ptr]
	if b == nil {
		h.fail(errors.New("SDK referenced an unknown entity"))
		return 0
	}
	switch op {
	case C.X5_E_SELECTED:
		if b.Kind == UnitEntity {
			return truth(b.unitFields.Flags&0x80 != 0)
		}
		if b.Selected {
			return 1
		}
		return 0
	case C.X5_E_SETUP:
		if e := h.setupEntity(b); e != nil {
			h.fail(e)
		}
		return 0
	case C.X5_E_REMOVE:
		if b.Kind == UnitEntity {
			var provider gamecore.Provider
			if client := activeClient.Load(); client != nil && client.host == h {
				provider = client.provider
			}
			if err := h.retireUnitSelection(provider, b, false); err != nil {
				h.fail(err)
				return 0
			}
			if b.UnitBody != nil && b.UnitBody.runtime != nil {

				h.entities.unitPresentation.Post(formation.UnitEvent{Op: formation.UnitRemove, Current: true, Serial: b.Serial, Generation: b.UnitBody.Generation})
				return 0
			}
		}
		if b.Kind == CityEntity {
			h.entities.cityTimeFeed.Post(presentation.CityTimeEvent{Serial: b.Serial, Op: presentation.CityTimeRemove})
		}
		if err := h.entities.removeBody(b); err != nil {
			h.fail(err)
		}
		return 0
	case C.X5_E_VISIBLE:
		if b.Kind == CityEntity {
			h.entities.cityTimeFeed.Post(presentation.CityTimeEvent{Serial: b.Serial, Op: presentation.CityTimeVisible, Visible: x != 0})
		}
		if b.Kind == UnitEntity {
			b.setUnitVisible(x != 0)
		}
		b.Visible = x != 0
		return 0
	}
	if b.Kind != UnitEntity {
		h.fail(errors.New("unit operation on a non-unit entity"))
		return 0
	}
	switch op {
	case C.X5_E_GRAPHIC_ERA:
		client := activeClient.Load()
		if client == nil || client.host != h {
			h.fail(errors.New("SDK era change outside active session"))
			return 0
		}
		var current C.int32_t
		var eras C.size_t
		var f C.x5_failure
		if C.x5_entity_era_v1(client.provider.Handle, client.provider.Base, C.uintptr_t(b.sdk), &current, &eras, &f) == 0 {
			h.fail(errors.New(C.GoString(&f.text[0])))
			return 0
		}
		if x < -1 || x >= 0 && uint64(x) >= uint64(eras) || current < -1 || current >= 0 && uint64(current) >= uint64(eras) {
			h.fail(fmt.Errorf("graphic era %d -> %d outside %d SDK eras", x, current, eras))
			return 0
		}
		if h.entities.visualRevision == ^uint64(0) {
			h.fail(errors.New("entity visual revision overflow"))
			return 0
		}
		h.entities.visualRevision++
		b.PreviousGraphicEra = int(x)
		b.GraphicEra = int(current)
		b.EraRevision = h.entities.visualRevision
	case C.X5_E_SELECTION_MISSION:
		b.SelectionMission = int(x)
		b.SelectionMissionRevision++
	case C.X5_E_POSITION:
		if e := h.positionEntity(b, int(x), int(y)); e != nil {
			h.fail(e)
			return 0
		}
		b.Positioned = true
		b.X = int(x)
		b.Y = int(y)
	case C.X5_E_PROMOTION:
		if b.UnitBody != nil && b.UnitBody.runtime != nil {
			client := activeClient.Load()
			q := unitSubQueries{provider: client.provider, host: h, binding: b, body: b.UnitBody, parent: true}
			if err := b.UnitBody.runtime.setParentOverlay(q, unitParentOverlay8C, x != 0); err != nil {
				h.fail(err)
				return 0
			}
		}
		b.PromotionGlow = x != 0
	case C.X5_E_ENEMY:
		if b.UnitBody != nil && b.UnitBody.runtime != nil {
			client := activeClient.Load()
			q := unitSubQueries{provider: client.provider, host: h, binding: b, body: b.UnitBody, parent: true}
			if err := b.UnitBody.runtime.updateEnemyOverlay(q); err != nil {
				h.fail(err)
				return 0
			}
		}
		b.EnemyGlowRevision++
		if err := h.invalidateUnitIndicators(); err != nil {
			h.fail(err)
		}
	case C.X5_E_PROMOTION_LAYERS:
		b.PromotionLayersRevision++
	case C.X5_E_SIEGE_SET:
		b.SiegeTower = x != 0
	case C.X5_E_SIEGE_GET:
		if b.SiegeTower {
			return 1
		}
	default:
		h.fail(fmt.Errorf("unknown SDK entity operation %d", op))
	}
	return 0
}

func AttachCityEntityTime(p gamecore.Provider, feed *presentation.CityTimeFeed) (func(), error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	r := &h.entities
	if feed == nil || r.cityTimeFeed != nil {
		return nil, errors.New("invalid or duplicate city time observer")
	}
	for _, b := range r.byHolder {
		if b.Kind == CityEntity {
			return nil, errors.New("city time observer requires the original constructor history")
		}
	}
	r.cityTimeFeed = feed
	return func() { r.cityTimeFeed = nil }, nil
}

func AttachUnitPresentation(p gamecore.Provider, feed *formation.UnitPresentationFeed) (func(), error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	r := &h.entities
	if r.unitPresentation != nil || feed == nil || feed.Mark() != 0 {
		return nil, errors.New("invalid or reused unit presentation consumer")
	}
	if r.unitConstructed {
		return nil, errors.New("unit presentation requires the original constructor history")
	}
	r.unitPresentation = feed
	detached := false
	return func() {
		if !detached {
			detached = true
			if r.unitPresentation == feed {
				r.unitPresentation = nil
			}
		}
	}, nil
}
