//go:build libgodot && (linux || windows) && amd64 && cgo

package window

/*
#cgo CXXFLAGS: -std=c++17 -O2 -g0
#cgo linux LDFLAGS: -ldl
#cgo windows LDFLAGS: -lopengl32 -luser32 -lgdi32 -lcomctl32
#include <stdlib.h>
#include "window.h"
*/
import "C"

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"runtime/cgo"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"bonasusx5/internal/audio"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/processinput"
	"bonasusx5/internal/silvestris"
)

type Config struct {
	Backend                       RendererBackend
	FailurePolicy                 FailurePolicy
	ExtendedNAP                   bool
	DisableVSync                  bool
	Fullscreen                    bool
	Resizable                     bool
	Library, Project, Title       string
	Width, Height                 int
	ViewportWidth, ViewportHeight int
}
type Window struct {
	forwardLayouts          forwardLayoutCache
	shaderText              shaderTextCache
	poseClock               unitPoseClock
	recordPosePages         bool
	rigidPages              rigidPageSet
	skinPages               []*skinStreamPage
	vsyncDisabled           bool
	uncappedMotion          bool
	sceneBuffers            []*sceneCallBuffer
	privateSceneTargets     []*privateSceneTarget
	privateSceneAlpha       privateSceneAlphaState
	privateSceneScope       *privateSceneDrawScope
	sourceSceneCompletion   sourceSceneCompletion
	menuScrollOwner         *DialogTree
	popupBars               []*tabScrollClient
	presentationLimitations *presentationLimitationReceiver
	failurePolicy           FailurePolicy
	extendedNAP             bool
	refusedShapes           map[refusedShape]struct{}
	rendererIssuer          *nap.EffectIssuer
	sourceRendererClear     sourceRendererClearState
	sourceRendererFrame     *sourceRendererFrameOwner

	sourceRendererFrameBinding    *sourceRendererFrameOwner
	sourceRendererWord3E4         uint32
	sourceRendererWord3E4Observed bool
	sourceCameraState             currentSourceCameraState
	drawListener                  cgo.Handle
	drawConsumer                  *drawConsumer
	drawRunning                   bool
	residentRaster                bool
	residentWork                  func() error
	backUnitLayer                 bool
	drawRenderer                  RendererIdentity
	drawLimits                    *presentation.SourceVulkanLimits
	rendererHeld                  bool
	heldExecution                 VertexExecutionState
	drawFailure                   error
	normalCallbackAttempted       bool
	normalCallbackV2              bool
	nativeClose                   nativeWindowCloseObservation
	currentLightOwner             *currentLightDeviceOwner
	geometryPools                 map[*GeometryResidency]struct{}
	sharedGeometry                *GeometryResidency
	observedMapping               bool
	resizable                     bool
	viewportScaled                bool
	viewport                      [2]int
	initialFitDone                bool
	plotCaps                      *bool
	cursorAfterLayout             bool
	menuScene                     *menuBackdrop
	menuCaption                   *folderCaption
	mappedLand                    *Land
	liveLands                     map[*Land]struct{}
	plotViews                     map[movieKey]*plotViewport
	movieAudio                    *audio.Output
	videoWorkers                  sync.WaitGroup
	cursors                       deviceCursors
	modelSeconds                  float32
	font                          screenFont
	fontProfile                   *fontProfile
	textProbe                     nodeRef
	titleFonts                    map[theme.FontFace]*titleFont
	uiSteps                       uint64
	scrollFrame                   *gfc.Frame
	scrollPositions               map[controlKey]scrollPosition
	buttonSkins                   map[buttonSkinKey]*buttonSkin
	eyeClock                      eyeClock
	disabledCells                 disabledCellClock
	pullDown                      *nativePullDown
	controlListener               cgo.Handle
	staticLinkPress               *staticEditPress
	staticArrowPress              *staticEditArrowPress
	staticScrollPress             *staticEditScrollPress
	staticDocuments               []*staticDocument
	nativeTables                  []*nativeTable
	nativeSceneScopes             []*nativeSceneScope
	nativeMessages                *nativeControlMessageRuntime
	activity                      *windowActivity
	nativeCallDepth               int
	nativeRetirements             []nativeRetirement
	nativeDraining                bool
	nativeIterating               bool
	groundInput                   *GroundInput
	processInput                  processinput.Owner
	letterScroll                  bool
	engine                        *presentation.EngineSettings
	samplingSerial                uint64
	sampling                      presentation.TextureSampling
	modelPointer                  modelPointer
	buttonPointer                 buttonPointer
	alternatePointer              buttonPointer
	nativeButtonEdge              *buttonTarget
	pendingRelease                *buttonRelease
	sliderPointer                 sliderPointer
	windowDrag                    *windowDrag
	skinTime                      time.Time
	cinematic                     map[string]*nap.Cinematic
	gui                           *DialogTree
	portraitMount                 *PortraitMount
	guiRoot                       nodeRef
	guiRootParent                 nodeRef
	screenRoots                   map[uint64]nativeScreenRoot
	screenRootFrame               *gfc.Frame
	guiDrawEffect                 *bool
	guiFailure                    error
	input                         inputSink
	measureAssets                 bool
	iterationTiming               IterationTiming
	assetWork                     DDSWork
	unitDrawWork                  UnitDrawWork
	unitScratch                   currentUnitScratch

	unitSkinRows       []uint32
	unitSkinParameters currentUnitSkinParameterScratch
	textures           textureCache
	native             *C.x5_window
	tid                int

	drawFrame                DrawProgress
	rendererSynchronous      *bool
	skinPaletteScaleRequired bool
}

type nativeWindowCloseObservation struct {
	called, returned, succeeded bool
}

var attempted atomic.Bool

func (w *Window) check() error {
	if w == nil || w.tid != platform.ThreadID() || w.native == nil {
		return errors.New("LibGodot window is retired or off its presentation owner thread")
	}
	return nil
}

func (w *Window) PlotShaderPrograms() (bool, error) {
	if err := w.check(); err != nil {
		return false, err
	}
	if w.plotCaps == nil {
		available, _, err := w.currentShaderCapabilities()
		if err != nil {
			return false, err
		}
		w.plotCaps = &available
	}
	return *w.plotCaps, nil
}

func (w *Window) currentShaderCapabilities() (bool, uint32, error) {
	if err := w.check(); err != nil {
		return false, 0, err
	}
	execution, err := w.VertexExecutionState()
	if err != nil {
		w.invalidateCurrentSourceCameraState()
		return false, 0, err
	}
	if execution.Backend == RendererForwardPlus {
		_, err := w.observeForwardSourceDeviceCapabilities(w.currentSourceVulkanLimits)
		return err == nil, 0, err
	}
	var caps, textureUnits C.int
	var failure C.x5_win_error
	if C.x5_window_shader_caps(w.native, &caps, &textureUnits, &failure) == 0 {
		w.invalidateCurrentSourceCameraState()
		return false, 0, errors.New(C.GoString(&failure.text[0]))
	}
	if caps == 0 {
		w.invalidateCurrentSourceCameraState()
	}
	return caps != 0, uint32(textureUnits), nil
}

func WithWindow(cfg Config, use func(*Window) error) error {
	if use == nil {
		return errors.New("invalid window configuration")
	}
	return withNativeWindow(cfg, func(w *Window) error {
		identity := func() (RendererIdentity, error) {
			actual, err := w.RendererIdentity()
			if err == nil {
				playwatch.Device(actual.Adapter)
			}
			return actual, err
		}
		if e := w.initializeCurrentSamplerSRGBForNewDevice(identity, w.currentShaderCapabilities); e != nil {
			return e
		}

		if e := w.sourceRendererClear.initialize(); e != nil {
			return e
		}

		w.sourceRendererWord3E4, w.sourceRendererWord3E4Observed = 0, true
		if e := w.initializeCurrentOrdinarySamplersForNewRenderer(w.ObserveSourceDeviceCapabilities); e != nil {
			return e
		}
		w.initializeCurrentSourceCameraForNewRenderer()
		w.initializeSourceSceneCompletion()
		if e := w.initializePrivateSceneAlpha(); e != nil {
			return e
		}

		if _, e := w.DrawProgress(); e != nil {
			return e
		}

		if e := w.awaitFirstMapping(); e != nil {
			return e
		}
		if cfg.Title != "" {
			s := scene{w: w}
			s.set(s.borrowedNode(s.sceneParent(), "get_window"), "set_title", cfg.Title)
			if s.err != nil {
				return s.err
			}
		}
		if e := w.initializeSourceRendererFrame(); e != nil {
			return e
		}
		if cfg.Backend == RendererForwardPlus && silvestris.GPU() {
			return w.withSpatialPrograms(os.Getenv("X5_SPATIAL_CACHE"), use)
		}
		return use(w)
	})
}

func withNativeWindow(cfg Config, use func(*Window) error) (err error) {
	if err := cfg.FailurePolicy.Validate(); err != nil {
		return err
	}
	if cfg.Backend != RendererCompatibility && cfg.Backend != RendererForwardPlus {
		return errors.New("invalid explicit renderer backend")
	}
	if use == nil || cfg.Library == "" || cfg.Project == "" || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > math.MaxInt32 || cfg.Height > math.MaxInt32 {
		return errors.New("invalid window configuration")
	}
	if (cfg.ViewportWidth != 0) != (cfg.ViewportHeight != 0) ||
		(cfg.ViewportWidth != 0 && (cfg.ViewportWidth < 1 || cfg.ViewportHeight < 1 || cfg.ViewportWidth > math.MaxInt32 || cfg.ViewportHeight > math.MaxInt32)) {
		return errors.New("invalid viewport dimensions")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if !platform.IsInitialThread() {
		return errors.New("LibGodot requires the initial OS thread")
	}
	project, e := filepath.Abs(cfg.Project)
	if e != nil {
		return e
	}
	if info, e := os.Stat(filepath.Join(project, "project.godot")); e != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("invalid Godot project at %s", project)
	}
	f, e := platform.OpenImage(cfg.Library)
	if e != nil {
		return e
	}
	defer f.Close()
	h := sha256.New()
	if _, e = io.Copy(h, f); e != nil {
		return e
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != ProviderSHA {
		return errors.New("LibGodot hash differs from pinned provider")
	}
	if !attempted.CompareAndSwap(false, true) {
		return errors.New("embedded LibGodot already started in this process")
	}
	name := C.CString(project)
	defer C.free(unsafe.Pointer(name))
	var failure C.x5_win_error
	var fullscreen C.int
	if cfg.Fullscreen {
		fullscreen = 1
	}
	playwatch.OpenWindow(platform.ThreadID(), cfg.Backend == RendererForwardPlus)
	defer playwatch.CloseWindow()
	native := C.x5_window_open_v3(C.x5_library_file(f.Fd()), name, C.int(cfg.Width), C.int(cfg.Height), fullscreen, C.int(cfg.Backend), &failure)
	if native == nil {
		return errors.New(C.GoString(&failure.text[0]))
	}
	playwatch.Screen.Mark(playwatch.Setup)
	if cfg.Backend == RendererForwardPlus && silvestris.X2() {
		C.x5_window_keep_spatial_shaders(native)
	}
	w := &Window{
		native:         native,
		tid:            platform.ThreadID(),
		failurePolicy:  cfg.FailurePolicy,
		extendedNAP:    cfg.ExtendedNAP || cfg.FailurePolicy == Degrade,
		vsyncDisabled:  cfg.DisableVSync,
		resizable:      cfg.Resizable,
		viewportScaled: cfg.ViewportWidth > 0 && cfg.ViewportHeight > 0,
		viewport:       [2]int{cfg.ViewportWidth, cfg.ViewportHeight},
	}
	w.currentLightOwner = newCurrentLightDeviceOwner(w)
	defer func() {
		playwatch.Screen.Mark(playwatch.Closing)
		err = errors.Join(err, w.closeSourceRendererFrame())
		if w.sourceRendererFrameBusy() {
			err = errors.Join(err, errors.New("SOURCE command scope survived Window teardown"))
			return
		}
		w.invalidateCurrentSourceCameraState()
		err = errors.Join(err, w.retireBeforeDraw())
		if w.normalCallbackAttempted {
			err = errors.Join(err, errors.New("native normal callback survived Window teardown"))
			return
		}
		if w.gui != nil {
			err = errors.Join(err, w.gui.Close())
		}
		err = errors.Join(err, w.closePrivateSceneTargets(nil))
		err = errors.Join(err, w.closePrivateSceneAlpha())
		err = errors.Join(err, w.closeNativeSceneScopes())
		if w.activity != nil {
			err = errors.Join(err, w.activity.retire())
		}
		err = errors.Join(err, w.closeNativeControlMessages())
		err = errors.Join(err, w.closeNativeTables())
		err = errors.Join(err, w.closeFullWaterLands())
		if w.hasLiveFullWaterMaterials() {
			err = errors.Join(err, errors.New("Water target owners survived Window teardown"))
			return
		}
		if len(w.nativeSceneScopes) != 0 || len(w.nativeTables) != 0 || w.hasNativeMessageHolds() || len(w.privateSceneTargets) != 0 {
			err = errors.Join(err, errors.New("native message owners survived Window teardown"))
			return
		}
		if e := w.confirmSourceRendererFrameIdle(); e != nil {
			err = errors.Join(err, e)
			if w.sourceRendererFrameBusy() {
				return
			}
		}
		err = errors.Join(err, w.closeStaticDocuments())
		w.screenRoots, w.screenRootFrame = nil, nil
		err = errors.Join(err, w.destroySceneNode(w.guiRoot))
		w.guiRoot, w.guiRootParent = nil, nil
		w.videoWorkers.Wait()
		w.CloseMenuScene()
		if e := w.clearCursors(); e != nil {
			err = errors.Join(err, e)
			return
		}
		w.closePullDown()
		w.closeTextProbe()
		w.font.close()
		for pool := range w.geometryPools {
			err = errors.Join(err, pool.Close())
		}
		for pool := range w.geometryPools {
			if len(pool.renderedImages) != 0 || len(pool.privateImageGroups) != 0 {
				err = errors.Join(err, errors.New("independent image owners survived Window teardown"))
				return
			}
		}
		w.rigidPages.close()
		w.closeSkinPages()
		w.textures.close()
		w.nativeClose.called = true
		closed := C.x5_window_close_v1(native, &failure)
		w.nativeClose.returned = true
		w.nativeClose.succeeded = closed == 1
		if !w.nativeClose.succeeded {
			err = errors.Join(err, errors.New(C.GoString(&failure.text[0])))
			return
		}
		if w.controlListener != 0 {
			w.controlListener.Delete()
			w.controlListener = 0
		}
		if w.drawListener != 0 {
			w.drawListener.Delete()
			w.drawListener = 0
		}
		w.disabledCells = disabledCellClock{}
		w.unitSkinRows = nil
		w.unitSkinParameters = currentUnitSkinParameterScratch{}
		w.native = nil
	}()
	return use(w)
}

func (w *Window) PollInput() (err error) {
	if err := w.check(); err != nil {
		return err
	}
	if w.guiFailure != nil {
		return w.stopNativeControls(w.guiFailure)
	}

	callErr := w.withNativeCall(func() { err = w.pollInput() })
	if callErr != nil || w.guiFailure != nil {
		return w.stopNativeControls(errors.Join(err, callErr, w.guiFailure))
	}
	return err
}

func (w *Window) pollInput() error {
	var f C.x5_win_error
	var ok C.int
	callErr := w.withNativeCall(func() {
		scope := playwatch.Display.Enter(playwatch.Poll)
		ok = C.x5_window_poll_input_v1(w.native, &f)
		if ok != 0 {
			playwatch.Polled()
		}
		scope.Leave()
	})
	if ok == 0 {
		return w.stopNativeControls(errors.Join(errors.New(C.GoString(&f.text[0])), callErr))
	}
	if callErr != nil {
		return w.stopNativeControls(callErr)
	}
	w.nativeButtonEdge = nil
	if w.guiFailure != nil {
		return w.stopNativeControls(w.guiFailure)
	}
	return w.finishButtonRelease()
}

func (w *Window) Step() (bool, error) { return w.StepTimed(nil) }

func (w *Window) StepTimed(iteration *time.Duration) (bool, error) {
	return w.StepObserved(iteration, nil)
}

func (w *Window) StepObserved(iteration *time.Duration, observed *NativeIterationObservation) (stop bool, err error) {
	return w.stepObserved(iteration, observed, false)
}

func (w *Window) StepResident() (bool, error) {
	return w.stepObserved(nil, nil, true)
}

func (w *Window) stepObserved(iteration *time.Duration, observed *NativeIterationObservation, resident bool) (stop bool, err error) {
	if observed != nil {
		*observed = NativeIterationObservation{}
	}
	if e := w.check(); e != nil {
		return false, e
	}
	if w.drawFailure != nil {
		return false, w.drawFailure
	}
	if w.guiFailure != nil {
		return false, w.stopNativeControls(w.guiFailure)
	}
	if w.sourceRendererFrameBusy() || w.drawRunning || w.privateSceneAlpha.frame != nil || w.privateSceneScope != nil || w.nativeIterating || w.nativeCallDepth != 0 || w.nativeDraining {
		return false, errors.New("recursive engine iteration from native callback")
	}
	if resident {
		consumer := w.drawConsumer
		if consumer == nil || w.drawListener == 0 || w.normalCallbackV2 || consumer.earlyBegin != nil ||
			(consumer.source != nil) != w.normalCallbackAttempted || w.residentRaster {
			return false, errors.New("retained raster lacks an idle WORLD consumer")
		}

		if consumer.source != nil {
			if e := w.unbindSourceNormalCallback(); e != nil {
				w.drawFailure = e
				return false, e
			}
		}
		w.residentRaster = true
		defer func() {
			w.residentRaster = false
			var rebind error
			if w.drawConsumer != consumer {
				rebind = errors.New("retained raster lost its WORLD consumer")
			} else if consumer.source != nil {
				rebind = w.setSourceNormalCallback(uintptr(w.drawListener))
			}
			if rebind != nil {
				w.drawFailure = errors.Join(w.drawFailure, rebind)
				err = errors.Join(err, rebind)
				stop = false
			}
		}()
	} else {
		w.forwardLayouts.advance()
		w.shaderText.advance()
	}

	var reached NativeIterationObservation
	if observed != nil {

		defer func() {
			if reached.Reached {
				*observed = reached
			}
		}()
	}
	callErr := w.withNativeCall(func() { stop, err = w.stepTimed(iteration, observed, &reached) })
	err = errors.Join(err, callErr)
	if callErr != nil || w.guiFailure != nil {
		return false, w.stopNativeControls(errors.Join(err, w.guiFailure))
	}
	return stop, err
}

func (w *Window) stepTimed(iteration *time.Duration, observed, reached *NativeIterationObservation) (bool, error) {

	if err := w.advanceDisabledCells(time.Now()); err != nil {
		return false, err
	}
	if err := w.validateSourceDisplayTargets(); err != nil {
		w.drawFailure = err
		return false, err
	}
	var stop C.int
	var f C.x5_win_error
	var start time.Time
	if iteration != nil {
		start = time.Now()
	}
	var ok C.int
	callErr := w.withNativeCall(func() {
		w.nativeIterating = true
		defer func() { w.nativeIterating = false }()
		scope := playwatch.Display.Enter(playwatch.Iteration)
		var nativeEnter time.Time
		if observed != nil {
			nativeEnter = time.Now()
			*observed = NativeIterationObservation{Reached: true, Enter: nativeEnter}
		}
		if w.measureAssets {
			defer w.iterationTiming.Native.start().finish()
		}
		ok = C.x5_window_step_v1(w.native, &stop, &f)
		if observed != nil {
			nativeLeave := time.Now()

			*reached = NativeIterationObservation{Reached: true, Enter: nativeEnter,
				Leave: nativeLeave, NativeOK: ok != 0, NativeStop: stop != 0}
			*observed = *reached
		}
		if ok != 0 {
			playwatch.Iterated()
		}
		scope.Leave()
	})
	w.nativeButtonEdge = nil
	if iteration != nil {
		*iteration = time.Since(start)
	}
	if normalErr := w.observeSourceNormalIteration(); normalErr != nil {
		w.drawFailure = errors.Join(w.drawFailure, normalErr)
	}
	if ok == 0 {
		w.invalidateCurrentSourceCameraState()
		return false, w.stopNativeControls(errors.Join(errors.New(C.GoString(&f.text[0])), w.drawFailure, callErr))
	}
	if callErr != nil {
		return false, w.stopNativeControls(callErr)
	}
	if w.drawFailure != nil {
		return false, w.drawFailure
	}
	if w.guiFailure != nil {
		return false, w.stopNativeControls(w.guiFailure)
	}
	if stop != 0 {
		return true, nil
	}
	defer playwatch.Display.Enter(playwatch.Controls).Leave()
	if err := w.finishButtonRelease(); err != nil {
		return false, err
	}
	if err := w.applyCursorRefresh(true); err != nil {
		return false, err
	}
	w.uiSteps++
	now := time.Now()

	if !w.residentRaster {

		if sample, known := presentation.ObserveProcessPresentationSeconds(); known {
			w.modelSeconds = sample
		}
		playwatch.Display.Mark(playwatch.Advance)
		if e := w.advanceModels(now); e != nil {
			return false, e
		}
		if err := w.advancePortraits(now); err != nil {
			return false, err
		}
		if err := w.advanceFlags(now); err != nil {
			return false, err
		}
		playwatch.Display.Mark(playwatch.Movie)
		if err := w.advanceVideos(now); err != nil {
			return false, err
		}
		playwatch.Display.Mark(playwatch.Controls)
		if w.menuCaption != nil {
			if err := w.menuCaption.update(w); err != nil {
				return false, err
			}
		}
		if w.menuScene != nil && !w.menuScene.frozen {
			playwatch.Display.Mark(playwatch.MenuScene)
			if e := w.menuScene.advance(w, now); e != nil {
				return false, e
			}
		}
		playwatch.Display.Mark(playwatch.Movie)
		if err := w.advanceMovies(now); err != nil {
			return false, err
		}
	}
	playwatch.Display.Mark(playwatch.Controls)
	if err := w.updatePullDown(); err != nil {
		return false, err
	}
	if err := w.advanceButtonPointer(); err != nil {
		return false, err
	}
	if err := w.advanceStaticEdits(); err != nil {
		if w.hasLiveStaticDocument() || w.hasLiveNativeTable() {
			if w.guiFailure == nil {
				w.guiFailure = err
			}
			return false, w.stopNativeControls(w.guiFailure)
		}
		return false, err
	}
	if err := w.advanceSliders(); err != nil {
		return false, err
	}
	if err := w.advanceSkins(now); err != nil {
		return false, err
	}
	if err := w.advanceStaticEditArrows(now); err != nil {
		if w.hasLiveStaticDocument() || w.hasLiveNativeTable() {
			if w.guiFailure == nil {
				w.guiFailure = err
			}
			return false, w.stopNativeControls(w.guiFailure)
		}
		return false, err
	}
	if e := w.updateMinimaps(); e != nil {
		return false, e
	}
	if err := w.placeHelp(); err != nil {
		return false, err
	}
	return false, w.advanceStaticToolTip(now)
}
func (w *Window) Clear(red, green, blue uint8) error {
	if e := w.check(); e != nil {
		return e
	}
	var f C.x5_win_error
	if C.x5_window_color_v1(w.native, C.float(red)/255, C.float(green)/255, C.float(blue)/255, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
func (w *Window) Pixel() (uint32, error) {
	if e := w.check(); e != nil {
		return 0, e
	}
	var f C.x5_win_error
	var rgb C.uint32_t
	if C.x5_window_pixel_v1(w.native, &rgb, &f) == 0 {
		return 0, errors.New(C.GoString(&f.text[0]))
	}
	return uint32(rgb), nil
}
func (w *Window) Display() (Display, error) {
	if e := w.check(); e != nil {
		return Display{}, e
	}
	client, outputs, extent, e := w.awaitMappedClient()
	if e != nil {
		return Display{}, e
	}
	display, e := SelectDisplay(client, outputs)
	if e != nil {
		return Display{}, e
	}
	display.WindowMode, display.ModeObserved = extent.WindowMode, true
	display.Viewport = Mode{Width: extent.Texture[0], Height: extent.Texture[1]}
	var f C.x5_win_error
	var counts C.x5_samples
	if C.x5_window_samples_v1(w.native, &counts, &f) == 0 {
		display.SampleError = C.GoString(&f.text[0])
		return display, nil
	}
	defer C.x5_window_samples_free_v1(&counts)
	copyInts := func(raw *C.int, n C.size_t) []int {
		out := make([]int, int(n))
		for i, x := range unsafe.Slice(raw, len(out)) {
			out[i] = int(x)
		}
		return out
	}
	display.Samples = &SampleCounts{Max: int(counts.max), Color: copyInts(counts.color, counts.colors), Depth: copyInts(counts.depth, counts.depths)}
	return display, nil
}

func PrimaryOutput() (Output, error) {
	_, outputs, e := displayInventory(nil)
	if e != nil {
		return Output{}, e
	}
	for _, o := range outputs {
		if (o.Primary || len(outputs) == 1) && !o.Cloned {
			return o, nil
		}
	}
	return Output{}, errors.New("cannot identify a unique active primary output")
}
func displayInventory(native *C.x5_window) (Bounds, []Output, error) {
	var inv C.x5_inventory
	var f C.x5_win_error
	if C.x5_window_inventory_v1(native, &inv, &f) == 0 {
		return Bounds{}, nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_window_inventory_free_v1(&inv)
	box := func(b C.x5_box) Bounds { return Bounds{int(b.x), int(b.y), int(b.w), int(b.h)} }
	outputs := make([]Output, 0, int(inv.count))
	for _, raw := range unsafe.Slice(inv.outputs, int(inv.count)) {
		o := Output{Name: C.GoString(raw.name), Bounds: box(raw.box), WorkArea: box(raw.work_area), Cloned: raw.cloned != 0, Primary: raw.primary != 0}
		for _, m := range unsafe.Slice(raw.modes, int(raw.count)) {
			o.Modes = append(o.Modes, Mode{int(m.w), int(m.h)})
		}
		outputs = append(outputs, o)
	}
	return box(inv.client), outputs, nil
}

func (w *Window) Adapter() (string, error) {
	if e := w.check(); e != nil {
		return "", e
	}
	var f C.x5_win_error
	var out *C.char
	if C.x5_window_renderer_v1(w.native, &out, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out), nil
}
