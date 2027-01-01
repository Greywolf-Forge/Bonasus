//go:build bts319 && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/audio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"sync/atomic"
	"time"

	"bonasusx5/internal/app"
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/userprofile"
	"bonasusx5/internal/window"
	"bonasusx5/internal/xmlhost"
)

func runSDK(command string, args []string, out io.Writer) error {
	flags := flag.NewFlagSet(command, flag.ContinueOnError)
	flags.SetOutput(out)
	lib := flags.String("gamecore", os.Getenv("X5_GAMECORE"), "frozen BTS GameCore shared library")
	if command == "sdk-globals" {
		if err := flags.Parse(args); err != nil {
			return err
		}
		if *lib == "" || flags.NArg() != 0 {
			return errors.New("sdk-globals requires --gamecore or X5_GAMECORE")
		}
		r, err := session.InspectGlobals(*lib)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "SDK globals: created=%t initial_game_turn=%d released=%t civ_slots=%d player_slots=%d team_slots=%d barbarian_player=%d barbarian_team=%d\n", r.Opened, r.InitialTurn, r.Closed, r.CivilizationSlots, r.PlayerSlots, r.TeamSlots, r.BarbarianPlayer, r.BarbarianTeam)
		return err
	}
	mod := flags.String("mod", "", "installed BTS mod")
	custom := flags.String("custom-assets", "", "selected user's CustomAssets directory")
	userMaps := flags.String("user-public-maps", "", "selected personal PublicMaps directory")
	documents := flags.String("documents-dir", "", "explicit Documents directory for original Python scripts")
	identity := flags.String("custom-windows-root", "", "original Windows CustomAssets identity for FPK traversal")
	ini := flags.String("ini", "", "stock CivilizationIV.ini, if using user settings")
	var key, file, module, member, profileFile, mapName, setupFile, voiceServer, audioServer string
	var inspectGeometry, openPopup, preMenuData bool
	var lang languageChoice
	var acp int
	var capturePNG, afterMember, saveTo, savesDir string
	var slices, aiTurns int
	var move, route plotFlag
	bindACP := func() { flags.IntVar(&acp, "acp", 0, "Windows code page (0 selects the common 1250/1252 subset)") }
	var hold time.Duration
	var traceXML, withWindow, roster, layout, mapInit, terrain, elements, diplomacy, initialItems, finalWorld, turnEntry, gameStart bool
	switch command {
	case "sdk-art":
		flags.StringVar(&key, "unit-art", "", "SDK unit art tag")
		flags.BoolVar(&inspectGeometry, "geometry", false, "decode each source shape and validate its authored triangle indices")
	case "sdk-text":
		flags.StringVar(&key, "key", "", "localization key from the original SDK catalog")
		lang.bind(flags)
		bindACP()
	case "sdk-define":
		flags.StringVar(&key, "key", "", "SDK integer define")
		flags.StringVar(&file, "file", "xml/GlobalDefines.xml", "logical XML name (empty loads the original complete define sequence)")
	case "sdk-new-game", "sdk-map", "sdk-bootstrap", "sdk-pre-menu", "sdk-post-menu", "sdk-script":
		flags.BoolVar(&traceXML, "trace-xml", false, "write original SDK XML loader messages to stderr")
		lang.bind(flags)
		bindACP()
		if command == "sdk-bootstrap" || command == "sdk-script" {
			flags.BoolVar(&preMenuData, "pre-menu-data", false, "include original LoadPreMenuGlobals before the report or Python invocation")
		}
		if command == "sdk-map" || command == "sdk-new-game" {
			flags.StringVar(&mapName, "map", "", "map script from the active profile")
		}
		if command == "sdk-new-game" {
			flags.StringVar(&audioServer, "audio-server", "", "audio output address (Windows: default)")
			flags.BoolVar(&openPopup, "open-popup", false, "deliver the next queued Python screen through the original popup handler")
			flags.Var(&move, "move", "issue the original move command for the selected unit to X,Y after the requested updates")
			flags.Var(&route, "path-to", "ask the selected SDK group for a path to X,Y")
			flags.IntVar(&slices, "slices", 0, "run this many original simulation updates (also bounds --ai-turns when supplied)")
			flags.IntVar(&aiTurns, "ai-turns", 0, "advance an AI-only game until this many turns or native victory")
			flags.StringVar(&savesDir, "saves-dir", "", "single-player save directory for engine AutoSave (default creates a private directory)")
			flags.StringVar(&saveTo, "save-to", "", "publish a BTS save of this fresh headless world after turn setup")
			flags.BoolVar(&roster, "players", false, "initialize SDK teams and players")
			flags.BoolVar(&elements, "map-elements", false, "initialize the roster and add native rivers, features, resources and improvements")
			flags.BoolVar(&diplomacy, "diplomacy", false, "run original initial team contacts and wars after map elements")
			flags.BoolVar(&gameStart, "game-start", false, "dispatch the original gameStart event after turn setup")
			flags.BoolVar(&turnEntry, "turn-setup", false, "prepare native selection, transport slots and shared start clock on the finalized world")
			flags.BoolVar(&finalWorld, "final-init", false, "initialize SDK scores, event triggers, plot groups, irrigation and team AI on the completed world")
			flags.BoolVar(&initialItems, "initial-items", false, "assign and normalize the native starting plots and create starting units")

			flags.BoolVar(&terrain, "terrain", false, "allocate plots and run the original random map generator")
			flags.BoolVar(&mapInit, "map-init", false, "allocate original SDK plots and calculate initial areas")
			flags.BoolVar(&layout, "map-layout", false, "inspect SDK map grid before plot allocation")
			flags.StringVar(&setupFile, "setup", "", "JSON single-player settings")
		}
		if command == "sdk-script" || command == "sdk-new-game" {
			flags.StringVar(&profileFile, "profile-file", "", "active retail user profile (.pfl)")
		}
		if command == "sdk-script" || command == "sdk-new-game" {
			flags.BoolVar(&withWindow, "window", false, "open LibGodot and use the actual mapped client dimensions")
		}
		if command == "sdk-script" || command == "sdk-new-game" {
			flags.DurationVar(&hold, "window-hold", 0, "retain the completed control tree for local input")
			flags.StringVar(&capturePNG, "capture-window", "", "save actual mapped client pixels as PNG")
		}
		if command == "sdk-script" {
			flags.StringVar(&afterMember, "read-after", "", "read an original Python member after the input session")
			flags.StringVar(&voiceServer, "voice-server", "", "device inventory address (Windows: default)")
			flags.StringVar(&module, "module", "", "asset Python module")
			flags.StringVar(&member, "member", "", "attribute path of the original module, with optional parameterless calls")
		}
	}
	root, err := parseInstallationFlags(flags, args)
	if err != nil {
		return err
	}
	if *lib == "" || root == "" || flags.NArg() != 0 {
		return fmt.Errorf("%s requires --civ4 and --gamecore or X5_CIV4_ROOT and X5_GAMECORE", command)
	}
	if slices < 0 || aiTurns < 0 || slices > math.MaxInt32 || aiTurns > math.MaxInt32 {
		return errors.New("negative or unrepresentable SDK turn/slice count")
	}
	if acp < 0 || acp > math.MaxUint16 {
		return errors.New("language or code page exceeds SDK representation")
	}
	if (command == "sdk-define" || command == "sdk-text") && key == "" {
		return fmt.Errorf("%s requires --key", command)
	}
	if command == "sdk-script" && (module == "" || member == "") {
		return errors.New("sdk-script requires --module and --member")
	}
	cat, err := assets.MountSinglePlayer(root, *mod, *ini, assets.UserAssets{Directory: *custom, PublicMaps: *userMaps, WindowsRoot: *identity, DocumentsDirectory: *documents})
	if err != nil {
		return err
	}
	defer cat.Close()
	if (capturePNG != "" || hold != 0) && (!withWindow || hold < 0) {
		return errors.New("window capture or nonnegative hold requires --window")
	}
	if command == "sdk-new-game" && hold > 0 && !openPopup {
		return errors.New("sdk-new-game --window-hold requires --open-popup")
	}
	var result any
	switch command {
	case "sdk-art":
		if key == "" {
			return errors.New("sdk-art requires --unit-art")
		}
		art, e := session.LoadArtDefines(*lib, cat)
		if e != nil {
			return e
		}
		if inspectGeometry {
			result, err = session.InspectUnitGeometry(cat, art, key)
		} else {
			result, err = session.InspectUnitArt(cat, art, key)
		}
	case "sdk-define":
		result, err = session.ReadDefine(*lib, cat, file, key)
	case "sdk-text":
		language := lang.resolve(cat)
		texts, report, e := session.ReadTextCatalog(*lib, cat, language, xmlhost.CodePage(acp))
		if e != nil {
			return e
		}
		entry, ok := texts.Lookup(key)
		if !ok {
			return fmt.Errorf("SDK localization key %q is missing", key)
		}
		result = struct {
			Key      string
			Language int32
			Entry    gametext.Entry
			Load     session.TextResult
		}{key, language, entry, report}
	case "sdk-types":
		result, err = session.LoadGlobalTypes(*lib, cat)
	case "sdk-basic-infos":
		result, err = session.LoadBasicInfos(*lib, cat)
	case "sdk-options":
		result, err = session.LoadOptions(*lib, cat)
	case "sdk-bootstrap", "sdk-pre-menu", "sdk-post-menu":
		var trace io.Writer
		if traceXML {
			trace = os.Stderr
		}
		read := session.ReadBootstrapData
		if command == "sdk-post-menu" {
			read = session.ReadPostMenuData
		} else if preMenuData || command == "sdk-pre-menu" {
			read = session.ReadPreMenuData
		}
		result, err = read(*lib, cat, lang.resolve(cat), xmlhost.CodePage(acp), trace)
	case "sdk-new-game", "sdk-map", "sdk-script":
		profile := session.Profile{AudioServer: audioServer, AutoRun: aiTurns > 0, Language: lang.resolve(cat), CodePage: xmlhost.CodePage(acp), PreMenu: preMenuData, PostMenu: command == "sdk-new-game"}
		if traceXML {
			profile.XMLTrace = os.Stderr
		}
		var client session.BootstrapClient
		var value json.RawMessage
		var activeDisplay *window.Display
		var dialogs gfc.Owner
		var finalFrame atomic.Pointer[gfc.Frame]
		var report *window.SceneReport
		var interaction *gfc.Interaction
		var actions []gfc.Invocation
		var after json.RawMessage
		if hold > 0 {
			interaction = gfc.NewInteraction()
		}
		var voiceDevices *audio.Devices
		if command == "sdk-map" || command == "sdk-new-game" {
			if command == "sdk-map" && mapName == "" {
				return errors.New("sdk-map requires --map")
			}
			var setup session.GameSetup
			if command == "sdk-new-game" {
				if setupFile == "" {
					return errors.New("sdk-new-game requires --setup")
				}
				setup, err = readGameSetup(setupFile)
				if err != nil {
					return err
				}
			}

			var world app.World
			var saved *liveSaveReport
			var autos []liveSaveReport
			var advance *gameAdvance
			var movement *session.MoveResult
			var path *session.GroupPath
			var selectionReady *bool
			var opened *session.PendingPopup
			var screens []gfc.Screen
			through := app.Game
			for _, phase := range []struct {
				on      bool
				through app.Phase
			}{
				{mapInit, app.Map}, {terrain, app.Terrain}, {elements, app.Elements}, {diplomacy, app.Diplomacy},
				{initialItems, app.InitialItems}, {finalWorld, app.Final}, {turnEntry, app.TurnEntry}, {gameStart || openPopup || saveTo != "" || aiTurns > 0 || slices > 0 || move.set || route.set, app.GameStart},
			} {
				if phase.on {
					through = phase.through
				}
			}
			request := app.NewGame{Setup: setup, MapScript: mapName, WithPlayers: roster, InspectLayout: layout, Through: through}
			run := func(rt *script.Runtime, p gamecore.Provider) error {
				if command == "sdk-map" {
					return rt.WithMap(cat, mapName, func(m session.MapSettings) error { world.Map = &m; return nil })
				}
				var err error
				owner := singlePlayerSaves{catalog: cat, rt: rt, p: p, codePage: profile.CodePage, directory: savesDir}
				request.OnAutoSave = owner.initial
				world, err = request.Start(p, rt, cat, func(w *app.World) error {
					owner.flags = w.Setup.Options
					autos = owner.autos
					if aiTurns > 0 || slices > 0 {
						if e := session.WithAutoSave(p, owner.automatic, func() error {
							var e error
							advance, e = advanceGame(p, w, slices, aiTurns)
							return e
						}); e != nil {
							return e
						}
						autos = owner.autos
					}
					if openPopup {
						var e error
						opened, e = session.OpenNextScreen(p)
						if e != nil {
							return e
						}
						if interaction != nil {
							if e = interaction.Serve(func(input gfc.Input) error {
								result, err := rt.Dispatch(input)
								if errors.Is(err, gfc.ErrRetiredScreenInput) {
									return nil
								}
								if err == nil {
									actions = append(actions, result)
								}
								return err
							}); e != nil {
								return e
							}
						}
						screens = dialogs.Snapshot().Screens()
						selectionReady, e = session.SoundSelectionState(p)
						if e != nil {
							return e
						}
					}
					if route.set {
						r, e := session.SelectedPath(p, route.x, route.y)
						if e != nil {
							return e
						}
						path = &r
					}
					if move.set {
						r, e := session.MoveSelection(p, move.x, move.y, false, false, false)
						if e != nil {
							return e
						}
						movement = &r
					}
					if saveTo != "" {
						var e error
						saved, e = owner.manual(saveTo)
						return e
					}
					return nil
				})
				return err
			}
			if command == "sdk-new-game" {
				if err := setupApplicationProfile(cat, &profile, profileFile); err != nil {
					return err
				}
				readFrame := func() *gfc.Frame {
					if f := finalFrame.Load(); f != nil {
						return f
					}
					return dialogs.Snapshot()
				}
				report, err = runOnDisplay(withWindow, cat, capturePNG, hold, readFrame, interaction, func(display *window.Display) error {
					activeDisplay = display
					_, appErr := script.WithApplication(*lib, cat, profile, func(rt *script.Runtime) error { return bindSDKControls(rt, &dialogs, display, profile.StartupProfile) },
						func(rt *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
							if err := bindDisplayProfile(context.Background(), rt, p, profileFile, activeDisplay, audioServer); err != nil {
								return err
							}
							if e := run(rt, p); e != nil {
								return e
							}
							finalFrame.Store(dialogs.Snapshot())
							return nil
						})
					return appErr
				})
			} else {
				_, err = session.WithBootstrap(*lib, cat, profile, func(p gamecore.Provider, text *gametext.Catalog) error {
					return script.WithRuntime(p, cat, func(rt *script.Runtime) error {
						if err := bindGameServices(rt, p, cat, text, profileFile, activeDisplay, nil, &dialogs); err != nil {
							return err
						}
						return run(rt, p)
					})
				})
			}
			if err != nil {
				return err
			}
			return json.NewEncoder(out).Encode(struct {
				app.World
				Saved               *liveSaveReport       `json:",omitempty"`
				AutoSaves           []liveSaveReport      `json:",omitempty"`
				Advance             *gameAdvance          `json:",omitempty"`
				Path                *session.GroupPath    `json:",omitempty"`
				Move                *session.MoveResult   `json:",omitempty"`
				Opened              *session.PendingPopup `json:",omitempty"`
				Screens             []gfc.Screen          `json:",omitempty"`
				Scene               *window.SceneReport   `json:",omitempty"`
				Actions             []gfc.Invocation      `json:",omitempty"`
				SoundSelectionReady *bool                 `json:",omitempty"`
			}{world, saved, autos, advance, path, movement, opened, screens, report, actions, selectionReady})
		}
		if command == "sdk-script" {
			client = func(p gamecore.Provider, text *gametext.Catalog) error {
				return script.WithRuntime(p, cat, func(rt *script.Runtime) error {
					if e := bindGameServices(rt, p, cat, text, profileFile, activeDisplay, voiceDevices, &dialogs); e != nil {
						return e
					}
					if e := rt.Import(module); e != nil {
						return e
					}
					var e error
					value, e = rt.ReadScalar(module, member)
					if e == nil && interaction != nil {
						e = interaction.Serve(func(input gfc.Input) error {
							observed, err := rt.Dispatch(input)
							if err == nil {
								actions = append(actions, observed)
							}
							return err
						})
					}
					if e == nil && afterMember != "" {
						after, e = rt.ReadScalar(module, afterMember)
					}
					if e == nil {
						finalFrame.Store(dialogs.Snapshot())
					}
					return e
				})
			}
		}
		readFrame := func() *gfc.Frame {
			if f := finalFrame.Load(); f != nil {
				return f
			}
			return dialogs.Snapshot()
		}
		report, err = runOnDisplay(withWindow, cat, capturePNG, hold, readFrame, interaction, func(display *window.Display) error {
			activeDisplay = display
			if voiceServer != "" {
				if profileFile == "" {
					return errors.New("--voice-server requires --profile-file")
				}
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				var e error
				voiceDevices, e = audio.DeviceInventory(ctx, voiceServer)
				if e != nil {
					return e
				}
			}
			var runErr error
			result, runErr = session.WithBootstrap(*lib, cat, profile, client)
			return runErr
		})
		if command == "sdk-script" {
			result = struct {
				Module, Member string
				Value          json.RawMessage
				Scene          *window.SceneReport `json:",omitempty"`
				Actions        []gfc.Invocation    `json:",omitempty"`
				After          json.RawMessage     `json:",omitempty"`
			}{module, member, value, report, actions, after}
		}
	default:
		return fmt.Errorf("unknown SDK command %q", command)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(result)
}

func bindSDKControls(rt *script.Runtime, owner *gfc.Owner, display *window.Display, profile *userprofile.Profile) error {
	if display == nil {
		return rt.BindSimulationTabs(owner, profile)
	}
	return rt.BindTabs(owner)
}

func bindGameServices(rt *script.Runtime, p gamecore.Provider, cat *assets.Catalog, text *gametext.Catalog, profileFile string, display *window.Display, devices *audio.Devices, tabs *gfc.Owner) error {
	if err := rt.BindAssets(cat); err != nil {
		return err
	}
	if err := bindSDKControls(rt, tabs, display, nil); err != nil {
		return err
	}
	if err := rt.BindText(text); err != nil {
		return err
	}
	return bindProfile(rt, p, profileFile, display, devices)
}

func bindDisplayProfile(ctx context.Context, rt *script.Runtime, p gamecore.Provider, profileFile string, display *window.Display, server string) error {
	var devices *audio.Devices
	if server != "" && profileFile != "" {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		var err error
		devices, err = audio.DeviceInventory(ctx, server)
		if err != nil {
			return err
		}
	}
	return bindProfile(rt, p, profileFile, display, devices)
}

func bindProfile(rt *script.Runtime, p gamecore.Provider, profileFile string, display *window.Display, devices *audio.Devices) error {
	if display != nil {
		if !display.ModeObserved {
			return errors.New("display profile requires the actual application Window mode")
		}
		if err := session.BindInitialFullscreen(p, display.WindowMode == 3 || display.WindowMode == 4); err != nil {
			return err
		}
		vp := display.ViewportMode()
		if err := rt.SetScreenSize(vp.Width, vp.Height); err != nil {
			return err
		}
		if err := rt.BindMainCameraPixels(); err != nil {
			return err
		}
	}
	if profileFile == "" {
		return nil
	}
	if live := rt.UseLiveProfile(profileFile); live != nil {
		return rt.RepublishUserProfileWithDevices(live, display, devices)
	}
	file, err := os.Open(profileFile)
	if err != nil {
		return err
	}
	profile, err := session.ReadUserProfile(p, file)
	if err = errors.Join(err, file.Close()); err != nil {
		return err
	}
	return rt.BindUserProfileWithDevices(profile, display, devices)
}
