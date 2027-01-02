//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"image/png"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"bonasusx5/internal/app"
	"bonasusx5/internal/assets"
	"bonasusx5/internal/formation"
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/terrain"
	"bonasusx5/internal/window"
)

type generatedTerrainReport struct {
	Plots, Land, Areas      int
	PlotTypes, TerrainTypes map[int]int
}

func copyGeneratedTerrainReport(v *session.Terrain) *generatedTerrainReport {
	if v == nil {
		return nil
	}
	return &generatedTerrainReport{
		Plots: v.Plots, Land: v.Land, Areas: v.Areas,
		PlotTypes: maps.Clone(v.PlotTypes), TerrainTypes: maps.Clone(v.TerrainTypes),
	}
}

type worldReport struct {
	FirstWaterDraw            *worldWaterDrawReport    `json:",omitempty"`
	LastWaterDraw             *worldWaterDrawReport    `json:",omitempty"`
	WaterPlan                 *fxcontract.WaterPlan    `json:",omitempty"`
	Renderer                  *window.RendererIdentity `json:",omitempty"`
	FailurePolicy             string
	DiagnosticsJournal        string `json:",omitempty"`
	RenderMask                presentation.RenderMask
	GlobeTexture              presentation.GlobeTextureChanges
	Cursor                    *window.CursorReport          `json:",omitempty"`
	CityBars                  []window.CityBarReport        `json:",omitempty"`
	WorldFlags                []window.WorldFlagReport      `json:",omitempty"`
	CaptionFont               *window.CaptionFont           `json:",omitempty"`
	Setup                     *session.GameSetupResult      `json:",omitempty"`
	Generator                 *session.MapSettings          `json:",omitempty"`
	InterfacePath             *session.InterfacePath        `json:",omitempty"`
	UnitFigures               []window.UnitFigureReport     `json:",omitempty"`
	UnitNative                []window.UnitNativeVisibility `json:",omitempty"`
	LastPlotNative            []window.PlotNativeDraw       `json:",omitempty"`
	UnitFrame                 uint64                        `json:",omitempty"`
	UnitFramePartial          []string                      `json:",omitempty"`
	FilePrompt                *window.FilePrompt            `json:",omitempty"`
	MenuSave                  *liveSaveReport               `json:",omitempty"`
	QuickSave                 *liveSaveReport               `json:",omitempty"`
	Final                     *session.TurnSlice            `json:",omitempty"`
	Loaded                    *session.ResumedGame          `json:",omitempty"`
	Saved                     *liveSaveReport               `json:",omitempty"`
	Interface                 *playInterfaceReport          `json:",omitempty"`
	Overlay                   *window.SceneReport           `json:",omitempty"`
	Map, TileSHA256           string
	Revision, Commands        uint64
	LocalTurn                 bool
	Units                     []session.VisibleUnit
	CameraTarget              *session.CameraTarget `json:",omitempty"`
	LastFlyout                *flyoutChoice         `json:",omitempty"`
	PointerEvents             uint64
	MouseReports, MouseVetoes uint64
	LastPointer               *session.PointerResult `json:",omitempty"`
	KeyEvents                 uint64
	LastKeyAction             *session.KeyAction `json:",omitempty"`
	LastMove                  *issuedMove        `json:",omitempty"`
	Clock                     app.FreshClock
	GroundSelection           []window.GroundModelReport `json:",omitempty"`
	Scene                     window.LandReport

	LoadedSignsPhysical *[]session.MapSignPhysicalObservation `json:",omitempty"`

	GeneratedTerrain             *generatedTerrainReport `json:",omitempty"`
	GeneratedTerrainWithElements *generatedTerrainReport `json:",omitempty"`
}

type worldLoad struct {
	script  string
	flags   map[string]bool
	restore func(*script.Runtime, gamecore.Provider, func(session.ResumedGame) error) error
}

var configurePlayPort func(*assets.Catalog, *session.Profile) error
var preparePortLoad func(*assets.Catalog, *save.Envelope) (worldLoad, error)

func runWorldView(args []string, out io.Writer) error {
	return completeWorldTransition(runWorld(args, out, false))
}
func runPlay(args []string, out io.Writer) error {
	start, e := inheritedMenuStart()
	if e != nil {
		return e
	}
	return completeWorldTransition(runWorldIn(args, out, true, nil, start, nil))
}
func runWorld(args []string, out io.Writer, interactive bool) error {
	return runWorldIn(args, out, interactive, nil, nil, nil)
}
func runWorldIn(args []string, out io.Writer, interactive bool, existing *window.Window, selected *menuStart, inheritedDiagnostics *playDiagnostics) (runErr error) {
	name := "world-view"
	if interactive {
		name = "play"
	}
	f := flag.NewFlagSet(name, flag.ContinueOnError)
	f.SetOutput(out)
	width := f.Int("width", 1024, "initial client width in pixels")
	height := f.Int("height", 768, "initial client height in pixels")
	disableVSync := f.Bool("no-vsync", false, "request an unsynchronized display for frame measurements")
	water := worldWaterFlags(f)
	rendererName := f.String("renderer", "opengl", "presentation backend: opengl or vulkan")
	failureMode := bindPlayerFailurePolicy(f)
	diagnosticsDir := f.String("presentation-diagnostics-dir", "", "existing private directory for a bounded presentation journal")
	uncapped := f.Bool("uncapped", false, "ignore frame limits on the live map, independently of VSync")
	profileDir := f.String("frame-profile-dir", "", "existing directory for a bounded frame timing capture")
	frames := bindFrameControls(f, 600, "number of complete live world iterations to sample")
	core := f.String("gamecore", os.Getenv("X5_GAMECORE"), "frozen BTS provider")
	mod := f.String("mod", "", "selected BTS mod")
	ini := f.String("ini", "", "CivilizationIV.ini for the selected installation")
	var language languageChoice
	language.bind(f)
	personal := f.String("personal-dir", "", "selected personal BTS directory containing PublicMaps, Mods and Saves/WorldBuilder")
	documents := f.String("documents-dir", "", "explicit Documents directory for original Python scripts")
	windowsNLS := f.String("windows-nls-dir", "", "explicit directory of the selected Windows NLS dataset")
	audioServer, observeUnitSound := bindPlayerAudio(f)
	localData := f.String("local-data-dir", "", "local BTS application data directory containing Profiles")
	profile := f.String("profile-file", "", "selected BTS user profile")
	mapName := f.String("map", "", "installed map script")
	scenario := f.String("scenario", "", "open a text WorldBuilder scenario as a new game")
	scenarioSeat := f.Int("scenario-slot", -1, "playable authored slot (default: first playable)")
	setupFile := f.String("setup", "", "original SDK setup choices in JSON")
	capture := f.String("capture-window", "", "save a PNG read from the mapped client")
	hold := f.Duration("window-hold", 0, "duration after the first complete map (zero waits for window close in play mode)")
	play := f.Bool("play", interactive, "keep the SDK running and deliver right-click orders to its selected unit")
	graphics := f.Bool("sdk-graphics", false, "run original graphical world setup against the active scene services")
	observeSignsPhysical := f.Bool("observe-sign-physical", false, "copy borrowed physical Sign values at manual saves and completed graphical cold restore")
	replays := f.String("replays-dir", "", "replay archive directory (default: Replays in the selected BTS personal directory or XDG BonasusX5 data)")
	saves := f.String("saves-dir", "", "destination directory for native single-player autosaves")
	var initialScene, firstFrame bool
	if !interactive {
		f.BoolVar(&firstFrame, "first-scene-frame", false, "observe the first ordinary graphical update following world graphics setup")
		f.BoolVar(&initialScene, "initial-scene", false, "observe the original first player and map graphical setup before the application starts its screens")
	}
	var loadPath, saveOnExit string
	autoUntil := -1
	var fileBudget, worldBudget int64
	if interactive {
		if newPlayProgress != nil {
			f.IntVar(&autoUntil, "autoplay-until", -1, "return control after presenting each turn through this turn")
		}
		f.StringVar(&loadPath, "load", "", "open an existing BTS save in this play window")
		f.StringVar(&saveOnExit, "save-on-exit", "", "write the continued world at normal window close")
		f.Int64Var(&fileBudget, "file-budget", 128<<20, "maximum snapshot bytes")
		f.Int64Var(&worldBudget, "world-budget", 256<<20, "maximum inflated world bytes")
	}
	civ, err := parseInstallationFlags(f, args)
	if err != nil {
		return err
	}
	if *windowsNLS != "" {
		absolute, err := filepath.Abs(*windowsNLS)
		if err != nil {
			return err
		}
		*windowsNLS = absolute
	}
	backend, rendererErr := playRendererBackend(*rendererName)
	if rendererErr != nil {
		return rendererErr
	}
	var rendererIdentity *window.RendererIdentity
	if existing != nil {
		actual, e := existing.RendererIdentity()
		if e != nil {
			return e
		}
		backend, e = borrowPlayRenderer(f, backend, actual)
		if e != nil {
			return e
		}
		rendererIdentity = &actual
	}
	failurePolicy, policyErr := window.ParseFailurePolicy(*failureMode)
	if policyErr != nil {
		return policyErr
	}
	if existing != nil && existing.FailurePolicy() != failurePolicy {
		return errors.New("WORLD transition cannot change the active Window failure policy")
	}
	if frames.readyUnitDraw && failurePolicy != window.Strict {
		return errors.New("parity frame qualification requires --failure-policy strict")
	}
	if frames.exitAfter && *profileDir == "" {
		return errors.New("automatic profile exit requires --frame-profile-dir")
	}
	if frames.palettes && *profileDir == "" {
		return errors.New("--frame-unit-palettes requires --frame-profile-dir")
	}
	if frames.readyUnitDraw && *profileDir == "" {
		return errors.New("--frame-ready-unit-draw requires --frame-profile-dir")
	}
	if frames.samples <= 0 {
		return errors.New("frame sample count must be positive")
	}
	if *width <= 0 || *height <= 0 || int64(*width) > 1<<31-1 || int64(*height) > 1<<31-1 {
		return errors.New("invalid client dimensions")
	}
	if *core == "" || civ == "" || *hold < 0 || f.NArg() != 0 {
		return fmt.Errorf("%s requires --civ4 and --gamecore", name)
	}
	if *observeSignsPhysical && (!interactive || !*play || !*graphics) {
		return errors.New("--observe-sign-physical requires interactive --play --sdk-graphics")
	}
	if *saves != "" && !*play {
		return errors.New("--saves-dir requires --play")
	}
	initialScene = initialScene || firstFrame
	if err := water.validate(f, *graphics || initialScene); err != nil {
		return err
	}
	if initialScene && *play {
		return errors.New("an initial-scene observation ends before interactive turns")
	}
	if *scenarioSeat < -1 || (*scenarioSeat != -1 && *scenario == "") {
		return errors.New("--scenario-slot requires a WorldBuilder scenario and a valid slot")
	}
	if interactive && *saves == "" {
		base := os.Getenv("XDG_DATA_HOME")
		if !filepath.IsAbs(base) {
			home, e := os.UserHomeDir()
			if e != nil {
				return e
			}
			base = filepath.Join(home, ".local", "share")
		}
		*saves = filepath.Join(base, "BonasusX5", "Saves", "single")
	}
	diagnostics := inheritedDiagnostics
	if diagnostics != nil {
		if existing == nil {
			return errors.New("inherited diagnostics require the existing outer Window")
		}
		if err := diagnostics.borrow(*diagnosticsDir, failurePolicy); err != nil {
			return err
		}
	} else {
		var journalErr error
		diagnostics, journalErr = openPlayDiagnostics(*diagnosticsDir, failurePolicy, os.Stderr)
		if journalErr != nil {
			return journalErr
		}
		if diagnostics != nil {

			defer func() { runErr = diagnostics.finish(runErr) }()
		}
	}
	loader := playLoader{flags: f, frames: *frames, fileBudget: fileBudget, worldBudget: worldBudget, provider: *core, installation: civ, mod: *mod, ini: *ini, saveOnExit: saveOnExit}
	cfg := window.Config{Backend: backend, FailurePolicy: failurePolicy, Library: os.Getenv("X5_LIBGODOT"), Width: *width, Height: *height, DisableVSync: *disableVSync}
	if interactive && existing == nil && loadPath == "" && *mapName == "" && *scenario == "" {

		if !flagSetExplicitly(f, "mod") && os.Getenv(returnToMainEnv) == "" {
			loader.mod = configuredMod(loader, *personal)
		}
		return runScenarioMenu(loader, *personal, *saves, language, cfg, out, diagnostics)
	}
	var setup session.GameSetup
	var envelope *save.Envelope
	var savedInput []byte
	var terminalLoaded *worldTerminalLoaded
	if loadPath != "" {
		if *mapName != "" || *setupFile != "" || *scenario != "" {
			return errors.New("a saved game supplies its own map and setup")
		}
		raw, info, e := selected.readSave(loadPath, fileBudget)
		if e != nil {
			return e
		}
		if e = distinctSaveOnExit(info, saveOnExit); e != nil {
			return e
		}
		envelope, e = save.Decode(raw, worldBudget)
		if e != nil {
			return e
		}
		required, e := savedProfile(envelope.Header)
		if e != nil {
			return e
		}
		if flagSetExplicitly(f, "mod") && !strings.EqualFold(required, *mod) {
			return fmt.Errorf("saved mod %q differs from selected mod %q", required, *mod)
		}
		*mod = required
		loader.mod = required
		savedInput = raw
		if diagnostics != nil {
			terminalLoaded = &worldTerminalLoaded{RequestedPath: loadPath, FileBytes: len(raw),
				FileSHA256: fmt.Sprintf("%x", sha256.Sum256(raw)), Mod: required}
		}
		if selected != nil && selected.snapshot != nil {
			*mapName = selected.snapshot.mapScript
		}
	} else if *scenario != "" {
		if *mapName != "" {
			return errors.New("a WorldBuilder scenario supplies its own map")
		}
		if saveOnExit != "" {
			source, e := os.Stat(*scenario)
			if e != nil {
				return e
			}
			if e = distinctSaveOnExit(source, saveOnExit); e != nil {
				return e
			}
		}
		if *setupFile != "" {
			setup, err = readGameSetup(*setupFile)
			if err != nil {
				return err
			}
		}
		if selected != nil {
			setup.ScenarioEdits = selected.edits
		}
		*mapName = filepath.Base(*scenario)
	} else if selected != nil && selected.setup != nil {
		setup = *selected.setup
		if *play {
			setup.RememberForMap = *mapName
		}
		if *setupFile != "" {
			initial, e := readGameSetup(*setupFile)
			if e != nil {
				return e
			}
			setup.MapSeed, setup.SyncSeed = initial.MapSeed, initial.SyncSeed
			setup.MaxTurns = initial.MaxTurns
			if setup.AdvancedStartPoints == nil {
				setup.AdvancedStartPoints = initial.AdvancedStartPoints
			}
			setup.Options = mergeSetupFlags(initial.Options, setup.Options)
			setup.Victories = mergeSetupFlags(initial.Victories, setup.Victories)
		}
	} else {
		if *mapName == "" || *setupFile == "" {
			return fmt.Errorf("%s requires --setup and --map for a new game", name)
		}
		setup, err = readGameSetup(*setupFile)
		if err != nil {
			return err
		}
	}
	if selected != nil && selected.seats != nil {
		setup.Seats = selected.seats
	}
	var catalog *assets.Catalog
	var resident *menuApplication
	if selected != nil {
		resident = selected.application
	}
	fromMain := false
	if resident != nil {
		before, ok := resident.link.view.Read()
		fromMain = ok && before.MainMenu
		catalog = resident.catalog
	} else {
		catalog, err = mountPlayCatalog(civ, *mod, *ini, *personal, *documents)
		if err != nil {
			return err
		}
		defer catalog.Close()
	}
	var crtInput *session.CRTProcessInput
	if resident != nil {
		crtInput = resident.crtInput
	} else {
		crtInput, err = loadApplicationCRTInput(catalog, *windowsNLS)
		if err != nil {
			return err
		}
	}

	*documents = catalog.DocumentsDirectory()
	*profile, err = playProfileFile(catalog, *profile, *localData, *personal, *ini)
	if err != nil {
		return err
	}
	if interactive && !*play {
		return errors.New("play requires an interactive world")
	}
	if interactive && existing == nil {
		cfg, err = playWindowConfig(f, catalog, *profile, cfg)
		if err != nil {
			return err
		}
		isolated, err := needsIsolatedPlayer(catalog)
		if err != nil {
			return err
		}
		if isolated {
			var start *campaignStart
			if savedInput == nil {
				start = &campaignStart{mod: catalog.ModName(), scenario: *scenario, slot: *scenarioSeat, setup: *setupFile}
				if start.scenario == "" {
					start.script = *mapName
				}
			}
			return runIsolatedPlayer(loader, catalog, *profile, cfg, language.resolve(catalog), savedInput, start, out)
		}
	}
	var load worldLoad
	var portProfile session.Profile
	if configurePlayPort != nil {
		if err := configurePlayPort(catalog, &portProfile); err != nil {
			return err
		}
	}
	if envelope != nil && preparePortLoad != nil && portProfile.CampaignCache != "" {
		load, err = preparePortLoad(catalog, envelope)
		if err != nil {
			return err
		}
		*mapName = load.script
	} else if envelope != nil && (selected == nil || selected.snapshot == nil) {
		var verified session.SaveInfo
		if portProfile.LocalCampaign != nil {
			verified, err = session.VerifyCampaignSave(catalog, envelope, portProfile.LocalCampaign)
		} else {
			verified, err = session.VerifyMountedSave(*core, catalog, envelope, "")
		}
		if err != nil {
			return err
		}
		*mapName = verified.MapScript
	}
	if interactive && *graphics {
		if err := water.applyProfile(*profile, civ, os.Getenv("X5_COLONIZATION_ROOT"), os.Stderr); err != nil {
			return err
		}
	}
	var link *worldLink
	if resident != nil {
		link = resident.link
	} else {
		link = playLink(interactive)
	}
	link.files.loader = loader
	link.pacing.uncapped, link.pacing.noVSync = *uncapped, *disableVSync
	if autoUntil >= 0 {
		if !*graphics || envelope == nil || frames.exitAfter {
			return errors.New("graphical autoplay requires a saved game with SDK graphics")
		}
		link.campaign = &graphicalCampaign{target: autoUntil, progress: newPlayProgress(autoUntil)}
	}
	link.diagnostics = diagnostics
	link.terminalLoaded = terminalLoaded
	request := app.NewGame{Setup: setup, MapScript: *mapName, Through: app.GameStart}
	if initialScene {
		request.Through = app.Final
	}
	result := worldReport{FailurePolicy: failurePolicy.String(), DiagnosticsJournal: diagnostics.locator()}
	var final *session.TurnSlice
	var finalMapGenerationCalls uint64
	var finalMapGenerationKnown bool
	var started *session.GameSetupResult
	var generator *session.MapSettings
	var generatedTerrain, generatedTerrainWithElements *generatedTerrainReport
	var loaded *session.ResumedGame
	var loadedSignsPhysical *[]session.MapSignPhysicalObservation
	var saved *liveSaveReport
	present := func(w *window.Window) (sceneErr error) {
		if rendererIdentity == nil {
			actual, e := w.RendererIdentity()
			if e != nil {
				return e
			}
			if actual.Backend != backend {
				return errors.New("WORLD renderer identity differs from requested backend")
			}
			rendererIdentity = &actual
		}
		sourceDisplayTypedADD, profileErr := rendererIdentity.WorldSourceDisplayTypedADD()
		if profileErr != nil {
			return profileErr
		}

		if resident == nil {
			if err := w.SetImageSource(catalog); err != nil {
				return err
			}
		}
		display, err := w.Display()
		if err != nil {
			return err
		}

		sourceCapabilities, err := w.ObserveSourceDeviceCapabilities()
		if err != nil {
			return err
		}

		var localWater worldWaterCatalog
		waterOwner := &localWater
		if resident != nil {
			waterOwner = &resident.water
		} else {
			defer func() {
				if e := localWater.close(); e != nil {
					sceneErr = errors.Join(sceneErr, e)
				}
			}()
		}
		waterOption, err := waterOwner.enter(*water, w)
		if err != nil {
			return err
		}
		var waterChoice session.WorldWaterOption
		if interactive && *graphics {
			if water.fromProfile {
				waterChoice = waterOption
			} else if water.directory == "" {
				waterChoice = waterOwner.offer(w, civ, os.Getenv("X5_COLONIZATION_ROOT"), os.Stderr)
			}
		}
		pressed := w.ProcessInputOwner()
		plotShaders, err := w.PlotShaderPrograms()
		if err != nil {
			return err
		}
		vp := display.ViewportMode()
		fp, err := openFrameProfile(*profileDir, *mapName, frames.samples, vp.Width, vp.Height, w)
		if err != nil {
			return err
		}
		link.profiler = fp
		if fp != nil {
			fp.exitAfter = frames.exitAfter
			fp.UnitPalettes = frames.palettes
			fp.RequireUnitDrawReady = frames.readyUnitDraw
		}
		geometry, err := w.SharedGeometryResidency()
		if err != nil {
			return err
		}
		if resident != nil {

			if resident.geometry != geometry || resident.detachTextureRelease == nil || resident.detachPrivateImages == nil {
				return errors.New("WORLD lost its application's geometry owner")
			}
		} else {
			if err := startGameRenderer(geometry); err != nil {
				return err
			}
			detachTextureRelease, err := link.bindSourceTextureTransport(geometry)
			if err != nil {
				return err
			}

			defer detachTextureRelease()
			detachImages, err := geometry.BindPrivateSceneImageTransport(link)
			if err != nil {
				return err
			}
			defer detachImages()
		}
		if resident == nil {
			portProfile.StartupProfile, err = startupProfile(*profile)
			if err != nil {
				return err
			}
		}
		done := make(chan error, 1)
		go func() {
			var closeWorldRenderer func()
			var detachGeometry func() error
			var detachPlotPublications func()
			conf := session.Profile{PresentationDiagnostics: diagnostics.borrowedJournal(), Graphics: true, SourceFileSystem: applicationSourceFileSystem, CRTProcess: crtInput, Language: language.resolve(catalog), AudioServer: *audioServer, ObserveUnitSound: *observeUnitSound, PostMenu: true, VerifiedSave: envelope != nil, Input: &link.input}
			conf.CampaignCache, conf.CodePage = portProfile.CampaignCache, portProfile.CodePage
			conf.LocalCampaign = portProfile.LocalCampaign
			conf.StartupProfile, conf.Window = portProfile.StartupProfile, vp
			if resident == nil {
				conf.BindGraphics = func(p gamecore.Provider) error {
					detach, err := session.BindApplicationGeometryResidency(p, link, sourceCapabilities)
					if err != nil {
						return err
					}
					detachGeometry = detach
					return nil
				}
			}
			err := playApplication(resident, link, *core, catalog, conf, fromMain && envelope == nil, func(r *script.Runtime, p gamecore.Provider, text *gametext.Catalog) error {
				recordDisplay(*rendererIdentity, catalog.ModName(), p)

				if *setupFile == "" && envelope == nil {
					if selected != nil {
						request.Setup.MapSeed, request.Setup.SyncSeed = selected.mapSeed, selected.syncSeed
					} else if *scenario != "" {
						request.Setup.MapSeed, request.Setup.SyncSeed = startSeeds(catalog)
					}
				}
				closeRenderer, e := session.OpenWorldRenderer(p, plotShaders, sourceCapabilities)
				if e != nil {
					return e
				}

				if resident != nil {
					resident.closeWorldRenderer = closeRenderer
				} else {
					closeWorldRenderer = closeRenderer
				}
				if resident != nil {
					if resident.detachGeometry == nil {
						return errors.New("WORLD has no application graphics binding")
					}
				} else if detachGeometry == nil {
					return errors.New("WORLD bootstrap returned without its application graphics binding")
				}

				if e := session.BindProcessInput(p, pressed); e != nil {
					return e
				}
				if e := session.RefreshApplicationGeometryResidency(p, sourceCapabilities); e != nil {
					return e
				}
				detachCamera, e := session.BindWorldCameraBootstrap(p, link)
				if e != nil {
					return e
				}
				defer detachCamera()
				detachPlot, e := session.BindPlotPublications(p, worldPlotPoseDomain, link.retirePlotPublication, link.applyPlotActorChanges, link.queryPlotRegion, link.posePlotParent, link.materializePlotPublication)
				if e != nil {
					return e
				}
				if resident != nil {
					resident.detachPlotPublications = detachPlot
				} else {
					detachPlotPublications = detachPlot
				}
				sound, e := session.SoundOutput(p)
				if e != nil {
					return e
				}
				link.movieAudio.Store(sound)
				particleProcess, e := session.GraphicsParticles(p)
				if e != nil {
					return e
				}
				link.particleProcess.Store(particleProcess)
				if link.overlay != nil {
					styles, err := r.ScreenTheme()
					if err != nil {
						return err
					}
					face, err := styles.NormalFont()
					if err != nil {
						return err
					}
					banks, err := session.CaptionGameFonts(p)
					if err != nil {
						return err
					}
					link.gameFonts.Store(banks)
					link.font.Store(&face)
					menu, e := styles.Lookup("GFC_Control_StandardMenu_Style")
					if e != nil {
						return e
					}
					link.menuStyle.Store(menu)
					help, err := styles.Lookup("SF_CtrlTheme_Civ4_Control_Panel_HudHelp_Style")
					if err != nil {
						return err
					}
					link.hudHelp.Store(help)
				}
				if err := bindDisplayProfile(context.Background(), r, p, *profile, &display, *audioServer); err != nil {
					return err
				}
				if err := r.BindCloudFog(link.cloudFog.Store); err != nil {
					return err
				}
				defer r.BindCloudFog(nil)
				if err := r.BindFramePacing(link.pacing.publish); err != nil {
					return err
				}
				defer r.BindFramePacing(nil)
				if interactive && *graphics {
					link.waterPreference = worldWaterPreference{option: waterChoice, applied: water.fromProfile, requested: water.fromProfile}
					defer func() { link.waterPreference = worldWaterPreference{} }()
					if err := r.BindColonizationWater(link.canChangeWater, link.waterPreference.selectWater); err != nil {
						return err
					}
					defer r.BindColonizationWater(nil, nil)
				}
				if *graphics || initialScene {
					if err := session.SelectGraphicalWorldWithWater(p, waterOption); err != nil {
						return err
					}
				}
				detachCityTime, timeErr := session.AttachCityEntityTime(p, &link.cityTimes)
				if timeErr != nil {
					return timeErr
				}
				defer detachCityTime()
				detachUnits, e := session.AttachUnitPresentation(p, &link.unitPresentation)
				if e != nil {
					return e
				}
				defer detachUnits()
				owner := &singlePlayerSaves{text: text, catalog: catalog, rt: r, p: p, codePage: conf.CodePage, directory: *saves, isolatedDirectory: flagSetExplicitly(f, "saves-dir"), loaded: envelope, observeSignsPhysical: *observeSignsPhysical}
				request.OnAutoSave = owner.initial
				var closeSlidesMusic func()
				defer func() {
					if closeSlidesMusic != nil {
						closeSlidesMusic()
					}
				}()
				windowLoop := func() error {
					if !*play {
						return link.capture(p, session.TurnSlice{}, nil)
					}
					initialize := func() error {
						if e := r.ShowWorldInterface(); e != nil {
							return e
						}
						if e := link.prepareLoadingWorld(p); e != nil {
							return e
						}

						if fromMain && envelope == nil {
							if err := link.loadingRequest(p, loadingArtRequest{finish: true, reply: make(chan loadingArtReply, 1)}); err != nil {
								return err
							}
							if err := session.ReleaseLoadingSoundtrack(p); err != nil {
								return err
							}
							if closeSlidesMusic != nil {
								closeSlidesMusic()
								closeSlidesMusic = nil
							}
						}
						if link.overlay != nil {
							link.overlay.observeActions = *hold > 0
							if e := link.overlay.start(p); e != nil {
								return e
							}
							if e := link.requestMinimap(p); e != nil {
								return e
							}
						}
						return link.releaseLoadingWorld(p)
					}
					files := link.gameFiles(owner)
					if e := session.WithGameFiles(p, files, func() error {
						return link.run(p, owner, initialize)
					}); e != nil {
						return e
					}

					if link.files.next != nil || link.returnMenu {
						return nil
					}
					observed, e := session.ReadTurnSlice(p)
					if e != nil {
						return e
					}
					finalMapGenerationCalls, finalMapGenerationKnown = session.MapGenerationCalls(p)
					final = &observed
					if link.clean.Load() && link.campaign != nil {
						a := link.campaign
						if a.presented.Load() != int64(a.target)+1 {
							return fmt.Errorf("campaign closed before DRAW of T%d", a.target)
						}
						if !a.started {
							if err := a.progress.begin(p, observed); err != nil {
								return err
							}
						}
						if err := a.progress.finish(observed); err != nil {
							return err
						}
					}
					if link.clean.Load() && saveOnExit != "" {
						var e error
						saved, e = owner.manual(saveOnExit)
						return e
					}
					return nil
				}
				finishLoading, e := session.BeginInterfaceLoading(p)
				if e != nil {
					return e
				}
				defer finishLoading()
				if *play {
					if envelope != nil {
						path, err := session.LoadBackground(p, r.MainMenuIndex())
						if err != nil {
							return err
						}
						if err = link.setLoadingArt(p, path); err != nil {
							return err
						}
					} else {
						stage := new(atomic.Uint32)
						request.OnInitProgress = func(p presentation.LoadingPhase) {
							stage.Store(uint32(p))
							playwatch.Simulation.Mark(playwatch.NewGame)
						}
						request.AfterSetup = func() error {
							path, rows, err := session.LoadingPresentation(p, r.MainMenuIndex(), fromMain && !r.NoIntroMovie() && catalog.ModName() == "")
							if err != nil {
								return err
							}
							if !fromMain {
								return link.setLoadingArt(p, path)
							}
							end, pop := catalog.SlideshowOptions()
							styles, err := r.ScreenTheme()
							if err != nil {
								return err
							}
							show, err := newLoadingShow(p, text, styles, rows, end, pop, stage)
							if err != nil {
								return err
							}
							if rows != nil {
								closeSlidesMusic, err = session.OpenLoadingMusic(p)
								if err != nil {
									return err
								}
							}
							return link.openLoadingArt(p, path, show)
						}
					}
				}
				playWorld := func() (err error) {
					playwatch.Simulation.Mark(playwatch.Idle)
					if *play {

						defer func() { err = errors.Join(err, link.stopWorldDrawing(p)) }()
					}
					finishLoading()
					camera, closeAmbience, e := session.BeginWorldAmbience(p)
					if e != nil {
						return e
					}
					link.ambience.Store(camera)
					defer func() { link.ambience.Store(nil); closeAmbience() }()
					directory, e := playReplayDirectory(*replays, *personal)
					if e != nil {
						return e
					}
					return session.WithReplayArchive(p, directory, func(id session.ReplayIdentity) error { return link.saveReplay(p, directory, id) }, func() error { return session.WithWindowLandscape(p, windowLoop) })
				}
				if envelope != nil {
					defer playwatch.Simulation.Enter(playwatch.Restore).Leave()
					enterLoaded := func(world session.ResumedGame) error {
						loaded = &world

						envelope.ReleaseSections()
						if terminalLoaded != nil {
							terminalLoaded.Entry = &worldTerminalEntry{LocalPlayer: world.Entry.ActivePlayer,
								Turn: world.Entry.Turn, Slice: world.Entry.Slice}
						}
						if *observeSignsPhysical {

							var e error
							loadedSignsPhysical, e = observeCommittedSignPhysical(p)
							if e != nil {
								return fmt.Errorf("observe physical Signs after cold resume: %w", e)
							}
						}
						return playWorld()
					}
					if load.restore != nil {
						owner.flags = load.flags
						return load.restore(r, p, enterLoaded)
					}
					state := &saveInitDisplay{MapScript: *mapName}
					return restoreThrough(r, p, catalog, envelope, restoreResume, state, enterLoaded)
				}
				defer playwatch.Simulation.Enter(playwatch.NewGame).Leave()
				enter := func(world *app.World) error {
					started, generator = world.Setup, world.Map
					generatedTerrain = copyGeneratedTerrainReport(world.Terrain)
					generatedTerrainWithElements = copyGeneratedTerrainReport(world.WithElements)
					owner.flags = world.Setup.Options
					if initialScene {
						if e := session.PrepareWorldGraphics(p); e != nil {
							return e
						}
					}
					if firstFrame {
						if err := link.initializePlotGraphics(p); err != nil {
							return err
						}
					}
					return playWorld()
				}
				if *scenario != "" {
					var pin *[32]byte
					if selected != nil {
						pin = &selected.row.SHA256
					}
					m, e := r.ReadSelectedScenario(*scenario, pin)
					if e != nil {
						return e
					}
					_, err := request.StartSelectedScenario(p, r, catalog, m, *scenarioSeat, enter)
					return err
				}
				_, err := request.Start(p, r, catalog, enter)
				return err
			})

			if detachPlotPublications != nil {
				detachPlotPublications()
			}
			if closeWorldRenderer != nil {
				closeWorldRenderer()
			}
			if detachGeometry != nil {
				err = errors.Join(err, detachGeometry())
			}
			close(link.plotCallbacksClosed)
			done <- err
			close(done)
		}()
		result, err = presentWorld(w, link, geometry, done, *play, sourceDisplayTypedADD, *hold, *capture, vp.Width, vp.Height)
		if fp != nil && err != nil {

			fp.PresentationError = err.Error()
		}
		return errors.Join(err, fp.save())
	}
	terminal := false
	finish := func(err error) error {
		if err != nil {
			if link.files.next != nil {
				link.files.next.file.Close()
			}
			return err
		}
		if t := link.transition(); t != nil {
			return t
		}
		terminal = true
		return nil
	}
	switch {
	case existing != nil:
		err = finish(present(existing))
	case interactive:
		player := mountedPlayer{loader: loader, catalog: catalog, crt: crtInput, profile: *profile, personal: *personal, directory: *saves, language: language.resolve(catalog), out: out, diagnostics: diagnostics}
		err = player.run(cfg, &directWorld{link: link, verified: envelope != nil, run: func(w *window.Window, a *menuApplication) error {
			resident = a
			return finish(present(w))
		}})
	default:
		err = finish(withPresentationScene(cfg, present))
	}

	if err != nil || !terminal {
		return err
	}
	result.Renderer = rendererIdentity
	result.MenuSave = link.files.saved
	result.QuickSave = link.quickSave
	result.Clock = link.clock
	result.Final = final

	if *play && result.FirstWaterDraw != nil && (!finalMapGenerationKnown ||
		result.FirstWaterDraw.MapGenerationCalls != finalMapGenerationCalls) {
		result.FirstWaterDraw = nil
	}
	if *play && result.LastWaterDraw != nil && (!finalMapGenerationKnown ||
		result.LastWaterDraw.MapGenerationCalls != finalMapGenerationCalls) {
		result.LastWaterDraw = nil
	}
	result.Setup, result.Generator = started, generator
	result.GeneratedTerrain, result.GeneratedTerrainWithElements = generatedTerrain, generatedTerrainWithElements
	result.Loaded = loaded
	result.LoadedSignsPhysical = loadedSignsPhysical
	result.Saved = saved
	result.Map = *mapName
	return json.NewEncoder(out).Encode(result)
}

func distinctSaveOnExit(source os.FileInfo, output string) error {
	if output == "" {
		return nil
	}
	existing, err := os.Stat(output)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil && os.SameFile(source, existing) {
		return errors.New("save-on-exit requires a destination distinct from the open source")
	}
	return err
}

func presentWorld(w *window.Window, link *worldLink, geometry *window.GeometryResidency, done <-chan error, play, sourceDisplayTypedADD bool, hold time.Duration, capture string, width, height int) (report worldReport, err error) {

	var detachLimitations func()
	defer func() {
		if detachLimitations != nil {
			detachLimitations()
		}
	}()
	report.FailurePolicy = w.FailurePolicy().String()
	var land *window.Land
	var backdrop window.WorldBackdrop
	var loading window.LoadingBackground
	var programs window.WorldPrograms
	extents := extentPresenter{exchange: link.extent}
	var minimaps mapRenderer
	var observed *worldObservation
	var tree *window.DialogTree
	var rendered *gfc.Frame

	var drawnScreens []string
	var screenDrawTarget uint64
	var flyout window.FlyoutView
	var captionFont *window.CaptionFont
	var forms popupObservation
	var tabs tabObservation
	var mappedMenu []window.FlyoutBounds
	var ground *window.GroundInput
	defer playwatch.Screen.Enter(playwatch.Loading).Leave()
	defer playwatch.Display.Enter(playwatch.FrameWait).Leave()
	if !play {
		playwatch.Screen.Mark(playwatch.World)
	}
	preparing := play
	inputGated := false
	var waitForPlayer *loadingArtRequest
	playButtonObserved := false
	var pendingRelease *loadingArtRequest
	var releaseTarget uint64
	var releaseWorld *worldObservation
	var startFirstUpdate bool
	var initialReleaseComplete bool
	var pendingLoading *loadingArtRequest
	var pendingLoadingArt *loadingArtRequest
	var loadingArtTarget uint64
	var drawnLoading *worldObservation
	var loadingTarget uint64
	var dialog *window.FileDialog
	var displayed *window.FilePrompt
	var observeFile bool

	defer func() {
		link.clean.Store(err == nil)
		close(link.stop)
		for done != nil {
			select {
			case next := <-done:
				err = errors.Join(err, next)
				done = nil
			case query := <-link.textWidths:
				query.answer(w)
			case request := <-link.geometry:
				link.answerGeometryDuringStop(request, geometry)
			case request := <-link.plotRetirements:
				link.answerPlotRetirement(request)
			}
		}

		if link.overlay != nil {
			report.Interface = link.overlay.report(rendered)
		}
		link.view.Publish(presentation.ViewState{})
		err = errors.Join(err, ground.Close(), loading.Close(), flyout.Close(), minimaps.close(), dialog.Close(), tree.Close(), backdrop.Close(), land.Close())
		if inputGated {
			err = errors.Join(err, w.SetInputEnabled(true))
		}
	}()
	if geometry == nil {
		return report, errors.New("WORLD presentation has no shared geometry owner")
	}
	if link.diagnostics != nil {
		var bindErr error
		detachLimitations, bindErr = w.BindPresentationLimitations(link.diagnostics.observeLimitation)
		if bindErr != nil {
			return report, bindErr
		}
	}
	pointTrace, e := newMapPointTrace()
	if e != nil {
		return report, e
	}
	if preparing {
		if err = w.SetInputEnabled(false); err != nil {
			return report, err
		}
		inputGated = true
		if err = programs.Open(w); err != nil {
			return report, err
		}
		defer programs.Close()
	}
	if !play && link.overlay != nil {
		if err = w.Listen(link); err != nil {
			return report, err
		}
	}
	if err = w.Clear(0, 0, 0); err != nil {
		return report, err
	}
	var bootstrapCamera func(*initialWorldCamera) (presentation.WorldFrame, error)
	answerGeometry := func(request geometryRequest) {
		stage := playwatch.Geometry
		if request.operation == sourceTextureGeometry {
			stage = playwatch.Textures
		}
		defer playwatch.Display.Enter(stage).Leave()
		if link.answerRendererRetirementBatch(request) {
			return
		}
		if request.operation == prepareWorldCamera {
			frame, e := bootstrapCamera(request.camera)
			request.reply <- geometryReply{frame: frame, err: e}
		} else if request.operation == captureWorldClient {
			pixels, err := w.Capture()
			request.reply <- geometryReply{pixels: pixels, err: err}
		} else if request.operation == focusWorldGraphicsRoot {
			var e error
			if ground == nil {
				e = errors.New("Interface C0 focus lost its actual graphics input root")
			} else {
				e = ground.Focus()
			}
			request.reply <- geometryReply{err: e}
		} else {
			request.answer(geometry)
		}
	}
	plotCallbackGeometry := func(request geometryRequest) {
		select {
		case <-link.stop:
			link.answerGeometryDuringStop(request, geometry)
		default:
			answerGeometry(request)
		}
	}
	plotSound := func(source terrain.PlotSoundRequest) error {
		return link.requestPlotSound(source, plotCallbackGeometry, func(query textWidthQuery) { query.answer(w) })
	}
	plotEffect := func(source terrain.PlotEffectRequest, observe terrain.PlotEffectObservation) error {
		return link.requestPlotEffect(source, observe, plotCallbackGeometry, func(query textWidthQuery) { query.answer(w) })
	}
	bootstrapCamera = func(input *initialWorldCamera) (presentation.WorldFrame, error) {
		if input != nil && input.complete {
			if land == nil || observed != nil {
				return presentation.WorldFrame{}, errors.New("cold Script completion lost its initial WORLD")
			}
			if e := land.CompletePhysicalMainCamera(input.incarnation, input.frame); e != nil {
				return presentation.WorldFrame{}, e
			}
			link.view.Publish(land.ScriptView(0))
			return input.frame, nil
		}
		if input == nil || input.incarnation == 0 || input.surface == nil || !input.frame.PhysicalMain || input.frame.Script.Known || land != nil || observed != nil {
			return presentation.WorldFrame{}, errors.New("initial camera reached outside its new WORLD continuation")
		}

		created, e := w.DrawLand(input.surface, width, height)
		if e != nil {
			return presentation.WorldFrame{}, e
		}
		land = created

		if sourceDisplayTypedADD {
			if e := land.SelectSourceDisplayMIXWithTypedADD(); e != nil {
				return presentation.WorldFrame{}, e
			}
		}
		land.SetParticleProcess(link.particleProcess.Load())
		land.SetPlotSoundReceiver(plotSound)
		land.SetPlotEffectReceiver(plotEffect)
		if e := land.UsePlotPublications(&link.plotPublications, input.incarnation, worldPlotPoseDomain); e != nil {
			return presentation.WorldFrame{}, e
		}
		if e := land.InstallPhysicalMainCamera(input.frame); e != nil {
			return presentation.WorldFrame{}, e
		}
		if e := land.UseCurrentUnitFrames(input.incarnation); e != nil {
			return presentation.WorldFrame{}, e
		}
		applied := land.Report().Frame
		if applied == nil {
			return presentation.WorldFrame{}, errors.New("initial WORLD has no applied physical camera")
		}

		land.PublishAudioListener(link.movieAudio.Load(), nil)
		link.view.Publish(land.ScriptView(float32(input.lens.PlotSize)))
		return *applied, nil
	}
	beginInput := func() error {

		if e := w.PollInput(); e != nil {
			return e
		}
		if link.overlay != nil {
			if e := w.Listen(link); e != nil {
				return e
			}
		}
		listener, e := w.ListenGround(func(e window.GroundEvent) {
			if e.Motion {
				link.pointerMotion(land, e)
				return
			}
			if flyout.Key(e) {
				return
			}
			if link.files.prompt.Load() == nil && !link.overlay.blocksInput(e.Key != "") {
				link.order(land, e)
			}
		})
		if e != nil {
			return e
		}
		ground = listener
		return nil
	}
	tickPeriod := menuFramePeriod
	tick := time.NewTicker(tickPeriod)
	defer tick.Stop()
	frameTick := tick.C

	immediate := make(chan time.Time)
	close(immediate)
	fp := link.profiler

	defer func() {
		if fp != nil && land != nil {
			if observeErr := land.ObserveWorldFlags(report.WorldFlags); observeErr != nil {
				fp.WorldFlagObservationError = observeErr.Error()
			}
			fp.LastWorldFlags = slices.Clone(report.WorldFlags)
		}
	}()
	timingEnabled := false
	defer func() {
		if timingEnabled {
			err = errors.Join(err, w.MeasureFrames(false))
		}
		fp.finish()
	}()
	var deadline <-chan time.Time
	var timer *time.Timer
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()
	previous := time.Now()
	var heldCtrl, heldShift bool
	var entityTimes presentation.CityEntityTimes
	var motion formation.TravelScene
	var engineClock presentation.EngineFrameClock
	var unitFrameIncarnation uint32
	var unitFrameOrdinal uint64
	var loggedUnitPartial bool
	var pendingScene *pendingSceneFrame
	var resident residentWorld
	poseWake := time.NewTimer(time.Second)
	defer w.SetWorldMotionSampling(false)
	poseWake.Stop()
	defer poseWake.Stop()

	var uncapped bool
	liveMap := func() bool {
		return !link.overlay.blocksWorld() && !rendered.RenderInterfaceOnly()
	}
	unlimited := func() bool { return uncapped && liveMap() }

	applyPacing := func() error {
		limit, err := link.pacing.apply(w, link.engine.Load())
		if err != nil {
			return err
		}
		uncapped = limit == 0
		w.SetWorldMotionSampling(play && uncapped)
		if fp != nil {
			fp.Uncapped = uncapped
		}
		if next := framePeriod(limit, liveMap()); next != tickPeriod {
			tickPeriod = next
			tick.Reset(next)
		}
		return nil
	}
	if err := applyPacing(); err != nil {
		return report, err
	}
	poseTick := func() <-chan time.Time {
		return resident.nextTick(poseWake, tick.C, land, play && unlimited())
	}
	var scroll worldDisplayScroll
	var residentClosed bool
	var residentErr error
	var sceneSample, drawSample *frameSample
	var sceneMark time.Time
	var continueSceneFrame func() (bool, error)
	var completedFrameStart uint32
	var structures window.CityStructures
	inputReady := false
	type pointerTarget struct {
		turn    int
		screen  int32
		name    string
		focused bool
	}
	var reportedTarget pointerTarget
	var reportedIndicator string
	logIndicators := func(l *window.Land) error {
		raw, err := json.Marshal(l.IndicatorDraws())
		if err != nil {
			return err
		}
		fmt.Fprintln(os.Stderr, "Applied plot indicators", string(raw))
		return nil
	}
	syncUnitJournal := func(v *worldObservation, receiver *window.Land) error {
		surface := receiver.Report()
		var wrap [2]int
		if surface.WrapX {
			wrap[0] = surface.Width
		}
		if surface.WrapY {
			wrap[1] = surface.Height
		}
		fog := v.surface.Fog()
		var observe func(formation.UnitJournalObservation)
		if fp != nil && fp.UnitJournal && fp.stop.IsZero() {
			observe = func(event formation.UnitJournalObservation) {
				fp.recordUnitJournal(v.unitIncarnation, v.revision, v.turn, event)
			}
		}
		return motion.SyncObserved(&link.unitPresentation, v.unitMark, v.sight, wrap, func(plot [2]int) bool { state, ok := fog.AtPlot(plot[0], plot[1]); return ok && state == 2 }, observe)
	}
	firstWaterDrawObserved := false
	resetWaterDrawReports := func(v *worldObservation) {
		if v != nil && (observed == nil || v.projectedWater() != observed.projectedWater() || v.unitIncarnation != observed.unitIncarnation ||
			v.mapGenerationCalls != observed.mapGenerationCalls || v.mapGenerationKnown != observed.mapGenerationKnown) {
			report.FirstWaterDraw, report.LastWaterDraw = nil, nil
			firstWaterDrawObserved = false
		}
	}

	var idleUnitRows []window.UnitFigureReport
	var idleFlags []window.WorldFlagReport
	var selectCurrentDraw func(bool) error
	applyWorld := func(v *worldObservation) error {
		if v == nil || v == observed {
			return nil
		}

		resetWaterDrawReports(v)
		if err := selectCurrentDraw(v.projectedWater()); err != nil {
			return err
		}
		if observed != nil && land != nil && v.sceneRevision == observed.sceneRevision && v.unitIncarnation == observed.unitIncarnation {
			if err := land.DrawCameraOverlays(v.lens.Overlays, v.renderMask); err != nil {
				return err
			}
			if err := land.ApplyMapLayers(v.surface); err != nil {
				return err
			}
			if err := land.DrawCulture(v.surface, v.renderMask); err != nil {
				return err
			}
			if err := land.DrawRoute(v.path, v.renderMask, width, height); err != nil {
				return err
			}
			if err := land.DrawIndicators(v.indicators, v.renderMask, width, height); err != nil {
				return err
			}
			if play && hold > 0 && v.indicators != observed.indicators {
				if err := logIndicators(land); err != nil {
					return err
				}
			}
			if play && hold > 0 && v.surface.GridMode() != observed.surface.GridMode() {
				fmt.Fprintln(os.Stderr, "Applied terrain grid", land.Report().Grid)
			}
			if err := syncUnitJournal(v, land); err != nil {
				return err
			}
			observed = v
			report.Revision, report.GlobeTexture, report.Scene = v.revision, v.globeTexture, land.Report()
			return nil
		}
		next, e := w.UpdateLand(land, v.surface, width, height)
		if e != nil {
			return e
		}

		if next != land && sourceDisplayTypedADD {
			if e := next.SelectSourceDisplayMIXWithTypedADD(); e != nil {
				return errors.Join(e, next.Close())
			}
		}
		next.SetParticleProcess(link.particleProcess.Load())
		if err := next.UseCurrentUnitFrames(v.unitIncarnation); err != nil {
			return errors.Join(err, next.Close())
		}
		if err := next.UsePlotPublications(&link.plotPublications, v.unitIncarnation, worldPlotPoseDomain); err != nil {
			return errors.Join(err, next.Close())
		}
		if err := syncUnitJournal(v, next); err != nil {
			return errors.Join(err, next.Close())
		}
		if e := next.BeginFigures(land); e != nil {
			return errors.Join(e, next.Close())
		}
		var cursor *window.GroundModel
		if v.effect != nil && !v.surface.MapDisplay().BareMap {
			for _, u := range v.units {
				if !u.SelectionHead || u.SelectionBusy || u.CitySelection {
					continue
				}
				layer := uint16(2)
				if !u.CanMove {
					layer = 4
				} else if u.HasMoved {
					layer = 3
				}
				cursor = &window.GroundModel{
					KFM: v.effect.KFM, Scale: v.effect.Scale, PlotSize: v.effect.PlotSize,
					X: u.X, Y: u.Y, XY: u.SelectionXY, Layer: layer,
					Class: v.surface.SelectionClass(u.BelowWaterCursor),
				}
				break
			}
		}
		if e := next.SetGroundSelection(cursor, v.renderMask.Shows(presentation.RenderWorld|presentation.RenderSelectionCursor)); e != nil {
			return errors.Join(e, next.Close())
		}
		if e := next.DrawCulture(v.surface, v.renderMask); e != nil {
			return errors.Join(e, next.Close())
		}
		if e := entityTimes.Sync(&link.cityTimes, v.cityTimeMark); e != nil {
			return errors.Join(e, next.Close())
		}
		if e := next.PrepareCityLayouts(&structures, v.cities, &entityTimes, link.particleProcess.Load().Random()); e != nil {
			return errors.Join(e, next.Close())
		}
		if e := next.DrawTileArt(v.surface, width, height, v.renderMask); e != nil {
			return errors.Join(e, next.Close())
		}
		link.plotRegions.PostBatch(next.PlotRegions())
		figures := idleUnitRows
		idleUnitRows = nil
		for _, u := range v.units {
			if u.Body == nil {
				continue
			}
			if current := u.Body.Current; current != nil {
				rows, err := next.AppendCurrentUnit(figures, current, width, height)
				if err != nil {
					return errors.Join(err, next.Close())
				}
				figures = rows
				continue
			}
			if !u.ShowBody {
				continue
			}
			for n, member := range u.Body.VisibleMembers() {
				if member.MeshGroup < 0 || member.MeshGroup >= len(u.Figures) {
					return errors.Join(errors.New("source formation references missing mesh group"), next.Close())
				}
				art := u.Figures[member.MeshGroup]
				row, e := next.DrawFigure(window.UnitFigure{Generation: u.Body.Generation, Serial: u.Body.Serial, Member: n, Point: member.Point, Yaw: member.Yaw, Scale: art.Scale, PlotSize: u.Body.PlotSize, NIF: art.NIF, KFM: art.KFM, Color: u.TeamColor, PrimaryColor: u.PrimaryColor, MoveSequences: u.Body.MoveSequences, Sequence: u.Body.InitialSequence}, width, height)
				if e != nil {
					return errors.Join(e, next.Close())
				}
				figures = append(figures, row)
			}
		}
		flags := idleFlags
		idleFlags = nil
		for _, flag := range v.flags {
			if !flag.Visible || !v.renderMask.Shows(presentation.RenderWorld|presentation.RenderUnitFlag) {
				continue
			}
			drawn, e := next.KeepCurrentWorldFlag(flag, width, height)
			if e != nil {
				return errors.Join(e, next.Close())
			}
			flags = append(flags, drawn)
		}
		var citySource []presentation.WorldCity
		if v.renderMask.Shows(presentation.RenderWorld | presentation.RenderCityBillboard) {
			for _, city := range v.cities {
				if city.ShowBillboard {
					citySource = append(citySource, city)
				}
			}
		}
		if e := next.SetCityFX(v.cities, width, height, v.renderMask, &entityTimes, link.particleProcess.Load()); e != nil {
			return errors.Join(e, next.Close())
		}
		results, e := next.SetCityStructures(&structures, v.cities, v.renderMask, &entityTimes)
		if e != nil {
			return errors.Join(e, next.Close())
		}
		for _, result := range results {
			link.cityLayouts.Post(result)
		}
		if e := next.DrawRoute(v.path, v.renderMask, width, height); e != nil {
			return errors.Join(e, next.Close())
		}
		if e := next.DrawIndicators(v.indicators, v.renderMask, width, height); e != nil {
			return errors.Join(e, next.Close())
		}
		cityBars, e := next.DrawWorldCities(citySource, width, height, &entityTimes)
		if e != nil {
			return errors.Join(e, next.Close())
		}
		if e := next.EndFigures(); e != nil {
			return errors.Join(e, next.Close())
		}
		if land != nil {
			if e = next.RetainCamera(land); e != nil {
				return errors.Join(e, next.Close())
			}
			if land != next {
				if e = land.Close(); e != nil {
					return errors.Join(e, next.Close())
				}
			}
		}
		if land == nil || land != next || observed == nil || observed.lens != v.lens || observed.cameraMap != v.cameraMap {
			if e := next.ConfigureZoom(v.lens, v.cameraMap); e != nil {
				return errors.Join(e, next.Close())
			}
		}
		if e := next.DrawCameraOverlays(v.lens.Overlays, v.renderMask); e != nil {
			return errors.Join(e, next.Close())
		}

		if v.camera != nil && (observed == nil || observed.camera != v.camera) {
			for _, c := range v.camera.Pending {
				if c == nil || c.City != nil {
					return errors.Join(errors.New("camera publication contains a non-source request"), next.Close())
				}
				var goal *window.WorldCameraTarget
				if c.Active {
					goal = &window.WorldCameraTarget{LookType: c.LookType, LookTypeKnown: c.LookTypeKnown, Battle: c.BattleDirection != nil, Zoom: c.BattleZoom, Point: c.Point, PlotSize: c.PlotSize, MaxTravel: c.MaxTravel}
					if c.BattleZoom != nil {
						if c.BattleDirection == nil {
							return errors.Join(errors.New("camera battle zoom lacks its source direction"), next.Close())
						}
						goal.Direction = *c.BattleDirection
						goal.Point[2] = c.BattleZoom.TargetHeight
					}
				}
				completed, e := next.ApplyCameraRequest(c.Incarnation, c.SourceSerial, goal)
				if e != nil {
					return errors.Join(e, next.Close())
				}
				if completed && play && hold > 0 && (c.BattleDirection != nil || c.ReleaseLocked) {
					raw, e := json.Marshal(c)
					if e != nil {
						return errors.Join(e, next.Close())
					}
					fmt.Fprintln(os.Stderr, "Applied SDK combat camera", string(raw))
				}
			}
		}
		if e = backdrop.Apply(next, v.unitIncarnation, rendered.RenderInterfaceOnly(), v.backdrop); e != nil {
			return errors.Join(e, next.Close())
		}

		link.view.Publish(next.ScriptView(float32(v.lens.PlotSize)))
		if v.lastFlyout != nil && (observed == nil || observed.lastFlyout != v.lastFlyout) {
			raw, err := json.Marshal(v.lastFlyout)
			if err != nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "Applied plot flyout", string(raw))
		}
		if play && hold > 0 {
			if (observed == nil && v.indicators != nil) || (observed != nil && observed.indicators != v.indicators) {
				if err := logIndicators(next); err != nil {
					return err
				}
			}
			if observed == nil || observed.surface.GridMode() != v.surface.GridMode() {
				fmt.Fprintln(os.Stderr, "Applied terrain grid", next.Report().Grid)
			}
			if v.localTurn && (observed == nil || !observed.localTurn || observed.turn != v.turn) {
				fmt.Fprintln(os.Stderr, "Mapped local turn", v.turn)
			}
			if v.last != nil && (observed == nil || observed.last != v.last) {
				fmt.Fprintln(os.Stderr, "Mapped unit move", v.last.Result.After.X, v.last.Result.After.Y)
			}
		}
		next.SetPlotSoundReceiver(plotSound)
		next.SetPlotEffectReceiver(plotEffect)
		land, observed = next, v
		clear(report.UnitFigures)
		idleUnitRows = report.UnitFigures[:0]
		clear(report.WorldFlags)
		idleFlags = report.WorldFlags[:0]
		report = worldReport{FirstWaterDraw: report.FirstWaterDraw, LastWaterDraw: report.LastWaterDraw, FailurePolicy: report.FailurePolicy, DiagnosticsJournal: report.DiagnosticsJournal, UnitFrame: report.UnitFrame, UnitFramePartial: report.UnitFramePartial, RenderMask: v.renderMask, Cursor: report.Cursor, GlobeTexture: v.globeTexture, CityBars: cityBars, WorldFlags: flags, CaptionFont: captionFont, InterfacePath: v.path, TileSHA256: v.surface.TileSHA256(), Revision: v.revision, Commands: v.commands, LocalTurn: v.localTurn, Units: v.units, Clock: v.clock, GroundSelection: land.GroundSelectionReport(), UnitFigures: figures, UnitNative: report.UnitNative, LastPlotNative: report.LastPlotNative, LastMove: v.last, LastKeyAction: v.lastAction, LastFlyout: v.lastFlyout, CameraTarget: v.camera, PointerEvents: v.pointerEvents, MouseReports: v.mouseReports, MouseVetoes: v.mouseVetoes, LastPointer: v.lastPointer, KeyEvents: v.keyEvents, Scene: land.Report()}
		if m, ok := v.surface.WaterSource(); ok && m.Plan.Capability != "" {
			plan := m.Plan
			report.WaterPlan = &plan
		}
		return nil
	}
	refresh := func() error { return applyWorld(link.latest.Load()) }
	defer w.SetMovieAudio(nil)
	bindCaptionFont := func() error {
		if face := link.font.Load(); face != nil && captionFont == nil {
			info, err := w.UseGameCaptionFont(*face, link.gameFonts.Load())
			if err != nil {
				return err
			}
			captionFont = &info
			report.CaptionFont = captionFont
		}
		return nil
	}
	var hudObservation window.SceneObservation
	overlayFrame := func(measure *frameSample) error {
		w.SetMovieAudio(link.movieAudio.Load())
		if err := bindCaptionFont(); err != nil {
			return err
		}
		prompt := link.files.prompt.Load()
		report.FilePrompt = prompt
		if prompt != displayed {
			if e := dialog.Close(); e != nil {
				return e
			}
			dialog = nil
			displayed = prompt
			observeFile = hold > 0 && prompt != nil && prompt.Message == ""
			if prompt != nil {
				var e error
				replied := false
				dialog, e = w.OpenFileDialog(*prompt, func(path string) {
					if !replied {
						link.files.replies.Post(fileReply{prompt, path})
						replied = true
						if worldLoadTraceEnabled && prompt.Mode == gfc.WorldLoad {
							observeWorldLoad("Window", "reply-post-return", map[string]any{
								"Path": path, "Mode": prompt.Mode, "Save": prompt.Save, "Message": prompt.Message,
							})
						}
					}
				})
				if e != nil {
					return e
				}
				if hold > 0 {
					fmt.Fprintln(os.Stderr, "Application file dialog ready")
					if prompt.Message != "" {
						fmt.Fprintf(os.Stderr, "Application file message %q\n", prompt.Message)
					}
				}
			} else if ground != nil && !link.overlay.blocksWorld() {
				if hold > 0 {
					fmt.Fprintln(os.Stderr, "Application file dialog closed")
				}
				if e := ground.Focus(); e != nil {
					return e
				}
			}
		}
		if err := dialog.Poll(); err != nil {
			return err
		}
		if observeFile {
			done, e := reportFileControls(dialog)
			if e != nil {
				return e
			}
			observeFile = !done
		}
		if link.overlay == nil {
			return nil
		}
		frame := link.overlay.controls.Snapshot()
		if frame.PrivateTargetsRetired() {
			return nil
		}

		var notice string
		var status window.HUDStatus
		if !preparing {
			if text := link.overlay.messageText.Load(); text != nil {
				notice = *text
			}
			if v := link.overlay.status.Load(); v != nil {
				status = *v
			}
		}
		if frame != rendered {
			previous := rendered
			var e error
			prior := tree
			var started time.Time
			if measure != nil {
				started = time.Now()
			}
			tree, e = w.Draw(frame, tree)
			if e != nil {
				return e
			}
			if measure != nil {
				measure.HUDDrawNS = time.Since(started).Nanoseconds()
				switch {
				case tree == nil && prior == nil:
					measure.HUDTree = "empty"
				case tree == nil:
					measure.HUDTree = "detached"
				case tree == prior:
					measure.HUDTree = "retained"
				case prior == nil:
					measure.HUDTree = "attached"
				default:
					measure.HUDTree = "replaced"
					measure.HUDReplacement = tree.ReplacementReason()
					measure.HUDRetainedActors = tree.RetainedActors()
					measure.HUDRetainedPortraitViews = tree.RetainedPortraitViews()
				}
			}
			if land != nil && observed != nil {
				if err := backdrop.Apply(land, observed.unitIncarnation, frame.RenderInterfaceOnly(), observed.backdrop); err != nil {
					return err
				}
			}
			rendered = frame
			if hold > 0 && frame != nil {
				announced := false
				for _, form := range frame.Forms() {
					for _, control := range form.Content {
						if control.Kind == "Edit" {
							announced = true
							break
						}
					}
					if announced {
						break
					}
				}
				if announced {
					fmt.Fprintln(os.Stderr, "Editable popup ready")
				}
			}
			if prompt == nil && previous.BlocksWorldInput() && !frame.BlocksWorldInput() && ground != nil {
				if e = ground.Focus(); e != nil {
					return e
				}
				if hold > 0 {
					fmt.Fprintln(os.Stderr, "Ground input restored")
				}
			}
		}
		if tree != nil {
			if err := tree.ShowHUDStatus(status, width, height); err != nil {
				return err
			}
			if err := tree.ShowHUDMessages(notice, link.hudHelp.Load(), width); err != nil {
				return err
			}
			v, e := hudObservation.Observe(tree)
			if e != nil {
				return e
			}
			report.Overlay = &v
		} else {
			report.Overlay = nil
		}
		report.Interface = link.overlay.report(rendered)
		return nil
	}
	preparePlotDraw := func() error {
		if land == nil || observed == nil {
			return nil
		}
		if err := link.requirePlotConstructionComplete(); err != nil {
			return err
		}
		return land.PrepareCurrentPlotDraw()
	}
	var textureDraw sourceTextureDraw
	var uploading *window.UnitUpload
	checkUnitBodies := func(p *presentation.UnitFramePublication) error {
		for _, body := range p.Bodies {
			if body == nil {
				return errors.New("nil CURRENT Unit body in completed FIFO")
			}
			if err := motion.CheckCurrentBody(body.Serial, body.Generation, len(body.Members)); err != nil {
				return err
			}
		}
		return nil
	}
	prepareCurrentDraw := func() (bool, error) {
		if textureDraw.failure != nil {
			return false, textureDraw.failure
		}
		if textureDraw.completion != nil {
			return false, textureDraw.fail(errors.New("previous WORLD draw still awaits its Step suffix"))
		}
		textureDraw = sourceTextureDraw{}
		draw, ready, err := link.sourceTextureDrawReady(observed)
		if err != nil || !ready {
			return false, err
		}
		if draw.tail != nil {
			if ready, err := land.CanApplyCurrentUnitFrame(draw.tail.value); err != nil || !ready {
				return false, err
			}
		}
		if err := preparePlotDraw(); err != nil {
			return false, err
		}

		if err := programs.Prepare(); err != nil {
			return false, err
		}
		textureDraw = draw
		return true, nil
	}
	finishCurrentDraw := func(closed bool, stepErr error) error {
		previous := resident
		resident = residentWorld{}
		completed, err := textureDraw.afterStep(land, observed, closed, stepErr)
		if err != nil || completed == nil {
			return err
		}
		if completed.ready == nil {

			if err := textureDraw.retirePending(link); err != nil {
				return err
			}
			textureDraw = sourceTextureDraw{}
			return nil
		}
		rows := completed.rows
		legacy := make(map[uint64]bool)
		for _, unit := range completed.world.units {
			if unit.Body != nil && unit.Body.Current == nil {
				legacy[unit.Body.Serial] = true
			}
		}
		for _, row := range report.UnitFigures {
			if legacy[row.Serial] {
				rows = append(rows, row)
			}
		}
		scene := completed.owner.Report()
		view := completed.owner.ScriptView(completed.frame.PlotSize)
		if completed.capture {

			if err := backdrop.CompleteCapture(completed.owner, completed.frame); err != nil {
				return textureDraw.fail(err)
			}
			completed.captureComplete = true
		}
		if err := textureDraw.retirePending(link); err != nil {

			return err
		}

		idleUnitRows = report.UnitFigures[:0]
		clear(report.UnitFigures)
		report.UnitFigures, report.UnitFrame = rows, completed.frame.Ordinal
		report.UnitFramePartial = append(report.UnitFramePartial[:0], completed.publication.Partial...)
		report.Scene = scene
		if silvestris.GPU() {
			previous.accept(completed, time.Now())
			resident = previous
			if scroll.matches(&resident) {
				resident.panWindow = min(scroll.previous, scroll.interval)
			}
		}
		link.view.Publish(view)
		if completed.projected {
			first := completed.waterEnd == window.WaterEndSampled && !firstWaterDrawObserved
			if completed.waterEnd == window.WaterEndSampled {

				firstWaterDrawObserved = true
			}

			report.LastWaterDraw = nil
			if after, observeErr := w.DrawProgress(); observeErr == nil {
				report.LastWaterDraw = observeCompletedWorldWaterDraw(completed, after, report.WaterPlan, scene)
			}
			if first {
				report.FirstWaterDraw = report.LastWaterDraw
				if report.FirstWaterDraw != nil && hold > 0 {
					fmt.Fprintln(os.Stderr, "First WORLD water DRAW completed")
				}
			}
		}
		textureDraw = sourceTextureDraw{}
		return nil
	}
	applyCurrentDraw := func(progress window.DrawProgress) error {
		if err := pendingScene.checkDraw(); err != nil {
			return err
		}
		if link.rendererDrawingStopped {
			return errors.New("WORLD DRAW after its terminal boundary")
		}
		if land == nil && observed.projectedWater() {
			return errors.New("projected water DRAW lacks its WORLD Land")
		}
		if land == nil || observed == nil {
			return nil
		}

		var drawMark time.Time
		if drawSample != nil {
			drawMark = time.Now()
		}
		var plotErr error
		if uploading == nil {
			plotErr = land.ApplyCurrentPlotDraw()
		}
		if drawSample != nil {
			drawSample.DrawPlotNS += time.Since(drawMark).Nanoseconds()
		}
		report.Scene = land.Report()
		if plotErr != nil {
			return plotErr
		}
		ready := link.unitCurrentTail.Load()
		if textureDraw.pending != nil || textureDraw.tail != nil {
			ready = textureDraw.tail
		}
		if err := observed.checkProjectedWater(ready); err != nil {
			return err
		}
		if textureDraw.pending != nil && ready == nil {

			textureDraw.completion = &sourceTextureDrawCompletion{
				owner: land, world: observed, pending: textureDraw.pending, progress: progress,
			}
			return nil
		}
		if ready == nil || ready.world == nil || ready.value == nil ||
			ready.world.unitIncarnation != observed.unitIncarnation {
			return nil
		}
		if ready.mark != observed.unitMark {
			if ready.mark < observed.unitMark {

				backdrop.DiscardCapture(land, ready.value.Frame)
			}
			return nil
		}
		if err := checkUnitBodies(ready.value); err != nil {
			return err
		}
		captureUnitDraw := fp != nil && fp.stop.IsZero()
		observeUnitDraw := captureUnitDraw || link.diagnostics != nil
		if drawSample != nil {
			drawMark = time.Now()
		}
		idle := idleUnitRows
		idleUnitRows = nil
		var rows []window.UnitFigureReport
		var applied bool
		var err error
		if uploading != nil {
			rows, applied, err = uploading.Commit(land, ready.value)
		} else {
			rows, applied, err = land.ApplyCurrentUnitFrameInto(idle, ready.value, observeUnitDraw, captureUnitDraw && fp.UnitPalettes)
		}
		if drawSample != nil {
			drawSample.DrawUnitNS += time.Since(drawMark).Nanoseconds()
		}

		if !loggedUnitPartial {
			partial := ready.value.Partial
			if len(partial) == 0 {
				for i := range rows {
					if len(rows[i].Partial) > 0 {
						partial = rows[i].Partial
						break
					}
				}
			}
			if len(partial) > 0 {
				fmt.Fprintf(os.Stderr, "First partial unit frame %d: %s\n", ready.value.Frame.Ordinal, partial[0])
				loggedUnitPartial = true
			}
		}
		if observeUnitDraw {

			work := w.UnitDrawSnapshot()
			if captureUnitDraw {
				fp.recordUnitDraw(work)
				if err == nil && applied && fp.UnitPalettes {
					fp.recordUnitGeometryBodies(ready.value, observed.units, work.LastAttempt)
				}
			}
			if journalErr := link.diagnostics.draw(work.LastAttempt, ready.value.Frame, ready.world, err); journalErr != nil {
				err = errors.Join(err, journalErr)
			}
		}
		if err != nil || !applied {
			if err == nil {

				backdrop.DiscardCapture(land, ready.value.Frame)
				if observed.projectedWater() {
					return errors.New("projected water DRAW lost its applied Unit frame")
				}
			}
			return err
		}

		var frozen *window.WorldBackdrop
		if observed.projectedWater() && ready.value.Frame.RenderInterfaceOnly && !ready.value.Frame.CaptureWorld {
			if !rendered.RenderInterfaceOnly() {
				return errors.New("interface-only Water frame lost its matching interface")
			}
			if err := backdrop.RequireInterfaceOnlyWater(land, ready.value); err != nil {
				return err
			}
			frozen = &backdrop
		} else if ready.value.Water != nil {
			if drawSample != nil {
				drawMark = time.Now()
			}
			var accepted bool
			var e error
			if uploading != nil {
				accepted, e = uploading.ApplyWater(land, ready.value)
			} else {
				accepted, e = land.ApplyCurrentWaterUV(ready.value)
			}
			if e != nil {
				return e
			} else if !accepted {
				return errors.New("Water rejected the applied WORLD publication")
			}
			if drawSample != nil {
				drawSample.DrawWaterNS += time.Since(drawMark).Nanoseconds()
			}
		}

		var panOrigin [2]float64
		var panAt time.Time
		interpolated := resident.blend.shown != ([2]float64{})
		blocked := link.overlay.blocksWorld()
		releasing := blocked && !interpolated && resident.owner == land && resident.panDirection != ([2]float64{})
		if (resident.panDirection != ([2]float64{}) || interpolated) && resident.world != nil && observed != nil &&
			(!interpolated || resident.owner == land && link.cameraAllowed.Load()) &&
			resident.world.cameraMap == observed.cameraMap &&
			link.flyout.Load() == nil && link.files.prompt.Load() == nil && (!blocked || releasing) {
			view := land.Report()
			panAt = time.Now()
			if resident.blend.continuous {
				resident.blend.advance(panAt.Sub(resident.accepted)+resident.drawRemainder, resident.blend.span)
			}
			delta, sampled := scroll.clock.offset(ready.value.Frame)
			sampled = sampled && !blocked && scroll.clock.land == land
			var carried [2]float64
			if !sampled {
				delta = resident.carry(ready.value.Frame)
				if releasing {
					delta = releasePan(delta, panAt.Sub(resident.last))
				} else if delta != ([2]float64{}) && resident.owner == land && link.cameraAllowed.Load() {
					carried = delta
					delta = resident.arrivalPan(ready.value.Frame, delta, panAt.Sub(resident.last), scroll.basis.Desired)
				}
			}
			if delta != ([2]float64{}) && view.Player == resident.panPlayer && view.Team == resident.panTeam {
				var applied bool
				var e error
				if sampled {
					applied, e = land.PanSampledView(ready.value.Frame, delta, nil)
				} else {
					applied, e = land.PanResidentView(ready.value.Frame, delta)
					if !applied && e == nil && carried != ([2]float64{}) && carried != delta {

						delta = carried
						applied, e = land.PanResidentView(ready.value.Frame, delta)
					}
				}
				if e != nil {
					return e
				} else if applied {
					panOrigin = delta
					if drawSample != nil {
						drawSample.CarriedPanX, drawSample.CarriedPanY = delta[0], delta[1]
					}
				}
			}
		}
		textureDraw.tail = ready
		completed := &sourceTextureDrawCompletion{
			owner: land, world: observed, pending: textureDraw.pending, ready: ready,
			publication: ready.value, frame: ready.value.Frame, progress: progress, panOrigin: panOrigin, panAt: panAt,
			staged: uploading != nil, releasingPan: releasing && panOrigin != ([2]float64{}),
			rows: rows, projected: observed.projectedWater() && frozen == nil, frozen: frozen,
		}
		if play && uncapped && silvestris.GPU() && resident.owner == land && resident.world == observed &&
			(panOrigin == ([2]float64{}) || resident.zoom.Panning()) && link.cameraAllowed.Load() && link.flyout.Load() == nil &&
			link.files.prompt.Load() == nil && !link.overlay.blocksWorld() && frozen == nil {
			now := time.Now()
			completed.zoom, err = land.StartZoomOut(resident.frame, completed.frame, resident.zoom, now, now.Sub(resident.accepted))
			if err != nil {
				return textureDraw.fail(err)
			}
		}
		if drawSample != nil {
			drawSample.displayCameraSample = sampleDisplayCamera(land)
		}
		textureDraw.completion = completed

		completed.capture, err = backdrop.ArmCapture(land, completed.frame)
		if err != nil {
			return textureDraw.fail(err)
		}
		return nil
	}

	var hudTrace hudDrawTrace
	defer hudTrace.reportUnknown()
	beforeCurrent := func(draw window.DrawProgress) error {
		if textureDraw.failure != nil {
			return textureDraw.failure
		}
		if textureDraw.completion != nil {
			return textureDraw.fail(errors.New("previous WORLD draw still awaits its accepted Step"))
		}
		if err := applyCurrentDraw(draw); err != nil {
			return textureDraw.fail(err)
		}
		if land != nil {
			if err := land.ApplyCloudFog(link.cloudFog.Load()); err != nil {
				return textureDraw.fail(err)
			}
		}
		if play && (hold > 0 || link.campaign != nil) && !preparing && observed != nil && tree.MountsFrame(rendered) {
			if hold > 0 {
				hudTrace.begin(draw, rendered, observed.turn, observed.localTurn, observed.revision)
			}
			if link.campaign != nil && land != nil && !rendered.RenderInterfaceOnly() {
				link.campaign.beforeDraw(observed.turn, draw, rendered)
			}
		}
		return nil
	}
	enteredCurrent := func(draw window.DrawProgress) error {
		return textureDraw.enterWater(land, observed, draw)
	}
	checkCurrent := func(draw window.DrawProgress) error {
		return textureDraw.checkWater(land, observed, draw)
	}
	var detachCurrentDraw func() error
	var usingProjected bool
	selectCurrentDraw = func(projected bool) error {
		if detachCurrentDraw != nil {
			if usingProjected == projected {
				return nil
			}
			if textureDraw.completion != nil || textureDraw.failure != nil {
				return textureDraw.fail(errors.New("cannot switch an unfinished WORLD draw"))
			}
			if e := detachCurrentDraw(); e != nil {
				return e
			}
			detachCurrentDraw = nil
		}
		var e error
		if projected {
			detachCurrentDraw, e = w.BeforeSourceDrawWithEndCheck(beforeCurrent, enteredCurrent, checkCurrent)
		} else {
			detachCurrentDraw, e = w.BeforeDraw(beforeCurrent)
		}
		if e == nil {
			usingProjected = projected
		}
		return e
	}
	if e := selectCurrentDraw(false); e != nil {
		return report, e
	}
	defer func() {
		if detachCurrentDraw != nil {
			err = errors.Join(err, detachCurrentDraw())
		}
	}()
	resumeScene := func() (bool, error) {
		if pendingScene == nil {
			return true, nil
		}
		if link.rendererDrawingBlocked() {
			return false, nil
		}
		pending := pendingScene
		var interval time.Duration
		completed, e := pending.resumeWorld(link, observed, applyWorld, func(tail *unitCurrentCommit) error {
			now := time.Now()
			if resident.owner == land && !resident.accepted.IsZero() && resident.frame.Ordinal+1 == pending.frame.Ordinal {
				interval = now.Sub(resident.accepted)
			}
			if sceneSample != nil {
				sceneSample.ScenePublicationNS = now.Sub(sceneMark).Nanoseconds()
				sceneMark = now
			}
			if land == nil || observed == nil || observed.unitIncarnation != pending.frame.Incarnation {
				return errors.New("completed Engine frame lost its Window receiver")
			}
			if link.rendererDrawingBlocked() {
				return errors.New("Engine frame continuation reached a retired renderer")
			}
			if tail.value.Frame.Camera.PhysicalMain {
				if e := land.ApplyPhysicalMainCamera(tail.value); e != nil {
					return e
				}
			}
			frameDelta := pending.frame.Delta
			if e := land.AdvanceGroundSelection(frameDelta, pending.focused); e != nil {
				return e
			}
			report.GroundSelection = land.GroundSelectionReport()
			plotDelta := tail.value.Frame.Delta
			land.SetPlotTime(time.Duration(link.presentationNS.Add(int64(float64(plotDelta) * float64(time.Second)))).Seconds())
			if e := motion.Advance(float64(frameDelta), land.PlaceMovingFigure); e != nil {
				return e
			}
			if e := land.AdvanceWalls(frameDelta); e != nil {
				return e
			}
			if e := entityTimes.AdvanceFrame(frameDelta); e != nil {
				return e
			}
			if e := land.AdvanceCityFX(&entityTimes); e != nil {
				return e
			}
			land.SetCityEntityTime(&entityTimes)
			return land.Animate(float64(plotDelta))
		})
		if completed && e == nil {
			if sceneSample != nil {
				sceneSample.SceneFinishNS = time.Since(sceneMark).Nanoseconds()
				sceneSample = nil
			}
			scroll.complete(land, pending, interval)
			pendingScene = nil
		}
		return completed, e
	}
	advanceScene := func(now time.Time, focused bool, sample *frameSample) (bool, error) {
		if link.rendererDrawingBlocked() {
			return false, nil
		}
		if pendingScene != nil {
			return false, errors.New("new Engine frame before its Window continuation")
		}

		if preparing && pendingLoading == nil && observed.projectedWater() && link.unitCurrentTail.Load() == nil {
			return false, nil
		}

		if !link.unitFrameReceiverLive.Load() {
			return true, nil
		}
		if preparing && observed == nil {
			return true, nil
		}
		if land == nil || backdrop.WaitingCapture(land) {
			return true, nil
		}
		admit, e := link.admitUnitFrame(observed, unitFrameIncarnation, unitFrameOrdinal)
		if e != nil {
			return false, e
		}
		if !admit {
			return false, errors.New("uncompleted Engine frame lost its Window continuation")
		}
		if extra := link.cityTimeTail.Load(); extra != nil && extra.world == observed {
			if e := entityTimes.Sync(&link.cityTimes, extra.mark); e != nil {
				return false, e
			}
		}
		frameDelta, e := engineClock.Advance(now)
		if e != nil {
			return false, e
		}
		if unitFrameIncarnation != observed.unitIncarnation {
			unitFrameIncarnation, unitFrameOrdinal = observed.unitIncarnation, 0
		}
		if unitFrameOrdinal == ^uint64(0) {
			return false, errors.New("Unit presentation frame ordinal overflow")
		}
		frame, plotSize, err := land.NextUnitFrameCamera()
		if err != nil {
			return false, err
		}
		unitFrameOrdinal++
		packet := presentation.UnitFrame{Incarnation: unitFrameIncarnation, Ordinal: unitFrameOrdinal, Delta: frameDelta, PlotSize: plotSize, Camera: frame, RenderInterfaceOnly: rendered.RenderInterfaceOnly(), CaptureWorld: backdrop.NeedsCapture(land)}
		if packet.CaptureWorld {
			if err := backdrop.RequestCapture(land, packet); err != nil {
				return false, err
			}
		}

		pendingScene = &pendingSceneFrame{frame: packet, focused: focused}
		if incarnation, physical := land.PhysicalMainIncarnation(); physical && !preparing && play {
			alt, ctrl, shift, e := w.Modifiers()
			if e != nil {
				return false, e
			}
			allowed := !rendered.RenderInterfaceOnly() && link.flyout.Load() == nil && link.files.prompt.Load() == nil && !link.overlay.blocksWorld()
			input, e := land.ReadCameraNavigation(ctrl, shift, allowed)
			if e != nil {
				return false, e
			}
			pose := land.Report()
			pendingScene.navigation = &worldCameraNavigation{
				Input: session.MainCameraNavigationInput{
					Incarnation: incarnation, Input: input.Input, Alt: alt,
					Width: int32(width), Height: int32(height), Seconds: packet.Delta,
				},
				Player: pose.Player, Team: pose.Team,
				Allowed: allowed,
				Focused: input.Focused,
			}

			if scroll.owner == land && resident.owner == land && link.cameraAllowed.Load() {
				scroll.clock.post(&resident, scroll.basis, pendingScene.navigation, packet.Ordinal, now)
				if silvestris.GPU() {
					packet.ResidentTravel = scroll.coverage(&resident, packet, pendingScene.navigation)
					pendingScene.frame = packet
				}
			} else {
				scroll.clock = worldScrollClock{}
			}
			link.commands.Post(worldCommand{navigation: pendingScene.navigation})
		}
		sceneSample = sample
		if sceneSample != nil {
			sceneMark = time.Now()
		}
		link.commands.Post(worldCommand{unitFrame: &packet})
		return false, nil
	}
	resizeWorld := func(newWidth, newHeight int) error {
		if land == nil || observed == nil {
			if !preparing {
				return errors.New("mode change outside the mapped world")
			}
		} else {
			if err := land.ResizeViewport(newWidth, newHeight, observed.lens, observed.cameraMap); err != nil {
				return err
			}
			if err := backdrop.Apply(land, observed.unitIncarnation, rendered.RenderInterfaceOnly(), observed.backdrop); err != nil {
				return err
			}
			link.view.Publish(land.ScriptView(float32(observed.lens.PlotSize)))
		}
		width, height = newWidth, newHeight
		if preparing {

			drawnLoading, loadingTarget = nil, 0
			loadingArtTarget = 0
			releaseTarget = 0
		}
		return nil
	}

	traceNativeVisibility := os.Getenv("X5_TRACE_UNIT_VISIBILITY") == "1"
	tracePlotNative := os.Getenv("X5_TRACE_PLOT_IMAGES") == "1"
	observeUnitNative := func() error {
		if land == nil {
			return nil
		}
		if traceNativeVisibility && report.UnitFrame != 0 {
			rows, err := land.ObserveCurrentUnits()
			if err != nil {
				return err
			}
			report.UnitNative = rows
		}
		if tracePlotNative {
			rows, err := land.ObserveCurrentPlotDraws()
			if err != nil {
				return err
			}
			if len(rows) != 0 {

				report.LastPlotNative = rows
			}
		}
		return nil
	}

	observeWorld := func() error {
		resetWaterDrawReports(link.latest.Load())
		if land == nil {
			return nil
		}
		report.Scene = land.Report()
		return errors.Join(land.ObserveWorldFlags(report.WorldFlags), land.ObserveWorldCities(report.CityBars))
	}
	captureMappedClient := func() error {
		if capture == "" {
			return nil
		}

		frame, err := w.Capture()
		if err != nil {
			return err
		}
		file, err := os.Create(capture)
		if err != nil {
			return err
		}
		return errors.Join(png.Encode(file, frame), file.Close())
	}

	lastFrame := func() bool {
		if !play || done == nil || preparing {
			return true
		}
		deadline = nil
		link.endPresentation()
		return false
	}
	finish := func() (bool, error) {
		if pendingScene != nil {
			return false, nil
		}

		mode, err := link.drawModeOnWindow(geometry, nil)
		if err != nil || mode != drawWorld {
			return false, err
		}
		if err := refresh(); err != nil {
			return true, err
		}
		if land == nil {
			return true, errors.New("SDK closed without an active landscape")
		}
		if e := overlayFrame(nil); e != nil {
			return true, e
		}

		mode, err = link.drawModeOnWindow(geometry, nil)
		if err != nil || mode != drawWorld {
			return false, err
		}

		if ready, err := prepareCurrentDraw(); err != nil {
			return true, err
		} else if !ready {
			return true, errors.New("final WORLD Step has no current publication")
		}
		if link.rendererDrawingBlocked() {
			textureDraw = sourceTextureDraw{}
			return false, nil
		}
		closed, err := w.Step()
		if err = finishCurrentDraw(closed, err); err != nil {
			return true, err
		}
		if !closed {
			if e := observeUnitNative(); e != nil {
				return true, e
			}
		}

		if e := observeWorld(); e != nil {
			return true, e
		}
		if err := captureMappedClient(); err != nil {
			return true, err
		}
		return lastFrame(), nil
	}

	postFrame := func(first bool) (uint32, bool, error) {
		if !play || link.latest.Load() == nil || !link.framePending.CompareAndSwap(false, true) {
			return 0, false, nil
		}
		stamp := session.GameMilliseconds()
		delta := app.ReporterDelta(stamp, completedFrameStart, link.gameStamp.Load())
		if e := w.PollInput(); e != nil {
			return 0, false, e
		}
		link.commands.Post(worldCommand{frameDelta: delta, firstFrame: first})
		if first && hold > 0 {
			fmt.Fprintf(os.Stderr, "Loading first outer frame stamp=%d delta=%g\n", stamp, delta)
		}
		return stamp, true, nil
	}

	applyCursorChanges := func() error {
		for _, v := range link.input.TakeCursorChanges() {
			cursor, err := w.ApplyCursor(v.Index, v.Type, v.Path)
			if err != nil {
				return err
			}
			report.Cursor = cursor
		}
		return nil
	}
	finishPending := false
	stepResident := func(mode worldDrawMode) {

		now := time.Now()
		resident.regular = tickPeriod
		due := resident.due(now, land, observed, pendingScene)
		if mode == drawResidentOnly && pendingScene == nil && continueSceneFrame == nil {
			due = resident.dueBeforePost(now, land, observed, unitFrameIncarnation, unitFrameOrdinal)
		}
		if !residentClosed && residentErr == nil && play && inputReady && !preparing &&
			!minimaps.hasReplay() && !finishPending && !link.residentDrawingBlocked() &&
			(!link.rendererRetirementActive || mode == drawResidentOnly) &&
			link.sourceTexturePending.Load() == nil && textureDraw.completion == nil && textureDraw.failure == nil &&
			!backdrop.WaitingCapture(land) && !rendered.RenderInterfaceOnly() && due {
			panAllowed := link.cameraAllowed.Load() && link.flyout.Load() == nil &&
				link.files.prompt.Load() == nil && !link.overlay.blocksWorld()
			residentClosed, residentErr = resident.step(w, now, pendingScene, &scroll, panAllowed, fp, sceneSample)
			if !residentClosed && residentErr == nil {
				residentErr = applyCursorChanges()
			}
			frameTick = poseTick()
		} else if resident.fastMotion && now.Sub(resident.last) < resident.period() ||
			!due && mode == drawResidentOnly && pendingScene == nil && now.Sub(resident.last) < tickPeriod {
			frameTick = poseTick()
		} else {
			frameTick = tick.C
		}
	}
	var firstFrameStart uint32
	var firstFramePosted bool
	var firstFrameElapsed time.Duration
	for {
		windowTick := frameTick
		var published <-chan struct{}
		mode, frameErr := link.drawModeOnWindow(geometry, pendingScene)
		if frameErr != nil {
			return report, frameErr
		}
		awaitingSDK := link.presentationEnded()
		pollLoading := inputGated && !awaitingSDK && !loading.WaitForPlay() && link.loadingNeedsPoll(mode, pendingScene)
		if mode == drawBlocked || awaitingSDK {
			windowTick = nil
			if pollLoading {
				windowTick = tick.C
			}
		} else if play && !preparing && pendingScene != nil && pendingScene.started {
			published = link.unitPublished
		}
		extentRequests := link.extent.Requests.Ready()
		if awaitingSDK || pendingScene != nil || extents.pending != nil || mode != drawWorld || link.rendererDrawingBlocked() ||
			residentErr != nil || residentClosed {
			extentRequests = nil
		}

		var finalMap <-chan struct{}
		var finalRaster <-chan time.Time
		if awaitingSDK && mode == drawWorld {
			finalMap = link.minimaps.Ready()
			if minimaps.hasReplay() {
				finalRaster = tick.C
			}
		}
		switch {
		case mode == drawBlocked:
			playwatch.Display.Mark(playwatch.FrameBlocked)
		case pendingScene != nil:
			playwatch.Display.Mark(playwatch.FramePending)
		default:
			playwatch.Display.Mark(playwatch.FrameWait)
		}
		select {
		case <-finalMap:
			if e := minimaps.step(w, link.minimaps, nil); e != nil {
				return report, e
			}
		case <-finalRaster:
			if closed, e := w.StepResident(); e != nil {
				return report, e
			} else if closed {
				return report, errors.New("window closed before the final replay image")
			}
			if e := minimaps.step(w, link.minimaps, nil); e != nil {
				return report, e
			}
		case request := <-link.geometry:
			answerGeometry(request)
			if mode == drawResidentOnly && !link.rendererRetirementActive && pendingScene == nil && !preparing && unlimited() {

				frameTick = immediate
			}
		case request := <-link.plotRetirements:
			playwatch.Display.Mark(playwatch.FrameApply)
			if request.beginFrame != nil {
				if sceneSample != nil {
					now := time.Now()
					sceneSample.SceneQueueNS = now.Sub(sceneMark).Nanoseconds()
					sceneMark = now
				}
				if e := link.answerUnitFrameBegin(request, pendingScene, func(v *worldObservation) error {
					if err := link.requirePlotConstructionComplete(); err != nil {
						return err
					}
					if observed != nil && v.revision < observed.revision {
						return errors.New("Engine frame BEGIN cannot restore an older WORLD")
					}
					if err := applyWorld(v); err != nil {
						return err
					}
					if worldPlotPoseDomain == terrain.PlotPoseSource {
						if e := land.BeginCurrentPlotFrame(v.surface, request.beginFrame.frame.Incarnation, request.beginFrame.frame.Ordinal, request.beginFrame.frame.Camera); e != nil {
							return e
						}
						resident.reconcile(land, v)

						if resident.fastMotion && resident.world == v {
							frameTick = poseTick()
						}
					}
					return nil
				}); e != nil {
					return report, e
				}
				if sceneSample != nil {
					now := time.Now()
					sceneSample.SceneBeginNS = now.Sub(sceneMark).Nanoseconds()
					sceneMark = now
				}
			} else if request.mainCamera != nil {
				if e := link.answerCurrentPlotCamera(request, pendingScene, observed, land); e != nil {
					return report, e
				}
				if sceneSample != nil {
					sceneSample.SceneCameraNS = time.Since(sceneMark).Nanoseconds()
					sceneSample.ZoomCoverage = resident.excluded != nil
				}
			} else if request.region != nil {
				if e := link.answerPlotRegion(request, pendingScene, observed, land); e != nil {
					return report, e
				}
			} else if request.pose != nil {
				if e := link.answerPlotPose(request, pendingScene, observed, land); e != nil {
					return report, e
				}
			} else if request.materialize != nil {
				if e := link.answerPlotMaterialization(request, pendingScene, &observed, &report.Revision, land,
					func(expected *terrain.Surface, body terrain.PlotMaterializationRequest, commit func(*terrain.Surface) error) error {
						return land.MaterializePlotParent(expected, body, func(next *terrain.Surface) error {
							if e := commit(next); e != nil {
								return e
							}

							report.Scene = land.Report()
							return nil
						})
					}); e != nil {
					return report, e
				}
			} else if request.carriesActorChanges() {
				if e := link.answerPlotActorChanges(request, func(v *worldObservation) error {
					if observed != nil && v.revision < observed.revision {
						return errors.New("Plot graph request cannot restore an older WORLD")
					}
					return applyWorld(v)
				}); e != nil {
					return report, e
				}
			} else {
				link.answerPlotRetirement(request)
			}
		case req := <-link.loadingArt:
			playwatch.Display.Mark(playwatch.Textures)
			if req.world != nil && !req.release {
				if !preparing || pendingLoading != nil {
					return report, errors.New("world preparation request outside Loading")
				}
				pendingLoading, loadingTarget = &req, 0
				continue
			}
			if req.finish {
				if !preparing || waitForPlayer != nil || drawnLoading == nil {
					return report, errors.New("Loading finish outside completed initial world draw")
				}
				if !loading.WaitForPlay() {
					if err := w.SetInputEnabled(false); err != nil {
						return report, err
					}
					req.reply <- loadingArtReply{err: loading.CloseShow()}
					continue
				}
				if err := loading.Finish(); err != nil {
					return report, err
				}
				waitForPlayer = &req
				playButtonObserved = false
				continue
			}
			if req.release && preparing {
				if pendingRelease != nil {
					return report, errors.New("overlapping Loading releases")
				}
				current := link.latest.Load()
				if req.continuation {
					if req.world == nil {
						return report, errors.New("Loading release lacks its qualified world")
					}
					if current != req.world || (!req.interactive && drawnLoading != current) {
						req.reply <- loadingArtReply{world: current, stale: true}
						continue
					}
				}
				if drawnLoading == nil || drawnLoading != current {
					return report, errors.New("Loading release before the current world draw")
				}
				if ground == nil {
					if e := beginInput(); e != nil {
						return report, e
					}
				} else if !req.interactive && (!req.continuation || initialReleaseComplete) {
					return report, errors.New("Loading initialization released twice")
				}

				pendingRelease, releaseTarget = &req, 0
				releaseWorld = drawnLoading
				if hold > 0 {
					fmt.Fprintln(os.Stderr, "Preparing Loading interface")
				}
				continue
			}
			err := loading.Set(w, req.path)
			if err == nil && req.slides != nil {
				err = loading.OpenShow(*req.slides)
				if err == nil && loading.WaitForPlay() {

					if err = w.PollInput(); err == nil {
						err = w.SetInputEnabled(true)
					}
				}
			}
			if err == nil && hold > 0 {
				fmt.Fprintf(os.Stderr, "Mapped loading background %q\n", req.path)
			}
			if err == nil && req.path != "" && preparing {
				if pendingLoadingArt != nil {
					return report, errors.New("overlapping Loading background draws")
				}

				draw, e := w.DrawProgress()
				if e != nil {
					return report, e
				}
				pendingLoadingArt, loadingArtTarget = &req, draw.Begun+1
				continue
			}
			req.reply <- loadingArtReply{err: err}
		case <-extentRequests:
			playwatch.Display.Mark(playwatch.Controls)
			extents.take(w)
		case query := <-link.textWidths:
			playwatch.Display.Mark(playwatch.Controls)
			query.answer(w)
		case e := <-done:
			done = nil
			if e != nil {
				return report, e
			}
			if !play && pendingScene != nil {
				if tail, e := link.completedUnitFrame(observed, pendingScene.frame.Incarnation, pendingScene.frame.Ordinal); e != nil || tail == nil {
					return report, errors.Join(errors.New("SDK ended before its pending Engine frame completion"), e)
				}
			}
			if play {
				if awaitingSDK {
					return report, nil
				}
				if link.files.next != nil || link.returnMenu || link.exitDesktop {
					if e := observeWorld(); e != nil {
						return report, e
					}
					return report, captureMappedClient()
				}
				return report, errors.New("simulation closed before its play window")
			}
		case <-deadline:
			deadline, finishPending = nil, true
			if link.sourceTexturePending.Load() != nil {
				continue
			}
			if completed, e := finish(); completed || e != nil {
				return report, e
			}
			continue
		case <-published:

			frameTick = immediate
		case <-windowTick:
			if pollLoading {
				if e := w.PollInput(); e != nil {
					return report, e
				}
			}
			if mode == drawBlocked {
				continue
			}
			playwatch.Display.Mark(playwatch.ScreenDraw)
			if mode == drawResidentOnly {

				stepResident(mode)
				continue
			}
			if pendingScene == nil && extents.pending == nil {
				if err := applyPacing(); err != nil {
					return report, err
				}
			}
			frameTick = tick.C
			if !preparing && unlimited() {
				frameTick = immediate
			}
			if extents.pending != nil {
				closed, e := w.StepResident()
				if e != nil {
					return report, e
				}
				if closed {
					if !play || land == nil {
						return report, errors.New("world window closed before map observation")
					}
					report.Scene = land.Report()
					if capture != "" {
						return report, errors.New("mapped client closed before requested capture")
					}
					if lastFrame() {
						return report, nil
					}
					continue
				}
				extents.afterStep(w, land, resizeWorld)
				if extents.pending == nil {
					resident = residentWorld{}
					frameTick = tick.C
				}
				continue
			}
			if pendingScene != nil || residentErr != nil || residentClosed {

				completed := pendingScene == nil
				var e error
				if !completed {
					completed, e = resumeScene()
				}
				if e != nil {
					return report, e
				}
				if !completed {

					if pendingScene.queuedForReplay() {

						if play && inputReady && !preparing && !link.rendererDrawingBlocked() {
							var started time.Time
							if sceneSample != nil {
								started = time.Now()
							}
							if err := w.PollInput(); err != nil {
								return report, err
							}
							if sceneSample != nil {
								sceneSample.QueuedInputPolls++
								sceneSample.QueuedInputNS += time.Since(started).Nanoseconds()
							}
						}
						if e := minimaps.step(w, link.minimaps, nil); e != nil {
							return report, e
						}
						if minimaps.hasReplay() && !link.rendererDrawingBlocked() {

							closed, e := w.StepResident()
							if e != nil {
								return report, e
							}
							if closed {
								if !play || land == nil {
									return report, errors.New("world window closed before map observation")
								}
								report.Scene = land.Report()
								if capture != "" {
									return report, errors.New("mapped client closed before requested capture")
								}
								return report, nil
							}
							if e := minimaps.step(w, link.minimaps, nil); e != nil {
								return report, e
							}
						}
					}
					stepResident(mode)
					continue
				}

				if residentErr != nil {
					return report, residentErr
				}
				if residentClosed {
					if capture != "" {
						return report, errors.New("mapped client closed before requested capture")
					}
					report.Scene = land.Report()
					if lastFrame() {
						return report, nil
					}
					continue
				}
				if continueSceneFrame == nil {
					return report, errors.New("completed Engine frame lost its DRAW continuation")
				}
				next := continueSceneFrame
				continueSceneFrame = nil
				if finished, e := next(); finished || e != nil {
					return report, e
				}
				continue
			}
			if pending := link.sourceTexturePending.Load(); pending != nil && pending.world.Load() == nil {

				frameTick = tick.C
				continue
			}
			if finishPending && link.sourceTexturePending.Load() == nil {
				if completed, e := finish(); completed || e != nil {
					return report, e
				}
				continue
			}
			if preparing {
				start := time.Now()
				phase := "world"
				var startup frameSample
				var hudNS, uploadNS int64
				if fp != nil && link.latest.Load() != nil {
					var e error
					if start, _, e = fp.begin(); e != nil {
						return report, e
					}
				}
				if e := loading.Advance(time.Now(), link.latest.Load() != nil); e != nil {
					return report, e
				}
				if waitForPlayer != nil && hold > 0 && !playButtonObserved {
					bounds, err := loading.PlayBounds()
					if err != nil {
						return report, err
					}
					if bounds[2] > 0 && bounds[3] > 0 {
						fmt.Fprintf(os.Stderr, "Loading Finishing: Play Game ready %v\n", bounds)
						playButtonObserved = true
					}
				}
				if control := loading.AcceptedBy(); waitForPlayer != nil && control != "" {
					if err := w.SetInputEnabled(false); err != nil {
						return report, err
					}
					if err := loading.CloseShow(); err != nil {
						return report, err
					}
					waitForPlayer.reply <- loadingArtReply{}
					waitForPlayer = nil
					if hold > 0 {
						fmt.Fprintln(os.Stderr, "Loading accepted by", control)
					}
				}
				if startFirstUpdate {
					var e error
					firstFrameStart, firstFramePosted, e = postFrame(true)
					if e != nil {
						return report, e
					}
					if !firstFramePosted {
						return report, errors.New("initial SDK frame was not eligible for publication")
					}
					startFirstUpdate = false
				}
				if firstFramePosted {
					phase = "first-update"
				}
				w.SetMovieAudio(link.movieAudio.Load())
				if e := bindCaptionFont(); e != nil {
					return report, e
				}
				if e := refresh(); e != nil {
					return report, e
				}
				worldNS := time.Since(start).Nanoseconds()
				if pendingRelease != nil {
					phase = "interface"
					if pendingRelease.interactive {
						phase = "ready-interface"
					}
					prior := rendered
					mark := time.Now()
					if e := overlayFrame(&startup); e != nil {
						return report, e
					}
					hudNS = time.Since(mark).Nanoseconds()
					if rendered != prior || observed != releaseWorld {
						releaseTarget = 0
						releaseWorld = observed
					}
				}
				now := time.Now()
				next := func() (bool, error) {
					if land != nil && observed != nil {
						if e := land.CameraInput(now.Sub(previous).Seconds(), width, height, false, false, false); e != nil {
							return true, e
						}
						link.view.Publish(land.ScriptView(float32(observed.lens.PlotSize)))
						land.PublishAudioListener(link.movieAudio.Load(), link.ambience.Load())
					}
					elapsed := now.Sub(previous)
					previous = now
					if firstFramePosted {

						firstFrameElapsed += elapsed
					}
					if pendingLoading != nil {
						if e := pendingLoading.observeWorld(observed, &loadingTarget); e != nil {
							return true, e
						}
						if loadingTarget == 0 {
							draw, e := w.DrawProgress()
							if e != nil {
								return true, e
							}
							loadingTarget = draw.Begun + 1
						}
					}
					if pendingLoadingArt != nil && loadingArtTarget == 0 {
						draw, e := w.DrawProgress()
						if e != nil {
							return true, e
						}
						loadingArtTarget = draw.Begun + 1
					}
					if ready, e := prepareCurrentDraw(); e != nil {
						return true, e
					} else if !ready {

						if tail := link.unitCurrentTail.Load(); tail != nil && tail.value != nil {
							backdrop.DiscardCapture(land, tail.value.Frame)
						}
						frameTick = tick.C
						return false, nil
					}
					stepStart := time.Now()
					var iteration time.Duration

					if link.rendererDrawingBlocked() {
						textureDraw = sourceTextureDraw{}
						return false, nil
					}
					closed, e, nativeAttempt := fp.stepTimed(w, &iteration, phase, true)
					if e = finishCurrentDraw(closed, e); e != nil {
						return true, e
					}
					if closed {
						return true, window.ErrClosed
					}
					if e := observeUnitNative(); e != nil {
						return true, e
					}

					stepNS := time.Since(stepStart).Nanoseconds()
					extents.afterStep(w, land, resizeWorld)
					if firstFramePosted {
						completedFrameStart = firstFrameStart
						if link.overlay != nil {

							link.overlay.clock.Advance(rendered, firstFrameElapsed)
						}
					}
					draw, e := w.DrawProgress()
					if e != nil {
						return true, e
					}
					if pendingRelease != nil {
						if e := minimaps.step(w, link.minimaps, &startup); e != nil {
							return true, e
						}
						if !minimaps.idle() {
							releaseTarget = 0
						} else if releaseTarget == 0 && extents.pending == nil {

							mark := time.Now()
							if e := w.UpdateMinimaps(); e != nil {
								return true, e
							}
							uploadNS = time.Since(mark).Nanoseconds()
							draw, e = w.DrawProgress()
							if e != nil {
								return true, e
							}
							releaseTarget = draw.Begun + 1
						}
					}
					if pendingLoadingArt != nil && extents.pending == nil && loadingArtTarget != 0 && draw.Completed >= loadingArtTarget {
						if hold > 0 {
							fmt.Fprintf(os.Stderr, "Loading background drawn required=%d begun=%d completed=%d\n", loadingArtTarget, draw.Begun, draw.Completed)
						}
						pendingLoadingArt.reply <- loadingArtReply{}
						pendingLoadingArt, loadingArtTarget = nil, 0
					}
					released := false
					if pendingRelease != nil && pendingRelease.continuation {
						if current := link.latest.Load(); current != pendingRelease.world {

							pendingRelease.reply <- loadingArtReply{world: current, stale: true}
							pendingRelease, releaseWorld, releaseTarget = nil, nil, 0
						}
					}
					hudCurrent := link.overlay == nil || rendered == link.overlay.controls.Snapshot()
					if pendingRelease != nil && extents.pending == nil && minimaps.idle() && hudCurrent &&
						link.loadingDrawComplete(releaseWorld, observed, releaseTarget, draw.Completed) {
						if pendingRelease.interactive {
							if e := w.PollInput(); e != nil {
								return true, e
							}
							w.CloseMenuScene()
							if e := loading.Set(w, pendingRelease.path); e != nil {
								return true, e
							}
							if e := w.SetInputEnabled(true); e != nil {
								return true, e
							}
							inputGated, preparing, released = false, false, true
							playwatch.Screen.Mark(playwatch.World)

							drawnLoading = nil
							if hold > 0 {
								fmt.Fprintf(os.Stderr, "Loading interface drawn revision=%d hud=%d required=%d begun=%d completed=%d\n", observed.revision, rendered.Revision(), releaseTarget, draw.Begun, draw.Completed)
								fmt.Fprintf(os.Stderr, "Mapped loading background %q\n", pendingRelease.path)
							}
							inputReady = observed.localTurn || rendered.HasVisibleControls()
							if inputReady && hold > 0 {
								fmt.Fprintln(os.Stderr, "Terrain input window ready")
							}
						} else {
							initialReleaseComplete = true
							startFirstUpdate = true
							if hold > 0 {
								fmt.Fprintf(os.Stderr, "Loading interface prepared revision=%d hud=%d required=%d begun=%d completed=%d\n", observed.revision, rendered.Revision(), releaseTarget, draw.Begun, draw.Completed)
							}
						}
						pendingRelease.reply <- loadingArtReply{world: observed}
						pendingRelease, releaseWorld = nil, nil
					}
					if fp != nil && observed != nil {
						fp.LoadingFrames = append(fp.LoadingFrames, loadingFrameSample{
							NativeIteration: nativeAttempt,
							UnitDraw:        w.UnitDrawSnapshot().LastAttempt,
							Phase:           phase, WorldRevision: observed.revision, StartNS: start.Sub(fp.start).Nanoseconds(), WorldNS: worldNS, StepNS: stepNS, IterationNS: iteration.Nanoseconds(), Required: loadingTarget, Draw: draw,
							HUDRevision: rendered.Revision(), HUDTree: startup.HUDTree, HUDReplacement: startup.HUDReplacement, HUDNS: hudNS, HUDDrawNS: startup.HUDDrawNS,
							MinimapReadNS: startup.MinimapReadNS, MinimapPublishNS: startup.MinimapPublishNS, MinimapDrawNS: startup.MinimapDrawNS, MinimapUploadNS: uploadNS,
							MinimapActive: len(minimaps.current.targets), MinimapQueued: len(minimaps.queued), ReleaseRequired: releaseTarget, InputReleased: released, FirstOuterFrame: firstFramePosted,
						})
					}
					firstFramePosted, firstFrameElapsed = false, 0
					if pendingLoading != nil && extents.pending == nil &&
						link.loadingDrawComplete(pendingLoading.world, observed, loadingTarget, draw.Completed) {
						drawnLoading = observed
						if hold > 0 {
							fmt.Fprintf(os.Stderr, "Loading world drawn revision=%d required=%d begun=%d completed=%d\n", observed.revision, loadingTarget, draw.Begun, draw.Completed)
						}
						pendingLoading.reply <- loadingArtReply{world: observed}
						pendingLoading, loadingTarget = nil, 0
					}
					return false, nil
				}
				ready, e := advanceScene(now, false, nil)
				if e != nil {
					return report, e
				}
				if !ready {
					if pendingScene == nil {
						frameTick = tick.C
						continue
					}
					continueSceneFrame = next
					frameTick = poseTick()
					continue
				}
				if finished, e := next(); finished || e != nil {
					return report, e
				}
				continue
			}
			frameStart, reportFrame, e := postFrame(false)
			if e != nil {
				return report, e
			}
			sample := fp != nil && inputReady && len(fp.Frames) < fp.Requested
			var row frameSample
			var measure *frameSample
			var start, mark time.Time
			var cpu int64
			var native time.Duration
			var iteration *time.Duration
			if sample {
				if !timingEnabled {
					if e := w.MeasureFrames(true); e != nil {
						return report, e
					}
					timingEnabled = true
				}
				start, cpu, err = fp.begin()
				if err != nil {
					return report, err
				}
				fp.beginLive()
				mark = start
				iteration = &native
				measure = &row
			}

			latest := link.latest.Load()
			waitForBegin := play && inputReady && !preparing && !finishPending &&
				worldPlotPoseDomain == terrain.PlotPoseSource &&
				resident.waitForTurnBegin(land, observed, latest, unitFrameIncarnation, unitFrameOrdinal) &&
				link.unitFrameReceiverLive.Load() && link.sourceTexturePending.Load() == nil &&
				!minimaps.hasReplay() && !rendered.RenderInterfaceOnly() &&
				!backdrop.WaitingCapture(land) && !backdrop.NeedsCapture(land)
			if waitForBegin {
				incarnation, physical := land.PhysicalMainIncarnation()
				waitForBegin = physical && incarnation == unitFrameIncarnation
			}
			if !waitForBegin {
				if e := applyWorld(latest); e != nil {
					return report, e
				}
			}

			if worldPlotPoseDomain == terrain.PlotPoseSource {
				resident.reconcile(land, observed)
			}
			if sample {
				row.WaitForTurnBegin = waitForBegin
				row.WorldNS = time.Since(mark).Nanoseconds()
				mark = time.Now()
			}
			if e := overlayFrame(measure); e != nil {
				return report, e
			}
			menu := link.flyout.Load()
			if err := flyout.Sync(w, menu, link.menuStyle.Load(), width, height, func(r gfc.FlyoutReply) {
				if land != nil {
					v := land.Report()
					link.commands.Post(worldCommand{input: &mapClick{Player: v.Player, Team: v.Team, Flyout: &r}})
				}
			}); err != nil {
				return report, err
			}
			now := time.Now()
			if sample {
				row.HUDNS = now.Sub(mark).Nanoseconds()
				mark = now
			}
			focused := link.interfaceFocused.Load()
			w.SetLetterScroll(link.letterScroll())
			if e := w.SetEngineSettings(link.engine.Load()); e != nil {
				return report, e
			}
			next := func() (bool, error) {
				worldInput := land != nil && link.files.prompt.Load() == nil && !link.overlay.blocksWorld()
				if land != nil {
					for _, zoom := range link.view.TakeZoomRequests() {
						land.SetCameraZoom(zoom)
					}
				}
				link.applyWheel(land, worldInput && !focused && menu == nil)
				if worldInput {
					if sample {
						pose := land.Report()
						row.CameraBeforeX, row.CameraBeforeY, row.ZoomBefore = pose.CameraX, pose.CameraY, pose.Zoom
						row.CameraInputStartNS = time.Since(fp.start).Nanoseconds()
					}
					if _, physical := land.PhysicalMainIncarnation(); !physical {
						if e := land.CameraInput(now.Sub(previous).Seconds(), width, height, !focused && menu == nil, heldCtrl, heldShift); e != nil {
							return true, e
						}
					}
				}
				if land != nil && observed != nil {
					link.view.Publish(land.ScriptView(float32(observed.lens.PlotSize)))
				}
				if sample {
					pose := land.Report()
					row.CameraX, row.CameraY, row.Zoom, row.CameraBearing = pose.CameraX, pose.CameraY, pose.Zoom, pose.CameraBearing
					if frame := pose.Frame; frame != nil {
						row.CameraFocusZ = pose.LookTargetZ
						if frame.PhysicalMain {
							row.PhysicalMain, row.MainTarget, row.MainEye = true, frame.Target, frame.Eye
							row.PrepareGlobe, row.GlobePhase = frame.Script.PrepareGlobe, frame.Script.GlobePhase
						}
						row.CameraRightY = float32(frame.Right[1])
						row.CameraOpticalAxisY = float32(float64(frame.Height) * frame.Top / (frame.Top - frame.Bottom))
					}
					row.CameraAtNS = time.Since(fp.start).Nanoseconds()
				}
				land.PublishAudioListener(link.movieAudio.Load(), link.ambience.Load())
				elapsed := now.Sub(previous)
				previous = now
				if sample {
					row.AnimationCameraNS = time.Since(mark).Nanoseconds()
					mark = time.Now()
				}
				if ready, e := prepareCurrentDraw(); e != nil {
					return true, e
				} else if !ready {
					if tail := link.unitCurrentTail.Load(); tail != nil && tail.value != nil {
						backdrop.DiscardCapture(land, tail.value.Frame)
					}
					frameTick = tick.C
					return false, nil
				}
				var paletteBefore, paletteAfter *window.UnitDrawAttempt
				if sample && fp.UnitPalettes {
					paletteBefore = w.UnitDrawSnapshot().LastAttempt
					row.UnitPaletteStepStartNS = time.Since(fp.start).Nanoseconds()
				}

				if link.rendererDrawingBlocked() {
					textureDraw = sourceTextureDraw{}
					return false, nil
				}
				if hold > 0 && report.Overlay != nil && !slices.Equal(drawnScreens, report.Overlay.Screens) {
					draw, err := w.DrawProgress()
					if err != nil {
						return true, err
					}
					drawnScreens = slices.Clone(report.Overlay.Screens)
					screenDrawTarget = draw.Begun + 1
				}
				if play && uncapped && menu == nil && inputReady && !preparing && !finishPending &&
					land != nil && observed != nil && resident.owner == land && resident.world == observed &&
					textureDraw.pending == nil && link.sourceTexturePending.Load() == nil && minimaps.idle() &&
					!rendered.RenderInterfaceOnly() && !backdrop.WaitingCapture(land) && (fp == nil || !fp.UnitPalettes) &&
					link.cameraAllowed.Load() && link.flyout.Load() == nil && worldInput {
					tail := textureDraw.tail
					if tail == nil {
						tail = link.unitCurrentTail.Load()
					}
					if tail != nil && tail.value != nil && tail.world == observed && tail.mark == observed.unitMark {
						uploading = land.OpenUnitUpload(resident.frame, tail.value, idleUnitRows, link.diagnostics != nil || fp != nil && fp.stop.IsZero(), scroll.clock.expected(&resident))
						if uploading != nil {
							defer func() { uploading = nil }()
							if e := pendingScene.checkDraw(); e != nil {
								return true, e
							}
							if e := observed.checkProjectedWater(tail); e != nil {
								return true, e
							}
							if e := checkUnitBodies(tail.value); e != nil {
								return true, e
							}
							textureDraw.tail = tail
							if closed, e := resident.upload(w, uploading, tail.value.Frame, &scroll.clock, fp, measure); e != nil || closed {
								return true, errors.Join(e, uploading.Abort())
							}
						}
					}
				}
				drawSample = measure
				closed, e, nativeAttempt := fp.stepTimed(w, iteration, "live", false)
				drawSample = nil
				if uploading != nil {
					e = errors.Join(e, uploading.Abort())
				}
				e = finishCurrentDraw(closed, e)
				if sample {
					row.NativeIteration = nativeAttempt
				}
				if sample && fp.UnitPalettes {
					row.UnitPaletteStepEndNS = time.Since(fp.start).Nanoseconds()
					if e == nil && !closed {
						paletteAfter = w.UnitDrawSnapshot().LastAttempt
						if paletteAfter == paletteBefore {
							paletteAfter = nil
						}
					}
				}
				if sample {
					row.StepNS = time.Since(mark).Nanoseconds()
					row.EngineIterationNS = native.Nanoseconds()
					mark = time.Now()
					row.DrawEndNS = mark.Sub(fp.start).Nanoseconds()
				}
				if e != nil {
					return true, e
				}
				if !closed && play && hold > 0 {
					hudTrace.report(w)
				}
				if !closed && screenDrawTarget != 0 {
					draw, err := w.DrawProgress()
					if err != nil {
						return true, err
					}
					if draw.Completed >= screenDrawTarget {
						names, err := json.Marshal(drawnScreens)
						if err != nil {
							return true, err
						}
						fmt.Fprintf(os.Stderr, "Drawn gameplay screens %s\n", names)
						screenDrawTarget = 0
					}
				}
				if !closed {
					if e := observeUnitNative(); e != nil {
						return true, e
					}
				}

				if pointTrace != nil && !closed && land != nil && observed != nil && rendered != nil &&
					!preparing && !link.rendererDrawingBlocked() && !rendered.RenderInterfaceOnly() &&
					link.files.prompt.Load() == nil && !link.overlay.blocksWorld() {
					if e := pointTrace.observe(land); e != nil {
						return true, e
					}
				}

				if !closed && reportFrame {
					completedFrameStart = frameStart
				}
				if !closed {
					extents.afterStep(w, land, resizeWorld)
					if e := applyCursorChanges(); e != nil {
						return true, e
					}
					if sample {
						row.CursorNS = time.Since(mark).Nanoseconds()
						mark = time.Now()
					}
					if e := minimaps.step(w, link.minimaps, measure); e != nil {
						return true, e
					}
				}
				if sample {
					row.MinimapNS = time.Since(mark).Nanoseconds()
					mark = time.Now()
				}
				if !closed && ground != nil {
					var hover session.GroundHover
					if land != nil && link.files.prompt.Load() == nil && !link.overlay.blocksWorld() {
						x, y, active, e := ground.Cursor()
						if e != nil {
							return true, e
						}
						hover = session.GroundHover{X: x, Y: y, Active: active, View: land.DisplayProjection()}
						if active {
							hover.Indicator = land.IndicatorAt(x, y)
						}
					}
					if land != nil {
						hover.CityBar, e = land.HoverCity(hover.X, hover.Y, hover.Active && hover.Indicator == "" && !rendered.RenderInterfaceOnly())
						if e != nil {
							return true, e
						}
					}
					if !hover.Active && link.files.prompt.Load() == nil {
						hover.Widget, e = tree.WidgetAtPointer()
						if e != nil {
							return true, e
						}
					}
					alt, ctrl, shift, e := w.Modifiers()
					if e != nil {
						return true, e
					}
					heldCtrl, heldShift = ctrl, shift
					buttons, e := w.HeldButtons()
					if e != nil {
						return true, e
					}
					link.input.SetHeldButtons(buttons)
					if link.input.TakeGroundFocus() {
						if e = ground.Focus(); e != nil {
							return true, e
						}
					}
					link.input.SetModifiers(alt, ctrl, shift)
					link.input.PublishHover(hover)
					if hold > 0 && observed != nil {
						if reportedIndicator != hover.Indicator {
							reportedIndicator = hover.Indicator
							if reportedIndicator != "" {
								fmt.Fprintf(os.Stderr, "Mapped plot indicator help %q\n", reportedIndicator)
							}
						}
						target := pointerTarget{turn: observed.turn, focused: focused}
						if observed.localTurn && hover.Widget != nil && link.overlay != nil {
							if widget, ok := link.overlay.controls.HoverAction(hover.Widget); ok {
								target.screen, target.name = widget.ID, widget.Name
							}
						}
						if reportedTarget != target {
							reportedTarget = target
							if target.name != "" {
								fmt.Fprintf(os.Stderr, "Mapped GFC target S%d %s\n", target.screen, target.name)
								if !target.focused {
									fmt.Fprintf(os.Stderr, "Mapped pointer widget T%d %s\n", target.turn, target.name)
								}
							}
						}
					}
				}
				if sample {
					row.PointerNS = time.Since(mark).Nanoseconds()
					mark = time.Now()
				}
				if !closed && link != nil && link.overlay != nil {
					link.overlay.clock.Advance(rendered, elapsed)
				}
				if play && hold > 0 {
					if e := tabs.observe(rendered, tree); e != nil {
						return true, e
					}
					if err := forms.observe(tree); err != nil {
						return true, err
					}
					rows, e := flyout.Bounds()
					if e != nil {
						return true, e
					}
					if len(rows) > 0 && !slices.Equal(rows, mappedMenu) {
						line, e := json.Marshal(rows)
						if e != nil {
							return true, e
						}
						fmt.Fprintf(os.Stderr, "Mapped plot flyout %s\n", line)
					}
					mappedMenu = rows
				}
				if sample && !closed {
					row.ObserveNS = time.Since(mark).Nanoseconds()
					mark = time.Now()
					row.Draw, e = w.DrawProgress()
					if e != nil {
						return true, e
					}

					fp.observeDraw(row.Draw.Completed, row.DrawEndNS, "world")
					row.Backend, e = w.FrameTiming()
					row.UnitPaletteStep = paletteAfter != nil && paletteAfter == row.Backend.UnitDraw.LastAttempt &&
						paletteAfter.Applied && paletteAfter.Complete && len(paletteAfter.Palettes) != 0
					row.BackendReadNS = time.Since(mark).Nanoseconds()
					if e != nil {
						return true, e
					}
					c, e := platform.ThreadCPU()
					if e != nil {
						return true, e
					}
					row.ThreadCPUNS = c - cpu
					row.StartNS, row.WorkNS = start.Sub(fp.start).Nanoseconds(), time.Since(start).Nanoseconds()
					row.WorldRevision, row.HUDRevision, row.Turn = observed.revision, rendered.Revision(), observed.turn
					pose := land.Report()
					row.CanvasBuilds, row.LocalTurn = pose.CanvasBuilds, observed.localTurn
					row.UnitRunStarts, row.UnitRunReturns, row.UnitPoseSamples = pose.UnitRunStarts, pose.UnitRunReturns, pose.UnitPoseSamples
					row.UnitFramePostedIncarnation, row.UnitFramePostedOrdinal = unitFrameIncarnation, unitFrameOrdinal
					if tail := link.unitCurrentTail.Load(); tail != nil && tail.value != nil {
						row.UnitFramePublishedIncarnation, row.UnitFramePublishedOrdinal = tail.value.Frame.Incarnation, tail.value.Frame.Ordinal
					}
					fp.Frames = append(fp.Frames, row)
					ready := len(fp.Frames) == 3
					if fp.RequireUnitDrawReady {
						ready = fp.observeUnitDrawReady(&row, observed.unitIncarnation)
					}
					if ready {

						fmt.Fprintln(os.Stderr, "Frame profile camera ready")
					}
					if len(fp.Frames) == fp.Requested {
						fp.finish()
						if e := w.MeasureFrames(false); e != nil {
							return true, e
						}
						timingEnabled = false
						if fp.exitAfter {
							finishPending = true
							if completed, e := finish(); completed || e != nil {
								return true, e
							}
							return false, nil
						}
					}
				}
				if closed {
					if !play || land == nil {
						return true, errors.New("world window closed before map observation")
					}
					report.Scene = land.Report()
					if capture != "" {
						return true, errors.New("mapped client closed before requested capture")
					}
					return lastFrame(), nil
				}

				if land != nil && !inputReady && ((!play && done == nil) || (play && (observed.localTurn || rendered.HasVisibleControls()))) {
					inputReady = true
					if hold > 0 {
						fmt.Fprintln(os.Stderr, "Terrain input window ready")
					}
				}
				if campaign := link.campaign; campaign != nil && campaign.pending.Begun != 0 && observed != nil && !preparing {
					draw, err := w.DrawProgress()
					if err != nil {
						return true, err
					}
					atTarget, err := campaign.afterDraw(observed.turn, draw.Completed, report.UnitFrame)
					if err != nil {
						return true, err
					}
					if atTarget {
						if err := observeWorld(); err != nil {
							return true, err
						}
						if err := captureMappedClient(); err != nil {
							return true, err
						}
						return lastFrame(), nil
					}
				}
				if land != nil && timer == nil && ((play && hold > 0) || (!play && done == nil)) {
					timer = time.NewTimer(hold)
					deadline = timer.C
				}
				return false, nil
			}
			ready, e := advanceScene(now, focused, measure)
			if e != nil {
				return report, e
			}
			if !ready {
				if pendingScene == nil {
					frameTick = tick.C
					continue
				}
				continueSceneFrame = next
				frameTick = poseTick()
				continue
			}
			if finished, e := next(); finished || e != nil {
				return report, e
			}
		}
	}
}
