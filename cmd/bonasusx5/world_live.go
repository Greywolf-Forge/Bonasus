//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"time"

	"bonasusx5/internal/app"
	"bonasusx5/internal/async"
	"bonasusx5/internal/audio"
	"bonasusx5/internal/formation"
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type mapClick struct {
	wheelReply         chan bool
	posted             time.Time
	Flyout             *gfc.FlyoutReply       `json:",omitempty"`
	Pointer            *session.GroundPointer `json:",omitempty"`
	Key                *session.GroundKey     `json:",omitempty"`
	X, Y, Player, Team int
	Alt, Shift, Ctrl   bool
}

type worldCameraNavigation struct {
	scroll           presentation.MainCameraScroll
	Input            session.MainCameraNavigationInput
	Player, Team     int
	Allowed, Focused bool
}

type worldCommand struct {
	unitFrame  *presentation.UnitFrame
	motion     *session.InterfacePointerMotion
	input      *mapClick
	navigation *worldCameraNavigation
	control    *gfc.Input
	posted     time.Time
	frameDelta float32
	firstFrame bool
}

func (b *worldLink) Post(v gfc.Input) {
	var stamp time.Time
	if b.profiler != nil && b.profiler.active.Load() {
		stamp = time.Now()
	}
	b.commands.Post(worldCommand{control: &v, posted: stamp})
}

type wheelGesture struct {
	out          bool
	player, team int
	reply        <-chan bool
}

func (b *worldLink) applyWheel(land *window.Land, permitted bool) {
	if !permitted || land == nil {
		b.wheelQueue = nil
		return
	}
	for len(b.wheelQueue) > 0 {
		event := b.wheelQueue[0]
		zoom := true
		if event.reply != nil {
			select {
			case zoom = <-event.reply:
			default:
				return
			}
		}
		b.wheelQueue[0] = wheelGesture{}
		b.wheelQueue = b.wheelQueue[1:]
		pose := land.Report()
		if zoom && pose.Player == event.player && pose.Team == event.team {
			land.WheelZoom(event.out)
		}
	}
	b.wheelQueue = nil
}

type flyoutChoice struct {
	Serial  uint64
	Ordinal int
	Text    string
}
type issuedMove struct {
	Flyout    *flyoutChoice          `json:",omitempty"`
	Pointer   *session.PointerResult `json:",omitempty"`
	KeyAction *session.KeyAction     `json:",omitempty"`
	Target    mapClick
	Result    *session.MoveResult
	Rejected  string `json:",omitempty"`
}
type worldObservation struct {
	mapGenerationCalls                      uint64
	mapGenerationKnown                      bool
	unitIncarnation                         uint32
	sceneRevision                           uint64
	sourceVisualRevision, sourceMotionCount uint64
	indicators                              *presentation.PlotIndicators
	lens                                    presentation.OrdinaryLens
	backdrop                                presentation.FrozenBackground
	cameraMap                               presentation.CameraMap
	unitMark                                uint64
	sight                                   map[uint64]formation.Sighting
	cityTimeMark                            uint64
	renderMask                              presentation.RenderMask
	globeTexture                            presentation.GlobeTextureChanges
	cities                                  []presentation.WorldCity
	flags                                   []presentation.WorldFlag
	path                                    *session.InterfacePath
	camera                                  *session.CameraTarget
	surface                                 *terrain.Surface
	effect                                  *session.EffectArt
	units                                   []session.VisibleUnit
	clock                                   app.FreshClock
	revision                                uint64
	turn                                    int
	localTurn                               bool
	worldInputs
}

type worldInputs struct {
	commands                  uint64
	last                      *issuedMove
	pointerEvents             uint64
	mouseReports, mouseVetoes uint64
	lastPointer               *session.PointerResult
	keyEvents                 uint64
	lastAction                *session.KeyAction
	lastFlyout                *flyoutChoice
}

type worldLink struct {
	worldCycle
	sourceTextureOwner  atomic.Pointer[worldSourceTextureOwner]
	extent              *presentation.ExtentExchange
	gameFonts           atomic.Pointer[gametext.CaptionBanks]
	diagnostics         *playDiagnostics
	font                atomic.Pointer[theme.FontFace]
	textWidths          chan textWidthQuery
	geometry            chan geometryRequest
	plotRetirements     chan plotRetirementRequest
	sourceTexturePolicy *nap.EffectIssuer
	view                presentation.ViewExchange
	engine              atomic.Pointer[presentation.EngineSettings]
	overlay             *worldOverlay
	stop                chan struct{}
	input               session.InputState
}

type worldCycle struct {
	lastFrame                chan struct{}
	campaign                 *graphicalCampaign
	cloudFog                 atomic.Bool
	waterPreference          worldWaterPreference
	pacing                   framePacing
	plotConstruction         atomic.Pointer[worldPlotConstruction]
	sourceTexturePending     atomic.Pointer[sourceTexturePublication]
	commandReceiver          *worldCommandReceiver
	installInitialCommands   func(session.TurnSlice) error
	initialSurface           *terrain.Surface
	loadingWorld             bool
	loadingSynchronous       bool
	unitTiming               *unitFrameTiming
	unitFrameRunning         bool
	unitFrameBegin           *unitFrameBegin
	unitCurrentTail          atomic.Pointer[unitCurrentCommit]
	unitPublished            chan struct{}
	unitPresentation         formation.UnitPresentationFeed
	wheelQueue               []wheelGesture
	plotRegions              *async.Inbox[terrain.PlotRegionReply]
	cityLayouts              *async.Inbox[lsystem.CityLayoutResult]
	cityTimes                presentation.CityTimeFeed
	cityTimeTail             atomic.Pointer[cityTimeCommit]
	ambience                 atomic.Pointer[session.WorldAmbience]
	movieAudio               atomic.Pointer[audio.Output]
	particleProcess          atomic.Pointer[presentation.ParticleProcess]
	interfaceFocused         atomic.Bool
	cameraAllowed            atomic.Bool
	profiler                 *frameProfile
	terminalLoaded           *worldTerminalLoaded
	hudHelp                  atomic.Pointer[theme.Style]
	menuStyle                atomic.Pointer[theme.Style]
	flyout                   atomic.Pointer[gfc.Flyout]
	loadingArt               chan loadingArtRequest
	rendererRetirements      rendererRetirementBatch
	rendererRetirementActive bool
	rendererDrawingStopped   bool
	plotPublications         window.PlotPublications
	plotCallbacks            chan plotCallbackRequest
	plotCallbacksClosed      chan struct{}
	minimaps                 *async.Inbox[minimapDraw]
	path                     *session.InterfacePath
	files                    worldFiles
	quickSave                *liveSaveReport
	presentationNS           atomic.Int64
	clean                    atomic.Bool
	returnMenu, exitDesktop  bool
	latest                   atomic.Pointer[worldObservation]
	commands                 *async.Inbox[worldCommand]
	unitFrameReceiverLive    atomic.Bool
	framePending             atomic.Bool
	loadingFirstUpdate       bool
	loadingScreenAfter       uint64
	gameStamp                atomic.Uint32
	clock                    app.FreshClock
}

type unitCurrentCommit struct {
	world *worldObservation
	mark  uint64
	value *presentation.UnitFramePublication

	geometry  map[nap.CurrentGeometryDrawBorrow]struct{}
	withdrawn bool
}

type sourceTexturePublication struct {
	world atomic.Pointer[worldObservation]
	units bool
}

type cityTimeCommit struct {
	world *worldObservation
	mark  uint64
}

func (b *worldLink) publishCityTimeTail() {
	world := b.latest.Load()
	if world == nil {
		return
	}
	mark := b.cityTimes.Mark()
	if world.cityTimeMark == mark {
		return
	}
	prior := b.cityTimeTail.Load()
	if prior == nil || prior.world != world || prior.mark != mark {
		b.cityTimeTail.Store(&cityTimeCommit{world, mark})
	}
}
func newWorldLink() *worldLink {
	b := &worldLink{
		extent:          presentation.NewExtentExchange(),
		textWidths:      make(chan textWidthQuery),
		geometry:        make(chan geometryRequest),
		plotRetirements: make(chan plotRetirementRequest),
	}
	b.beginCycle()
	return b
}

func (b *worldLink) endPresentation() {
	close(b.lastFrame)
}

func (b *worldLink) presentationEnded() bool {
	select {
	case <-b.lastFrame:
		return true
	default:
		return false
	}
}

func (b *worldLink) beginCycle() {
	b.stop = make(chan struct{})
	b.worldCycle = worldCycle{
		lastFrame:           make(chan struct{}),
		unitPublished:       make(chan struct{}, 1),
		plotRegions:         async.NewInbox[terrain.PlotRegionReply](),
		cityLayouts:         async.NewInbox[lsystem.CityLayoutResult](),
		loadingArt:          make(chan loadingArtRequest),
		plotCallbacks:       make(chan plotCallbackRequest),
		plotCallbacksClosed: make(chan struct{}),
		minimaps:            async.NewInbox[minimapDraw](),
		files:               worldFiles{replies: async.NewInbox[fileReply]()},
		commands:            async.NewInbox[worldCommand](),
	}
	if o := b.overlay; o != nil {
		o.beginCycle()
	}
}

func (b *worldLink) publishMapAppearance(p gamecore.Provider) error {
	prev := b.latest.Load()
	if prev == nil {
		return nil
	}
	player, team, err := session.ActivePerspective(p)
	if errors.Is(err, session.ErrNoPerspective) {
		return nil
	}
	if err != nil {
		return err
	}
	oldPlayer, oldTeam := prev.surface.Fog().Perspective()
	display, err := session.MapDisplay(p)
	if err != nil {
		return err
	}
	fogMode, err := session.FogOfWarMode(p)
	if err != nil {
		return err
	}
	if player != oldPlayer || team != oldTeam || prev.surface.MapDisplay() != display || prev.surface.Fog().FogMode() != fogMode {
		turn, e := session.ReadTurnSlice(p)
		if e != nil {
			return e
		}
		return b.capture(p, turn, nil)
	}
	indicators, err := session.MapIndicators(p)
	if err != nil {
		return err
	}
	grid, err := session.MapGrid(p)
	if err != nil {
		return err
	}
	culture, err := session.CultureBorders(p, prev.surface)
	if err != nil {
		return err
	}
	marks, err := session.MapPlotMarks(p)
	if err != nil {
		return err
	}
	yields, err := session.MapYieldLayer(p)
	if err != nil {
		return err
	}
	surface := prev.surface.WithGrid(grid).WithCulture(culture).WithPlotMarks(marks).WithYieldLayer(yields)
	if prev.indicators == indicators && prev.surface == surface {
		return nil
	}
	next := *prev
	next.indicators = indicators
	next.surface = surface
	if prev.surface.GridMode() != grid {
		next.globeTexture, err = session.PendingGlobeTexture(p)
		if err != nil {
			return err
		}
	}
	next.revision++
	b.latest.Store(&next)
	b.publishCityTimeTail()
	return nil
}

func (b *worldLink) letterScroll() bool {
	keys, _ := b.engine.Load().Text("CameraScrollKeys")
	return keys == "WASD" && !b.interfaceFocused.Load()
}

func (b *worldLink) sampleFocus(p gamecore.Provider) error {
	focused, err := session.InterfaceFocused(p)
	if err != nil {
		return err
	}
	b.interfaceFocused.Store(focused)
	allowed, err := session.MainCameraNavigationAllowed(p)
	b.cameraAllowed.Store(allowed)
	return err
}

func (b *worldLink) capture(p gamecore.Provider, turn session.TurnSlice, inputs *worldInputs) error {
	captureStart := b.profiler.simStart()

	fresh, err := session.ReadTurnSlice(p)
	if err != nil {
		return err
	}
	turn = fresh
	if err := b.sampleFocus(p); err != nil {
		return err
	}
	view, err := session.CaptureTerrain(p)
	if err != nil {
		return err
	}
	units, err := session.CaptureVisibleUnits(p, view.Fog())
	if err != nil {
		return err
	}
	flags, err := session.WorldFlags(p)
	if err != nil {
		return err
	}
	if b.latest.Load() == nil {
		if _, e := session.PollCityLayouts(p, turn.Turn, nil); e != nil {
			return e
		}
	}
	cities, err := session.WorldCityBillboards(p, view.Fog())
	if err != nil {
		return err
	}
	cam, err := session.CurrentCamera(p)
	if err != nil {
		return err
	}
	incarnation, err := session.UnitFrameIncarnation(p)
	if err != nil {
		return err
	}
	mapCalls, mapKnown := session.MapGenerationCalls(p)
	v := &worldObservation{mapGenerationCalls: mapCalls, mapGenerationKnown: mapKnown, sourceVisualRevision: turn.VisualRevision, sourceMotionCount: turn.MotionCount, unitIncarnation: incarnation, cityTimeMark: b.cityTimes.Mark(), cities: cities, flags: flags, path: b.path, camera: cam, surface: view, units: units, clock: b.clock, revision: 1, localTurn: turn.LocalTurn, turn: turn.Turn}
	v.backdrop, err = session.FrozenWorldBackground(p)
	if err != nil {
		return err
	}
	v.lens, v.cameraMap, err = session.OrdinaryCamera(p, view)
	if err != nil {
		return err
	}
	v.renderMask, err = session.WorldRenderMask(p)
	if err != nil {
		return err
	}
	v.indicators, err = session.MapIndicators(p)
	if err != nil {
		return err
	}
	v.globeTexture, err = session.PendingGlobeTexture(p)
	if err != nil {
		return err
	}
	for _, u := range units {
		if u.SelectionHead {
			a, err := session.MiscEffect(p, "ART_UNITGROUP_GROUNDSELECTION")
			if err != nil {
				return err
			}
			v.effect = &a
			break
		}
	}

	v.unitMark = b.unitPresentation.Mark()
	if prev := b.latest.Load(); prev != nil {
		v.revision = prev.revision + 1
		v.worldInputs = prev.worldInputs
	}
	v.sight = make(map[uint64]formation.Sighting, len(units))
	var prior map[uint64]formation.Sighting
	if prev := b.latest.Load(); prev != nil {
		oldPlayer, oldTeam := prev.surface.Fog().Perspective()
		player, team := view.Fog().Perspective()
		if oldPlayer == player && oldTeam == team {
			prior = prev.sight
		}
	}
	for _, u := range units {
		if u.Body == nil || u.Body.Current != nil {
			continue
		}
		entry, ok := prior[u.Body.Serial]
		if !ok || entry.Generation != u.Body.Generation {
			entry = formation.Sighting{Epoch: v.revision, After: v.unitMark, Generation: u.Body.Generation}
		}
		entry.Members = len(u.Body.VisibleMembers())
		v.sight[u.Body.Serial] = entry
	}

	if inputs != nil {
		v.worldInputs = *inputs
	}
	v.sceneRevision = v.revision
	b.storeTerrainPublication(v)
	b.initialSurface = nil
	b.cityTimeTail.Store(nil)
	b.profiler.simEnd("world_capture", captureStart, turn.Turn, turn.LocalTurn)
	return nil
}

func (b *worldLink) storeTerrainPublication(v *worldObservation) {
	b.latest.Store(v)
	if pending := b.sourceTexturePending.Load(); pending != nil {
		pending.world.Store(v)
	}
}

func (b *worldLink) publishFrameFog(value *presentation.UnitFramePublication) error {
	if value.FogEffect == nil {
		return nil
	}
	world := b.latest.Load()
	if world == nil || world.surface == nil || world.unitIncarnation != value.Frame.Incarnation {
		return errors.New("fog frame lost its mapped WORLD")
	}
	next := *world
	next.surface = world.surface.WithFogEffect(value.FogEffect)
	next.revision++
	b.storeTerrainPublication(&next)
	b.publishCityTimeTail()
	return nil
}

func (v *worldInputs) record(move *issuedMove) {
	if move.Target.Pointer != nil {
		v.pointerEvents++
		if r := move.Pointer; r != nil {
			v.lastPointer = r
			if r.Reported {
				v.mouseReports++
			}
			if r.Consumed {
				v.mouseVetoes++
			}
			if r.Move != nil || r.Mission != nil && r.Mission.Accepted || r.Selected || r.Looked || r.Cancelled {
				v.commands++
			}
			if r.Move != nil {
				v.last = move
			}
		}
	} else if move.Target.Flyout != nil {
		if !move.Target.Flyout.Dismiss && move.Rejected == "" {
			v.commands++
			v.lastFlyout = move.Flyout
		}
	} else {
		v.keyEvents++
		v.commands++
		if a := move.KeyAction; a != nil && (a.Consumed || a.Index >= 0) {
			v.lastAction = a
		}
	}
}

func (b *worldLink) pointerMotion(land *window.Land, e window.GroundEvent) {
	if land == nil || !e.Motion {
		return
	}
	hover := session.GroundHover{X: int(e.X), Y: int(e.Y), Active: e.Ground, View: land.DisplayProjection()}
	motion := session.InterfacePointerMotion{Hover: hover, GUIHit: e.GUIHit, HeldButtons: e.HeldButtons}
	var stamp time.Time
	if b.profiler != nil && b.profiler.active.Load() {
		stamp = time.Now()
	}
	b.commands.Post(worldCommand{motion: &motion, posted: stamp})
}

func (b *worldLink) order(land *window.Land, e window.GroundEvent) {

	if land == nil {
		return
	}
	if arrow := window.ScrollKeyToken(e); arrow != "" && b.letterScroll() {
		e.Key = arrow
	}
	v := land.Report()
	var reply chan bool
	mainIncarnation, physicalMain := land.PhysicalMainIncarnation()
	wheel := e.Key == "" && (e.Button == 4 || e.Button == 5)
	if wheel {
		if !e.Pressed || b.interfaceFocused.Load() || b.flyout.Load() != nil || (!e.Ctrl && e.Shift) {
			return
		}
		if !physicalMain {
			if e.Ctrl {
				reply = make(chan bool, 1)
			}
			b.wheelQueue = append(b.wheelQueue, wheelGesture{out: e.Button == 5, player: v.Player, team: v.Team, reply: reply})
			if !e.Ctrl {
				return
			}
		}

	}
	projection := land.DisplayProjection()
	c := mapClick{wheelReply: reply, Player: v.Player, Team: v.Team, Alt: e.Alt, Shift: e.Shift, Ctrl: e.Ctrl}
	if e.Key != "" {
		c.Key = &session.GroundKey{Token: e.Key, Down: e.Pressed, Alt: e.Alt, Shift: e.Shift, Ctrl: e.Ctrl, X: int(e.X), Y: int(e.Y), View: projection}
	} else {
		if e.Button != 1 && e.Button != 2 && !wheel {
			return
		}
		c.Pointer = &session.GroundPointer{Button: e.Button, Down: e.Pressed, Double: e.Double, DoubleClickMillis: e.DoubleClickMillis, ClientX: int(e.X), ClientY: int(e.Y), Alt: e.Alt, Shift: e.Shift, Ctrl: e.Ctrl, View: projection}
		if e.Button == 1 && e.Pressed && !e.GUIHit {
			c.Pointer.CityBar = land.CityBarAt(int(e.X), int(e.Y))
		}
		if wheel && physicalMain {
			c.Pointer.MainIncarnation = mainIncarnation
		}
	}
	if b.profiler != nil && b.profiler.active.Load() {
		c.posted = time.Now()
	}
	b.commands.Post(worldCommand{input: &c})
}

func (b *worldLink) run(p gamecore.Provider, saves *singlePlayerSaves, initialize func() error) error {
	if b.commandReceiver != nil || b.installInitialCommands != nil || b.unitFrameReceiverLive.Load() {
		return errors.New("nested WORLD command receiver lifetime")
	}
	defer func() {
		b.unitFrameReceiverLive.Store(false)
		b.commandReceiver = nil
	}()
	run := func() error {
		if err := initialize(); err != nil {
			if err == errLoadingApplicationDone && b.exitDesktop && b.clean.Load() {
				b.cancelWorldCommands(b.commands.Take())
				return nil
			}
			return err
		}
		if b.overlay != nil && b.installInitialCommands == nil {
			return session.WithWorldHUD(p, &b.overlay.log.control, b.overlay.messageText.Store, func() error { return b.runGame(p, saves) })
		}
		return b.runGame(p, saves)
	}

	if b.initialSurface != nil {
		if water, ok := b.initialSurface.WaterSource(); ok && water.Plan.Capability == fxcontract.WaterColonization {
			initializeAndPlay := run
			run = func() error {
				return session.WithAutoSave(p, saves.automatic, func() error {
					b.installInitialCommands = func(state session.TurnSlice) error {
						if !b.latest.Load().projectedWater() {
							return errors.New("initial command receiver lost the resolved projected WORLD")
						}
						_, err := b.installWorldCommandReceiver(p, saves, state)
						return err
					}
					defer func() { b.installInitialCommands = nil }()

					if b.overlay != nil {
						return session.WithWorldHUD(p, &b.overlay.log.control, b.overlay.messageText.Store, initializeAndPlay)
					}
					return initializeAndPlay()
				})
			}
		}
	}
	if b.overlay == nil {
		return run()
	}
	return session.WithMinimapChanges(p, func(s *minimap.Surface) error { return b.requestMinimapChange(p, s) }, run)
}
func (b *worldLink) runGame(p gamecore.Provider, saves *singlePlayerSaves) error {
	if err := b.requirePlotConstruction(true); err != nil {
		return err
	}
	view, err := session.ObserveTurns(p)
	if err != nil {
		return err
	}
	run := func() error {
		timer := time.NewTimer(b.clock.Wait(session.GameMilliseconds()))
		defer timer.Stop()
		receiver := b.commandReceiver
		if receiver == nil {
			state, e := session.ReadTurnSlice(p)
			if e != nil {
				return e
			}
			if e = b.capture(p, state, nil); e != nil {
				return e
			}
			receiver, e = b.installWorldCommandReceiver(p, saves, state)
			if e != nil {
				return e
			}
		}
		var observed *session.TurnView

		var simulationPhase string
		playwatch.Turn(receiver.state.Turn)
		var simulationStart time.Time
		finishSimulationPhase := func() {
			if simulationPhase != "" {
				b.profiler.simEnd(simulationPhase, simulationStart, receiver.state.Turn, receiver.state.LocalTurn)
				simulationPhase = ""
				playwatch.Simulation.Mark(playwatch.Idle)
			}
		}
		beginSimulationPhase := func(kind string) {
			finishSimulationPhase()
			simulationPhase, simulationStart = kind, b.profiler.simStart()
			playwatch.GamePhase(kind)
		}

		defer finishSimulationPhase()
		update := func() error {
			return b.withRendererRetirementBatch(func() error {
				b.clock.Stamp(session.GameMilliseconds())
				b.gameStamp.Store(b.clock.Last)

				simStart := b.profiler.simStart()
				scope := playwatch.Simulation.Enter(playwatch.Update)
				next, err := session.UpdateGame(p)
				scope.Leave()
				if err == nil {
					playwatch.Turn(next.Turn)
				}
				if err != nil {
					return err
				}
				if b.campaign != nil && b.campaign.started {
					if err := b.campaign.progress.advance(p, next); err != nil {
						return err
					}
				}
				b.profiler.simEnd("game_update", simStart, next.Turn, next.LocalTurn)
				if b.overlay != nil {
					if e := b.overlay.pump(p); e != nil {
						return e
					}
				}
				cityChanged, e := session.PollCityLayouts(p, next.Turn, b.cityLayouts.Take())
				if e != nil {
					return e
				}
				published := view.Latest()
				cam, err := session.CurrentCamera(p)
				if err != nil {
					return err
				}
				if cityChanged || b.latest.Load() == nil || b.latest.Load().camera != cam || published != observed || next.Turn != receiver.state.Turn || next.LocalTurn != receiver.state.LocalTurn || next.VisualRevision != receiver.state.VisualRevision || next.MotionCount != receiver.state.MotionCount {
					if err := b.capture(p, next, nil); err != nil {
						return err
					}
				} else {
					if err := b.sampleFocus(p); err != nil {
						return err
					}

					if b.overlay == nil {
						if e := b.publishMapAppearance(p); e != nil {
							return e
						}
					}
					b.publishCityTimeTail()
				}
				receiver.state, observed = next, published
				return nil
			})
		}

		drain := func(clean bool) error {
			beginSimulationPhase("sdk_input_batch")
			if err := receiver.apply(); err != nil {
				return err
			}
			finishSimulationPhase()
			if !b.exitDesktop && !b.returnMenu && b.files.next == nil {
				if err := b.persistence(saves); err != nil {
					return err
				}
			}
			if clean {
				b.clean.Store(true)
			}
			return nil
		}
		var firstTimerApplied bool
		firstScreenApplied := b.overlay == nil
		var loading *loadingQualification
		for {
			if done, err := receiver.applicationDone(); err != nil || done {
				b.cancelWorldCommands(b.commands.Take())
				return err
			}
			if b.files.next != nil || b.returnMenu {
				b.cancelWorldCommands(b.commands.Take())
				return nil
			}

			if b.presentationEnded() {
				return drain(true)
			}
			if loading == nil {
				beginSimulationPhase("sdk_loop_prepare")
				menu, e := session.CurrentFlyout(p)
				if e != nil {
					return e
				}
				b.flyout.Store(menu)
				path, err := session.AdvancePointerPreview(p, time.Now())
				if err != nil {
					return err
				}
				if path != b.path {
					b.path = path
					if err := b.capture(p, receiver.state, nil); err != nil {
						return err
					}
				}
				if err := b.persistence(saves); err != nil || b.files.next != nil {
					return err
				}
				finishSimulationPhase()
			}
			timerEvent, screenEvent := b.worldTickSources(timer.C, firstTimerApplied, firstScreenApplied)
			regionEvent, fileEvent := b.plotRegions.Ready(), b.files.replies.Ready()
			var loadingSend chan loadingArtRequest
			var loadingReply <-chan loadingArtReply
			var loadingRequest loadingArtRequest
			if loading != nil {

				timerEvent, screenEvent, regionEvent, fileEvent = nil, nil, nil, nil
				if loading.sent {
					loadingReply = loading.request.reply
				} else {
					loadingSend, loadingRequest = b.loadingArt, loading.request
				}
			}
			select {
			case loadingSend <- loadingRequest:
				loading.sent = true
			case reply := <-loadingReply:
				complete, e := b.continueLoadingFirstUpdate(p, loading, reply)
				if e != nil {
					return e
				}
				receiver.state, err = session.ReadTurnSlice(p)
				if err != nil {
					return err
				}
				if complete {
					loading = nil
				}
			case <-b.lastFrame:
				return drain(true)
			case <-b.stop:
				return drain(false)
			case <-b.extent.Results.Ready():
				beginSimulationPhase("sdk_resolution")
				if e := saves.rt.AdvanceResolution(); e != nil {
					return e
				}
			case <-screenEvent:
				beginSimulationPhase("sdk_screen_tick")
				if e := saves.rt.AdvanceResolution(); e != nil {
					return e
				}
				if e := b.requestMinimap(p); e != nil {
					return e
				}
				tick := b.overlay.clock.Take()
				quarter := false
				if e := saves.rt.AdvanceInterface(tick, func() error {
					quarter = true
					if err := b.overlay.pump(p); err != nil {
						return err
					}
					if err := session.AdvanceHUDLines(p, b.overlay.blocksWorld()); err != nil {
						return err
					}
					return b.overlay.publishHUDStatus(p)
				}); e != nil {
					var menu *session.MainMenuRequest
					if !errors.As(e, &menu) || !onlyErrorCause(e, menu) {
						return e
					}
					if menu.LoadFile != "" {
						b.files.next, e = b.files.loader.prepare(menu.LoadFile)
						return e
					}
					if e := b.observeMainMenuTerminal(p); e != nil {
						return e
					}
					b.returnMenu = true
					return nil
				}
				if done, err := receiver.applicationDone(); err != nil || done {
					b.cancelWorldCommands(b.commands.Take())
					return err
				}
				if e := b.publishMapAppearance(p); e != nil {
					return e
				}
				if quarter && b.campaign != nil {
					b.campaign.markHUD(receiver.state.Turn, b.overlay.controls.Snapshot())
				}
				firstScreenApplied = firstScreenApplied || tick.Sequence() > b.loadingScreenAfter
			case <-regionEvent:
				beginSimulationPhase("sdk_plot_regions")

				changed, err := session.ApplyPlotRegions(p, b.plotRegions.Take())
				if err != nil {
					return err
				}
				if changed {
					next, err := session.ReadTurnSlice(p)
					if err != nil {
						return err
					}
					if err = b.capture(p, next, nil); err != nil {
						return err
					}
					receiver.state = next
				}
			case <-fileEvent:

			case request := <-b.plotCallbacks:
				receiver.handlePlotCallback(request)
			case <-b.commands.Ready():
				beginSimulationPhase("sdk_resolution")
				if e := saves.rt.AdvanceResolution(); e != nil {
					return e
				}
				beginSimulationPhase("sdk_input_batch")
				if err := receiver.apply(); err != nil {
					return err
				}
			case <-timerEvent:
				beginSimulationPhase("sdk_timer_messages")

				if _, err := session.DrainMessages(p); err != nil {
					return err
				}
				if done, err := receiver.applicationDone(); err != nil || done {
					b.cancelWorldCommands(b.commands.Take())
					return err
				}
				allowed, err := session.CanAdvance(p)
				if err != nil {
					return err
				}
				if allowed && b.campaign != nil {
					allowed, err = b.campaign.allow(p, receiver.state)
					if err != nil {
						return err
					}
				}
				if allowed && b.clock.Wait(session.GameMilliseconds()) == 0 {
					beginSimulationPhase("sdk_game_tick")
					if err := update(); err != nil {
						return err
					}
					finishSimulationPhase()
				}
				wait := b.clock.Wait(session.GameMilliseconds())
				if !allowed {
					wait = 250 * time.Millisecond
				}
				timer.Reset(wait)
				firstTimerApplied = true
			}
			finishSimulationPhase()
			if b.exitDesktop {
				b.cancelWorldCommands(b.commands.Take())
				return nil
			}
			if b.loadingFirstUpdate && loading == nil && receiver.firstFrameApplied && receiver.firstEngineFrameApplied && firstScreenApplied && firstTimerApplied {
				if b.overlay != nil && b.overlay.observeActions {
					fmt.Fprintf(os.Stderr, "Loading first SDK handlers complete world=%d hud=%d\n", b.latest.Load().revision, b.overlay.controls.Snapshot().Revision())
				}

				loading, err = b.beginLoadingFirstUpdate(p)
				if err != nil {
					return err
				}
				receiver.state, err = session.ReadTurnSlice(p)
				if err != nil {
					return err
				}
			}
		}
	}
	if b.overlay != nil && saves != nil && saves.rt != nil {
		play := run
		run = func() error { return b.overlay.withContact(p, saves.rt, play) }
	}
	if b.commandReceiver != nil {

		return run()
	}
	return session.WithAutoSave(p, saves.automatic, run)
}
