//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "plot_scene.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type PlotVisual struct {
	feature                *terrain.FeatureInstance
	featureEdits           []terrain.FeatureEdit
	featurePick            *featurePickState
	route                  *terrain.RouteInstance
	river                  *terrain.RiverInstance
	flag                   *worldFlagRecord
	yield                  *yieldSymbolOwner
	Serial                 uint64
	Kind, ID, Offset, Type int
	X, Y                   int
	Hidden                 bool
	Alpha, Scale           float32
	Yields                 []terrain.YieldAmount
	Point                  [3]float32
	Positioned, Era        uint64
}
type plotScene struct {
	culture            *terrain.CultureBorders
	cultureViewer      [2]int
	yieldLayer         *terrain.YieldLayer
	yieldDirty         bool
	yieldOrder         []*yieldSymbolOwner
	yieldRoots         *presentation.OrdinaryRootSet
	yieldScratch       []nap.CurrentImportIdentity
	flagOrder          []worldFlagHolder
	gridMode           bool
	bridges            bridgeManager
	cityRegionRevision uint64
	featureTags        map[featureTagKey]string
	featureRigs        map[string]*nap.Rig
	routes             *terrain.RouteTable
	globeTexture       presentation.GlobeTextureChanges
	layers             *presentation.PlotLayers
	markView           *terrain.PlotMarks
	markRevision       uint64
	highlight          unsafe.Pointer
	fog                *presentation.MinimapFog
	fogStack           []presentation.FogOfWarMode
	fogMode            presentation.FogOfWarMode
	fogEffect          *FogEffect
	planes             *terrain.PlaneSet
	water              *worldWater
	waterOption        WorldWaterOption
	initialEntry       *graphicsEntry
	renderQuality      *int32
	tiles              tileArtStore
	requested, live    bool
	centerUnitCurrent  bool
	serial             uint64
	pendingFlags       []*worldFlagRecord
	flagPool           []unsafe.Pointer
	activeFlags        []unsafe.Pointer
	handles            map[unsafe.Pointer]*PlotVisual
}

func SelectGraphicalWorld(p gamecore.Provider) error {
	return SelectGraphicalWorldWithWater(p, WorldWaterOption{})
}

func SelectGraphicalWorldWithWater(p gamecore.Provider, option WorldWaterOption) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if !h.mappedClient || h.mapScript != nil {
		return errors.New("graphics needs the mapped client before world setup")
	}
	if h.plots.water != nil || h.plots.live {
		return errors.New("cannot change the water material of an active landscape")
	}
	h.plots.waterOption = option
	h.plots.requested = true
	return nil
}
func (h *services) startGraphics(p gamecore.Provider) error {
	if !h.plots.requested {
		return nil
	}
	if h.render.live {

		if err := h.initAnimationDefaults(p); err != nil {
			return err
		}
		if err := h.startEntitySpatial(p); err != nil {
			return err
		}
		if err := h.startMainCamera(p); err != nil {
			return err
		}
	}
	if e := BindWindowLandscape(p); e != nil {
		return e
	}
	if h.landscape == nil {
		return errors.New("graphical SDK setup requires the active world height source")
	}
	if e := h.initFog(p); e != nil {
		return e
	}
	if !h.render.live && h.plots.waterOption.Assets != nil {
		return errors.New("projected water requires the WORLD renderer")
	}
	if h.render.live {
		if err := h.plots.initWater(p); err != nil {
			return err
		}
		planes, err := h.terrainPlaneSources(p)
		if err != nil {
			return err
		}
		h.plots.planes = planes

		if err := h.initCurrentFog(p); err != nil {
			return err
		}
		if err := h.initCurrentGlobe(p); err != nil {
			return err
		}
		if err := h.startEntityModelAux(); err != nil {
			return err
		}
		if err := h.startTriggeredEffects(); err != nil {
			return err
		}
	}
	h.plots.handles = make(map[unsafe.Pointer]*PlotVisual)

	h.animationAssociations = newAnimationAssociations()
	if err := setSDKGraphicsInitialized(p, true); err != nil {
		return err
	}
	h.plots.bridges.dirty = true
	h.plots.live = true
	h.cameraLooked = false
	return nil
}

func setSDKGraphicsInitialized(p gamecore.Provider, enabled bool) error {
	var value C.int
	if enabled {
		value = 1
	}
	var failure C.x5_failure
	if C.x5_graphics_flag(p.Handle, p.Base, value, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (h *services) stopGraphics(p gamecore.Provider) error {

	if h == nil || !h.done {
		return errors.New("terminal graphics shutdown requires actual App Done")
	}

	if h.plots.live {
		if err := setSDKGraphicsInitialized(p, false); err != nil {
			return err
		}
		h.plots.live = false
	}
	return h.releaseWorldGraphics(p)
}

func (h *services) releaseWorldGraphics(p gamecore.Provider) error {

	h.entities.time.clear()
	h.engineSelection.entries.Init()
	if h.render.spatial != nil {
		h.render.spatial.RetireSelectionBuffer()
	}
	if h.plots.fogEffect != nil {
		if err := h.retireCurrentFog(p); err != nil {
			return err
		}
	}

	if err := h.retireLaunch(); err != nil {
		return err
	}

	if h.globeRenderer != nil || h.globePending != nil || h.globeLayers != nil && h.globeLayers.textureCall != nil {
		if err := h.retireCurrentGlobe(p); err != nil {
			return err
		}
	}
	if err := h.finishEntitySpatial(); err != nil {
		return err
	}
	if err := h.retireMainCamera(); err != nil {
		return err
	}

	h.animationAssociations.close()

	if err := h.clearTriggeredEffects(); err != nil {
		return err
	}
	if err := h.mainCameraViews.retire(); err != nil {
		return err
	}
	h.mainCameraTree = nil
	h.render.spatialFrame.retire()
	h.render.entityRefusals = nil
	return nil
}

func (p *plotScene) forgetHolder(ptr unsafe.Pointer) {
	if v := p.handles[ptr]; v != nil {
		if v.yield != nil {
			p.yieldOrder = nil
		}
		if v.flag != nil {
			p.flagOrder = nil
		}
	}
	delete(p.handles, ptr)
}

func (h *services) finishPlots() error {
	if err := h.retireWorldFlags(); err != nil {
		return err
	}
	for _, ptr := range h.plots.flagPool {
		h.plots.forgetHolder(ptr)
		C.free(ptr)
	}
	h.plots.flagPool = nil
	h.plots.activeFlags = nil

	for ptr, v := range h.plots.handles {
		if v.yield == nil {
			continue
		}
		if err := v.yield.retire(); err != nil {
			return err
		}
		if v.yield.dropRequested {
			h.plots.forgetHolder(ptr)
			C.free(ptr)
		}
	}
	n := len(h.plots.handles)
	for k := range h.plots.handles {
		C.free(k)
	}
	h.plots.handles = nil
	h.plots.yieldOrder, h.plots.yieldRoots, h.plots.yieldScratch, h.plots.flagOrder = nil, nil, nil, nil
	h.plots.yieldLayer, h.plots.yieldDirty = nil, false
	h.plots.gridMode = false
	h.plots.culture = nil
	h.plots.globeTexture = presentation.GlobeTextureChanges{}
	h.plots.fog = nil
	h.plots.water = nil
	h.plots.planes = nil
	h.plots.waterOption = WorldWaterOption{}
	h.plots.layers = nil
	h.plots.markView, h.plots.markRevision = nil, 0
	h.plots.highlight = nil
	h.plots.tiles = tileArtStore{}
	h.plots.routes = nil
	h.plots.bridges = bridgeManager{}
	h.plots.featureTags = nil
	h.plots.featureRigs = nil
	if n != 0 {
		return fmt.Errorf("GameCore retained %d plot visuals after uninit", n)
	}
	return nil
}

//export x5_plot_create
func x5_plot_create(token C.uintptr_t, kind, initial C.int) unsafe.Pointer {
	h := entityHost(token)
	if h == nil {
		return nil
	}
	if !h.plots.live || h.plots.serial == math.MaxUint64 {
		h.fail(errors.New("plot constructor outside its graphical world"))
		return nil
	}
	h.plots.serial++
	ptr := C.malloc(1)
	if ptr == nil {
		h.fail(errors.New("plot constructor could not allocate its native holder"))
		return nil
	}
	v := &PlotVisual{Serial: h.plots.serial, Kind: int(kind), Type: int(initial), X: -1, Y: -1}
	h.plots.handles[ptr] = v
	if kind == C.X5_P_YIELD && h.render.live {
		v.yield = newYieldSymbolOwner(h, v, ptr)
	}
	return ptr
}

//export x5_plot_drop
func x5_plot_drop(token C.uintptr_t, ptr unsafe.Pointer, kind C.int) {
	if ptr == nil {
		return
	}
	h := entityHost(token)
	if h == nil {
		return
	}
	v := h.plots.handles[ptr]
	if v == nil || v.Kind != int(kind) {
		h.fail(errors.New("unknown plot visual in destroy"))
		return
	}
	if v.yield != nil {
		v.yield.dropRequested = true
		if err := v.yield.retire(); err != nil {
			h.fail(err)
			return
		}
	}

	h.plots.forgetHolder(ptr)
	if v.Kind == C.X5_P_RIVER || v.Kind == C.X5_P_ROUTE {
		h.plots.bridges.dirty = true
		h.entities.visualRevision++
	}
	if v.river != nil && !v.Hidden {
		h.plots.cityRegionRevision++
	}
	if v.feature != nil || v.Kind == C.X5_P_RIVER && v.river != nil || v.Kind == C.X5_P_ROUTE && v.X >= 0 && v.Y >= 0 {
		if err := h.noteMinimapPlot(v.X, v.Y); err != nil {
			h.fail(err)
		}
	}
	if v.Kind == C.X5_P_YIELD && !v.Hidden {
		h.plots.yieldDirty = true
	}
	if v.feature != nil {
		h.entities.visualRevision++
	}
	C.free(ptr)
}

//export x5_plot_init
func x5_plot_init(token C.uintptr_t, ptr unsafe.Pointer, id, offset, typ, x, y C.int) {
	h := entityHost(token)
	if h == nil {
		return
	}
	v := h.plots.handles[ptr]
	if v == nil || !h.plots.live {
		h.fail(errors.New("initialize unknown plot visual"))
		return
	}
	v.ID, v.Offset, v.Type, v.X, v.Y = int(id), int(offset), int(typ), int(x), int(y)
	if v.Kind == C.X5_P_YIELD {
		if v.yield != nil {
			client := activeClient.Load()
			if client == nil || client.host != h {
				h.fail(errors.New("yield init lost its active SDK owner"))
				return
			}
			if err := v.yield.initialize(client.provider, func() error { return h.positionYieldSymbol(client.provider, v) }); err != nil {
				h.fail(v.yield.failed("initialize plot scene", err))
				return
			}
		}
		h.plots.yieldDirty = true
		return
	}
	if v.Kind == C.X5_P_FEATURE {
		if e := h.resetFeature(activeClient.Load().provider, v, ptr); e != nil {
			h.fail(e)
			return
		}
	}
	if v.Kind == C.X5_P_ROUTE {
		if e := h.loadRoute(activeClient.Load().provider, v, ptr); e != nil {
			h.fail(e)
			return
		}
	}
	if v.Kind == C.X5_P_RIVER {
		h.plots.bridges.dirty = true
		if err := h.initRiver(activeClient.Load().provider, v, ptr); err != nil {
			h.fail(err)
			return
		}
	}
	h.entities.visualRevision++
}

//export x5_plot_value
func x5_plot_value(token C.uintptr_t, ptr unsafe.Pointer, op, a, b C.int, real C.float) C.int {
	h := entityHost(token)
	if h == nil {
		return 0
	}
	v := h.plots.handles[ptr]
	if v == nil {
		h.fail(errors.New("unknown plot visual in SDK callback"))
		return 0
	}
	if v.yield != nil {
		value, err := h.yieldPlotValue(v, op, a, b, real)
		if err != nil {
			h.fail(v.yield.failed("SDK value", err))
		}
		return value
	}
	switch op {
	case C.X5_P_ID:
		return C.int(v.ID)
	case C.X5_P_TYPE:
		return C.int(v.Type)
	case C.X5_P_HIDDEN:
		return truth(v.Hidden)
	case C.X5_P_HIDE:

		if v.Hidden == (a != 0) {
			return 0
		}
		if v.river != nil {
			h.plots.cityRegionRevision++
		}
		v.Hidden = a != 0
	case C.X5_P_ALPHA:
		if v.Alpha == float32(real) {
			return 0
		}
		v.Alpha = float32(real)
	case C.X5_P_SCALE:
		if v.Scale == float32(real) {
			return 0
		}
		v.Scale = float32(real)
	case C.X5_P_YIELD_ROW:
		v.Yields = append(v.Yields, terrain.YieldAmount{Type: int(a), Count: int(b)})
	case C.X5_P_POSITION:
		if v.Kind == C.X5_P_RIVER {
			return x5_river_position(token, ptr)
		}
		yield := v.Kind == C.X5_P_YIELD
		point, e := h.plotVisualPoint(activeClient.Load().provider, v)
		if e != nil {
			h.fail(e)
			return 0
		}
		if yield && v.Positioned != 0 && v.Point == point {
			return 0
		}
		moved := v.feature != nil && v.Positioned != 0 && v.Point != point
		v.Point = point
		if moved {
			if e := h.noteMinimapPlot(v.X, v.Y); e != nil {
				h.fail(e)
			}
		}
		v.Positioned++
	case C.X5_P_CONNECTIONS:
		if v.route == nil {
			return 0
		}
		return C.int(v.route.Key)
	case C.X5_P_ERA:
		if e := h.routeEra(v, ptr); e != nil {
			h.fail(e)
		}
		return 0
	default:
		h.fail(errors.New("unknown plot visual mutation"))
		return 0
	}
	if v.Kind == C.X5_P_YIELD {
		if v.Hidden && op != C.X5_P_HIDE {
			return 0
		}
		h.plots.yieldDirty = true
		return 0
	}
	h.entities.visualRevision++
	return 0
}

func (h *services) plotVisualPoint(p gamecore.Provider, v *PlotVisual) ([3]float32, error) {
	return h.sdkPlotPoint(p, v.X, v.Y, v.Offset, v.Kind)
}

func (h *services) sdkPlotPoint(p gamecore.Provider, x, y, offset, kind int) ([3]float32, error) {
	var source C.x5_plot_point
	var f C.x5_failure
	yield := kind == C.X5_P_YIELD
	if C.x5_plot_position_source(p.Handle, p.Base, C.int(x), C.int(y), C.int(offset), truth(yield), &source, &f) == 0 {
		return [3]float32{}, errors.New(C.GoString(&f.text[0]))
	}
	if h.landscape == nil {
		return [3]float32{}, errors.New("plot position lacks its actual Landscape")
	}
	z, err := h.landscape.HeightAt([3]float32{float32(source.query_x), float32(source.query_y), 0}, yield || kind == C.X5_P_ROUTE || kind == C.X5_P_FEATURE)
	if err != nil {
		return [3]float32{}, err
	}
	if yield || kind == C.X5_P_FEATURE {
		z += 6
	}
	return [3]float32{float32(source.x), float32(source.y) + float32(source.offset_y), z}, nil
}
func (h *services) positionYieldSymbol(p gamecore.Provider, v *PlotVisual) error {
	point, err := h.plotVisualPoint(p, v)
	if err != nil {
		return err
	}
	v.Point, v.Positioned = point, v.Positioned+1
	return v.yield.setPosition(point)
}

func (h *services) yieldPlotValue(v *PlotVisual, op, a, b C.int, real C.float) (C.int, error) {
	m := v.yield
	switch op {
	case C.X5_P_ID:
		return C.int(v.ID), nil
	case C.X5_P_TYPE:
		return C.int(v.Type), nil
	case C.X5_P_HIDDEN:
		return truth(m.fields.Flags&0x20 == 0), nil
	}
	if err := m.check(); err != nil {
		return 0, err
	}
	var err error
	switch op {
	case C.X5_P_HIDE:
		m.fields.Visible(a == 0)
		v.Hidden = a != 0
	case C.X5_P_ALPHA:
		err = m.setAlpha(float32(real))
		v.Alpha = m.alpha
	case C.X5_P_SCALE:
		err = m.setScale(float32(real))
		v.Scale = m.fields.TargetScale
	case C.X5_P_YIELD_ROW:
		v.Yields = append(v.Yields, terrain.YieldAmount{Type: int(a), Count: int(b)})
	case C.X5_P_POSITION:
		client := activeClient.Load()
		if client == nil || client.host != h {
			return 0, errors.New("yield position lost active SDK caller")
		}
		err = h.positionYieldSymbol(client.provider, v)
	default:
		return 0, errors.New("unknown physical yield SDK mutation")
	}
	if err != nil {
		return 0, err
	}
	if !v.Hidden || op == C.X5_P_HIDE {
		h.plots.yieldDirty = true
	}
	return 0, nil
}
