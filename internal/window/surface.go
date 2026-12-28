//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "lighting.h"
#include "scene.h"
*/
import "C"
import (
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"fmt"
	"image"
	"math"
	"unsafe"
)

type LandReport struct {
	WaterRecording                                               *WaterRecordingReport    `json:",omitempty"`
	WaterNoDraw                                                  *WaterNoDrawReport       `json:",omitempty"`
	TerrainPlanes                                                []SceneTexture           `json:",omitempty"`
	CameraOverlays                                               []SceneTexture           `json:",omitempty"`
	YieldSymbols                                                 *YieldSymbolReport       `json:",omitempty"`
	Frame                                                        *presentation.WorldFrame `json:",omitempty"`
	MappedTerrain                                                *MappedTerrainReport     `json:",omitempty"`
	Culture                                                      CultureReport
	Grid                                                         bool
	GridTextures                                                 []SceneTexture `json:",omitempty"`
	PlotIndicatorLayer                                           string         `json:",omitempty"`
	PlotIndicatorCount, PlotIndicatorVisible                     int            `json:",omitempty"`
	UnitRunStarts, UnitRunReturns                                uint64
	LastUnitRunKF, LastUnitRunIssue                              string                `json:",omitempty"`
	Walls                                                        []WallGroupReport     `json:",omitempty"`
	Bridges                                                      *BridgeSceneReport    `json:",omitempty"`
	CityStructures                                               []CityStructureReport `json:",omitempty"`
	Features                                                     *FeatureReport        `json:",omitempty"`
	CanvasBuilds, CanvasReuses                                   uint64
	SelectionBuilds, SelectionReuses                             uint64
	Marks                                                        *MarksReport     `json:",omitempty"`
	PlotBuilders                                                 *PlotSceneReport `json:",omitempty"`
	Routes                                                       *RouteReport     `json:",omitempty"`
	Rivers                                                       *RiverReport     `json:",omitempty"`
	TileArt                                                      *TileSceneReport `json:",omitempty"`
	Water                                                        *WaterReport     `json:",omitempty"`
	Details                                                      []SceneTexture   `json:",omitempty"`
	FlagPoseSamples, UnitPoseSamples, PlotPoseSamples            uint64
	SelectionUnavailable                                         string       `json:",omitempty"`
	HeightUnavailable                                            string       `json:",omitempty"`
	Lighting                                                     *LightReport `json:",omitempty"`
	PoseSamples                                                  uint64
	HeightSource                                                 *terrain.HeightView `json:",omitempty"`
	LookTargetZ                                                  float32
	CameraBearing                                                float32 `json:",omitempty"`
	CameraX, CameraY, Zoom                                       float32
	Width, Height, Player, Team, Unexplored, Remembered, Visible int
	WrapX, WrapY                                                 bool
	Patches, Quads, DrawCalls                                    int
	Textures                                                     []SceneTexture
}
type Land struct {
	displayPan                         *presentation.WorldFrame
	inheritedFog                       cloudHistory
	clouds                             *cloudLayer
	globeTint                          *globeTint
	sourceDisplayMIX                   bool
	sourceDisplaySrcAlphaADD           bool
	sourceDisplayTypedADD              bool
	plotPublications                   *PlotPublications
	plotProjection                     *terrain.Surface
	plotCommit                         bool
	plotAdvanceFailure                 error
	plotSoundReceiver                  func(terrain.PlotSoundRequest) error
	plotEffectReceiver                 func(terrain.PlotEffectRequest, terrain.PlotEffectObservation) error
	unitFrameIncarnation               uint32
	unitFrameOrdinal                   uint64
	unitDetail                         presentation.MapDetail
	appliedUnits                       currentUnitCensus
	plotFrameOrdinal                   uint64
	plotFrameCamera                    presentation.WorldFrame
	plotCPU                            *PlotFrameCPU
	plotFrameCameraBound               bool
	plotFramePublication               *presentation.UnitFramePublication
	particleProcess                    *presentation.ParticleProcess
	worldMask                          presentation.RenderMask
	mapped                             *mappedTerrain
	diffuse                            []terrainMaterialKey
	plotGround                         map[image.Point]*plotPatch
	source                             *terrain.Surface
	viewport                           [2]int
	capture                            *minimapProjection
	spatial                            sceneCircles
	plotQueries                        map[*terrain.PlotRegionRequest]bool
	routeClocks                        []routeClock
	riverClocks                        []riverDraw
	riverField                         *presentation.AmbientField
	riverBodies, routeBodies           []nap.SpatialBody
	waterUVIncomplete                  bool
	mapFog                             *C.x5_texture
	mapFogState                        *currentMapFogState
	waterClock                         *preparedLight
	waterUV                            *currentWaterUVBinding
	fullWater                          *fullWaterMaterial
	captureWater                       *plotPatch
	units                              *unitScene
	aim                                *WorldCameraTarget
	cameraTransformDirty               bool
	cameraRequestSerial                uint64
	battleOrigin                       *WorldCameraTarget
	offensiveLens                      bool
	battleScale, aimScale              float32
	bearing, battleBearing, aimBearing float32
	window                             *Window
	root                               nodeRef
	ground                             []*C.x5_canvas_world
	markBatches                        int
	report                             LandReport
	scale, x, y, targetZ               float32
	ordinaryZoom                       *presentation.OrdinaryZoom

	selectionHidden bool
}

func (w *Window) DrawLand(world *terrain.Surface, width, height int) (out *Land, err error) {
	return w.drawLand(world, width, height, nil, nil, nil)
}

func (w *Window) UpdateLand(previous *Land, world *terrain.Surface, width, height int) (*Land, error) {
	if e := w.check(); e != nil {
		return nil, e
	}
	if previous == nil {
		return w.DrawLand(world, width, height)
	}
	if previous.window != w || previous.capture != nil || previous.root == nil {
		return nil, errors.New("previous landscape does not belong to the mapped world")
	}
	if previous.viewport == [2]int{width, height} && previous.source.SameCanvas(world) {
		previous.report.TileArt, previous.report.PlotBuilders, previous.plotProjection = nil, nil, nil
		if err := previous.ApplyMapLayers(world); err != nil {
			return nil, err
		}
		previous.report.CanvasReuses++
		return previous, nil
	}
	next, e := w.drawLand(world, width, height, nil, nil, previous)
	if e == nil {
		next.report.CanvasBuilds += previous.report.CanvasBuilds
		next.report.CanvasReuses = previous.report.CanvasReuses
	}
	return next, e
}

func (l *Land) ApplyMapLayers(world *terrain.Surface) error {
	if err := l.rebindMapFogPublication(world); err != nil {
		return err
	}
	if err := l.setGridMaterial(world); err != nil {
		return err
	}
	if !l.source.SamePlotMarks(world) {
		lower, upper := float32(0), float32(0)
		if l.units != nil {
			lower, upper = l.units.minY, l.units.maxY
		}
		if err := l.drawMarks(world); err != nil {
			return err
		}
		if l.units != nil && (lower != l.units.minY || upper != l.units.maxY) {
			if e := l.updateUnitCamera(); e != nil {
				return e
			}
		}
	}
	l.source = world
	return nil
}

func (l *Land) setGridMaterial(world *terrain.Surface) error {
	if world.GridMode() == l.report.Grid {
		return nil
	}
	materials, err := l.window.prepareTerrainLight(world)
	if err != nil {
		return err
	}
	l.report.GridTextures = nil
	for i, key := range l.diffuse {
		if err := l.bindTerrainMaterial(materials, l.ground[i], key, world.GridMode()); err != nil {
			return err
		}
	}
	if l.mapped != nil {
		for _, p := range l.mapped.chunks {
			if err := l.bindGroundGrid(p, world.GridMode()); err != nil {
				return err
			}
		}
	}
	l.report.Grid = world.GridMode()
	return nil
}
func (l *Land) bindTerrainMaterial(materials *preparedLight, draw *C.x5_canvas_world, key terrainMaterialKey, grid bool) error {
	if !grid {
		key.grid = ""
	} else if key.grid == "" {
		return errors.New("active terrain material has no grid atlas")
	}
	if err := materials.bind(l.window, draw, key); err != nil {
		return err
	}
	if key.grid != "" {
		tex := l.window.terrainTexture(key.grid).info
		for _, t := range l.report.GridTextures {
			if t.Path == tex.Path {
				return nil
			}
		}
		l.report.GridTextures = append(l.report.GridTextures, tex)
	}
	return nil
}
func (l *Land) measureHeight(world *terrain.Surface) *terrain.HeightView {
	if l == nil {
		return world.ExposedHeight()
	}
	return world.ExposedHeightAfter(l.source, l.report.HeightSource)
}

func (w *Window) drawLand(world *terrain.Surface, width, height int, parent nodeRef, capture *minimapProjection, previous *Land) (out *Land, err error) {
	if capture == nil && world != nil && world.IsMinimapBase() {
		return nil, errors.New("minimap scene must remain in its private render target")
	}
	if err = w.check(); err != nil {
		return nil, err
	}
	if world == nil || width < 1 || height < 1 {
		return nil, errors.New("missing terrain/viewport")
	}
	s := scene{w: w}
	root := s.make("Node2D")
	if s.err != nil {
		return nil, s.err
	}
	result := &Land{window: w, root: root, capture: capture, source: world, viewport: [2]int{width, height}}
	if w.liveLands == nil {
		w.liveLands = make(map[*Land]struct{})
	}
	w.liveLands[result] = struct{}{}
	defer func() {
		if err != nil {
			err = errors.Join(err, result.Close())
		}
	}()
	var failure C.x5_win_error
	fog := world.Fog()
	p, t := fog.Perspective()
	a, b, c := fog.Counts()
	wx, wy := fog.Wrapping()
	result.report = LandReport{CanvasBuilds: 1, HeightUnavailable: world.HeightUnavailable(), HeightSource: previous.measureHeight(world), Width: fog.Size().X, Height: fog.Size().Y, Player: p, Team: t, Unexplored: a, Remembered: b, Visible: c, WrapX: wx, WrapY: wy}
	materials, err := w.prepareTerrainLight(world)
	if err != nil {
		return nil, err
	}
	if err := result.prepareFullWater(world, materials); err != nil {
		return nil, err
	}
	result.report.Lighting = materials.report
	result.report.Grid = world.GridMode()
	if capture == nil && !world.IsCaptureFog() && materials.grid == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "ordinary land has no actual landscape frame for TextureEffect"}
	}

	if capture == nil && !world.IsCaptureFog() && w.textures.shaders[globeTintShader] == nil {
		shader, e := w.canvasShader(globeTintShader)
		if e != nil {
			return nil, e
		}
		if C.x5_shader_prepare(shader, &failure) == 0 {
			return nil, errors.New(C.GoString(&failure.text[0]))
		}
	}
	if capture == nil && materials.grid != nil {
		result.mapped = &mappedTerrain{chunks: make(map[image.Point]*groundRegion)}
		result.report.MappedTerrain = &MappedTerrainReport{}
		result.waterClock = materials
		result.fitDisclosed()
	} else {
		plan, err := world.PlanDiffuse(func(path string) (terrain.Atlas, error) {
			res, e := w.loadTexture(path)
			if e != nil {
				return terrain.Atlas{}, fmt.Errorf("terrain diffuse %s: %w", path, e)
			}
			result.report.Textures = append(result.report.Textures, res.info)
			return terrain.Atlas{Width: int(res.info.Width), Height: int(res.info.Height)}, nil
		})
		if err != nil {
			return nil, err
		}
		result.report.Patches = plan.Patches
		result.report.Quads = plan.Quads
		seenDetail := make(map[string]bool)
		if len(plan.Batches) > math.MaxInt32-2 {
			return nil, errors.New("terrain material groups exceed native draw-index range")
		}
		for order, batch := range plan.Batches {
			if len(batch.Indices) == 0 {
				continue
			}
			draw := C.x5_canvas_begin(w.native, unsafe.Pointer(root), &failure)
			if draw == nil {
				return nil, errors.New(C.GoString(&failure.text[0]))
			}
			result.ground = append(result.ground, draw)

			if C.x5_canvas_draw_index(draw, C.int32_t(order-len(plan.Batches)-3), &failure) == 0 {
				return nil, errors.New(C.GoString(&failure.text[0]))
			}

			if C.x5_canvas_trilinear(draw, &failure) == 0 {
				return nil, errors.New(C.GoString(&failure.text[0]))
			}
			src := w.terrainTexture(batch.Texture)
			key := terrainMaterialKey{detail: batch.Detail, grid: batch.Grid, alpha: batch.Alpha, levels: src.terrainLevels}
			result.diffuse = append(result.diffuse, key)
			if err := result.bindTerrainMaterial(materials, draw, key, world.GridMode()); err != nil {
				return nil, err
			}
			if batch.Detail != "" && !seenDetail[batch.Detail] {
				result.report.Details = append(result.report.Details, w.terrainTexture(batch.Detail).info)
				seenDetail[batch.Detail] = true
			}
			if unsafe.Sizeof(terrain.Vertex{}) != unsafe.Sizeof(C.x5_world_vertex{}) {
				return nil, errors.New("incompatible canvas vertex format")
			}
			if C.x5_canvas_batch(draw, src.ref, (*C.x5_world_vertex)(unsafe.Pointer(unsafe.SliceData(batch.Vertices))), C.size_t(len(batch.Vertices)), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(batch.Indices))), C.size_t(len(batch.Indices)), &failure) == 0 {
				return nil, errors.New(C.GoString(&failure.text[0]))
			}
			result.report.DrawCalls++
		}
		if _, wet := world.WaterSource(); wet {
			result.waterClock = materials
		}
		dx, dy := max(1, plan.MaxX-plan.MinX), max(1, plan.MaxY-plan.MinY)
		result.scale = min(float32(width)/(dx+2), float32(height)/(dy+2))
		result.x = float32(width)/2 - (plan.MaxX+plan.MinX)/2*result.scale
		result.y = float32(height)/2 - (plan.MaxY+plan.MinY)/2*result.scale
	}
	if parent == nil {
		var ptr unsafe.Pointer
		if C.x5_scene_parent(w.native, &ptr, &failure) == 0 {
			return nil, errors.New(C.GoString(&failure.text[0]))
		}
		parent = nodeRef(ptr)
	}
	s.set(parent, "add_child", root)
	if capture != nil {
		result.projectCapture(&s, width, height)
		return result, s.err
	}
	s.set(root, "set_scale", vec2{result.scale, result.scale})
	s.set(root, "set_position", vec2{result.x, result.y})
	if s.err != nil {
		return nil, s.err
	}
	return result, nil
}

func (l *Land) PlotAt(cx, cy float32) (x, y int, ok bool) {
	_, _, x, y, ok = l.MapProjection().GridAt(cx, cy)
	return
}

func (l *Land) MapProjection() presentation.MapProjection {
	p := presentation.MapProjection{OriginX: l.x, OriginY: l.y, Scale: l.scale, Bearing: l.bearing, Width: l.report.Width, Height: l.report.Height, ClientW: l.viewport[0], ClientH: l.viewport[1]}
	if l.mapped != nil {
		p.Perspective = l.mapped.frame
		if t := l.globeTint; t != nil {
			p.Globe = t.base.projection
		}
	}
	if l.source != nil {
		if relief, _ := l.source.LightingSource(); relief != nil {
			p.Landscape = relief
		}
	}
	if l.units != nil {
		p.EyeHeight = l.units.maxY + 1
	}
	return p
}

func (l *Land) mapFromScreen(x, y float32) (float32, float32) {
	return l.MapProjection().MapFromScreen(x, y)
}
func (l *Land) screenFromMap(x, y float32) (float32, float32) {
	return l.MapProjection().ScreenFromMap(x, y)
}

func (l *Land) RetainCamera(previous *Land) error {
	if e := l.window.check(); e != nil {
		return e
	}
	if previous.window != l.window {
		return errors.New("camera belongs to another window")
	}
	if !l.canRetainFigures(previous) {
		return nil
	}
	if previous == l {
		return nil
	}
	sameView := previous.report.Player == l.report.Player && previous.report.Team == l.report.Team
	if sameView && previous.clouds != nil && previous.clouds.draw != nil && l.unitFrameIncarnation == previous.unitFrameIncarnation {
		l.inheritedFog = previous.clouds.history
	}
	if err := l.retainCurrentWaterUV(previous); err != nil {
		return err
	}
	l.unitFrameIncarnation, l.unitFrameOrdinal = previous.unitFrameIncarnation, previous.unitFrameOrdinal
	l.unitDetail = previous.unitDetail
	l.plotFrameOrdinal = previous.plotFrameOrdinal
	l.plotFrameCamera = previous.plotFrameCamera
	l.plotFrameCameraBound = previous.plotFrameCameraBound
	l.plotFramePublication = previous.plotFramePublication
	if sameView {
		l.selectionHidden = previous.selectionHidden
	}
	l.report.PoseSamples = previous.report.PoseSamples
	l.report.SelectionBuilds += previous.report.SelectionBuilds
	l.report.SelectionReuses += previous.report.SelectionReuses
	l.ordinaryZoom = previous.ordinaryZoom
	l.aim, l.battleOrigin = previous.aim, previous.battleOrigin
	l.cameraTransformDirty = previous.cameraTransformDirty
	l.cameraRequestSerial = previous.cameraRequestSerial
	l.offensiveLens = previous.offensiveLens
	l.battleScale, l.aimScale = previous.battleScale, previous.aimScale
	l.bearing, l.battleBearing, l.aimBearing = previous.bearing, previous.battleBearing, previous.aimBearing
	l.scale, l.x, l.y, l.targetZ = previous.scale, previous.x, previous.y, previous.targetZ
	s := scene{w: l.window}
	if l.bearing != 0 {
		s.set(l.root, "set_rotation", float64(l.bearing))
	}
	s.set(l.root, "set_scale", vec2{l.scale, l.scale})
	s.set(l.root, "set_position", vec2{l.x, l.y})
	if s.err != nil {
		return s.err
	}
	if l.unitFrameIncarnation != 0 && previous.mapped != nil && previous.mapped.frame != nil {
		if err := l.applyUnitCameraFrame(*previous.mapped.frame); err != nil {
			return err
		}
	}
	return l.updateUnitCamera()
}
func (l *Land) Report() LandReport {
	if !l.plotCommit {
		_ = l.failPlotContinuation(l.flushPlotProjection())
	}
	v := l.report
	v.WaterRecording = l.waterRecordingReport()
	v.WaterNoDraw = l.waterNoDrawReport()
	v.CameraX, v.CameraY, v.Zoom, v.CameraBearing, v.LookTargetZ = l.x, l.y, l.scale, l.bearing, l.targetZ
	return v
}

type CameraNavigationSample struct {
	Input   presentation.MapNavigation
	Focused bool
}

func (l *Land) ReadCameraNavigation(ctrl, shift, allowed bool) (CameraNavigationSample, error) {
	if err := l.window.check(); err != nil {
		return CameraNavigationSample{}, err
	}
	var raw C.x5_map_input
	var e C.x5_win_error
	var capture, letters C.int
	if l.window.letterScroll {
		letters = 1
	}
	frame, physical := l.physicalMainFrame()
	if allowed && physical && frame.FlightMouse {
		capture = 1
	}
	if C.x5_map_input_read(l.window.native, unsafe.Pointer(l.root), capture, letters, &raw, &e) == 0 {
		return CameraNavigationSample{}, errors.New(C.GoString(&e.text[0]))
	}
	sample := CameraNavigationSample{Focused: raw.focused != 0}
	if sample.Focused {
		sample.Input = presentation.MapNavigation{
			Left: raw.left != 0 || raw.letters&2 != 0, Right: raw.right != 0 || raw.letters&8 != 0,
			Up: raw.up != 0 || raw.letters&1 != 0, Down: raw.down != 0 || raw.letters&4 != 0,
			PageUp: raw.page_up != 0, PageDown: raw.page_down != 0,
			Shift: shift, Ctrl: ctrl, Inside: raw.inside != 0,
			Fullscreen: raw.window_mode == 3 || raw.window_mode == 4,
			X:          float64(raw.mouse[0]), Y: float64(raw.mouse[1]),
		}
		if raw.captured != 0 {
			sample.Input.Inside = true
			sample.Input.X, sample.Input.Y = float64(frame.Width)/2, float64(frame.Height)/2
			sample.Input.FlightDX, sample.Input.FlightDY = float32(raw.relative[0]), float32(raw.relative[1])
		}
	}
	return sample, nil
}

func (l *Land) CameraInput(seconds float64, width, height int, allow, ctrl, shift bool) error {
	if err := l.window.check(); err != nil {
		return err
	}
	var input presentation.MapNavigation
	previousScale, previousBearing := l.scale, l.bearing
	if allow && l.battleOrigin == nil && l.ordinaryZoom != nil {
		sample, err := l.ReadCameraNavigation(ctrl, shift, false)
		if err != nil {
			return err
		}
		if sample.Focused {
			input = sample.Input
			input.PageUp, input.PageDown = input.PageUp && !shift, input.PageDown && !shift
		}
	}
	var dx, dy float32
	if l.ordinaryZoom != nil {
		dx, dy = l.ordinaryZoom.Scroll(input, width, height, seconds)
	}
	idle := dx == 0 && dy == 0 && !input.PageUp && !input.PageDown
	changed := l.cameraTransformDirty
	if idle {
		changed = l.advanceAim(seconds, width, height) || changed
	} else {
		l.interruptAim(width, height)
	}
	if l.ordinaryZoom != nil && l.battleOrigin == nil && (l.aim == nil || l.aimScale <= 0) {
		l.ordinaryZoom.Pages(input.PageUp, input.PageDown, seconds)
		if l.ordinaryZoom.Advance(seconds) {
			l.zoomAroundCenter(l.ordinaryZoom.Scale(), width, height)
			changed = true
		}
	}
	if !changed && idle {
		return nil
	}

	l.x -= dx * l.scale
	l.y -= dy * l.scale
	s := scene{w: l.window}

	if l.cameraTransformDirty || l.bearing != previousBearing {
		s.set(l.root, "set_rotation", float64(l.bearing))
	}
	if l.cameraTransformDirty || l.scale != previousScale {
		s.set(l.root, "set_scale", vec2{l.scale, l.scale})
	}
	s.set(l.root, "set_position", vec2{l.x, l.y})
	if s.err != nil {
		return s.err
	}
	l.cameraTransformDirty = false
	return l.updateUnitCamera()
}

func (l *Land) releaseGroundNodes() {
	if l.mapped != nil {
		for _, p := range l.mapped.chunks {
			p.release(l.window)
		}
		l.mapped = nil
	}
	for _, model := range l.plotGround {
		model.ground.release(l.window, true)
	}
	l.plotGround = nil
	if l.captureWater != nil {
		l.captureWater.ground.release(l.window, true)
		l.captureWater = nil
	}
	for _, view := range l.window.plotViews {
		if view.land == l {
			view.land = nil
			view.patches = nil
		}
	}
}

func (l *Land) Close() error {
	if l == nil || l.root == nil {
		return nil
	}
	if e := l.window.check(); e != nil {
		return e
	}
	var failure C.x5_win_error
	if C.x5_map_mouse_release(l.window.native, unsafe.Pointer(l.root), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if err := l.checkSourceEarlyTeardown(); err != nil {
		return err
	}
	if err := l.closeWaterTargetDraws(); err != nil {
		return err
	}
	l.appliedUnits = currentUnitCensus{}
	if l.window.mappedLand == l {
		l.window.mappedLand = nil
	}
	l.releaseGroundNodes()
	err := errors.Join(l.clearGlobeTint(), l.clearCloudFog())
	l.units.close()
	l.units = nil
	err = errors.Join(err, releaseCanvasDraws(l.ground))
	l.ground = nil

	l.mapFog, l.mapFogState = nil, nil
	l.waterUV = nil
	if e := l.closeFullWater(); e != nil {
		return errors.Join(err, e)
	}
	C.x5_scene_destroy(l.window.native, unsafe.Pointer(l.root))
	l.root = nil
	delete(l.window.liveLands, l)
	if l.plotPublications != nil {
		l.plotAdvanceFailure = l.plotContinuationError()
		delete(l.plotPublications.lands, l)
		l.plotPublications = nil
	}
	return err
}

func (l *Land) SetParticleProcess(process *presentation.ParticleProcess) { l.particleProcess = process }
