//go:build bts319 && x5modules && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/save"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/xmlhost"
)

func init() {
	campaignRun = runCampaign
	if os.Getenv("X5_CAMPAIGN_DIR") != "" {
		inspectPortStatistics = inspectCampaignStatistics
	} else {
		inspectPrivateStatistics = verifyPrivateStatistics
	}
}

func campaignINI(bandwidth string, audio bool) ([]byte, error) {
	switch bandwidth {
	case "":
		bandwidth = "broadband"
	case "modem", "broadband":
	default:
		return nil, errors.New("campaign bandwidth must be modem or broadband")
	}
	enabled := "0"
	if audio {
		enabled = "1"
	}
	return []byte("[CONFIG]\r\nAudioEnable = " + enabled + "\r\nBandwidth = " + bandwidth + "\r\n"), nil
}

func runCampaign(args []string, out io.Writer, entry campaignEntry) error {
	if len(args) > 0 && args[0] == "sdk-tagged-init" {
		if len(args) != 5 {
			return errors.New("missing tagged setup arguments")
		}
		open, err := gamecore.CampaignProvider(args[1])
		if err != nil {
			return err
		}
		_, err = open(args[4], func(p gamecore.Provider) error {
			return session.ReadTaggedSetup(p, args[2], args[3])
		})
		return err
	}
	if len(args) == 0 || args[0] != "sdk-campaign" {
		return errors.New("unknown campaign operation")
	}
	fs := flag.NewFlagSet(args[0], flag.ContinueOnError)
	fs.SetOutput(out)
	file := fs.String("file", "", "single-player save to restore")
	verifyBudget := fs.Int64("verify-world", 0, "private save preflight byte budget")
	stock := fs.String("gamecore", "", "player's BTS provider for mods that inherit the original rules")
	menuMod := fs.String("menu-mod", "", "open this installed profile without selecting a game")
	work := fs.String("work", "", "private work directory for this session")
	width := fs.Int("width", 1280, "client width")
	height := fs.Int("height", 720, "client height")
	graphical := fs.Bool("window", false, "start the interactive player in the isolated campaign")
	menu := fs.Bool("menu", false, "show the main menu with a private copy of the input in the load browser")
	uncapped := fs.Bool("uncapped", false, "disable the application frame limit")
	noVSync := fs.Bool("no-vsync", false, "disable display synchronization")
	fps := fs.Bool("fps", false, "collect graphical frame samples in the private campaign directory")
	frames := bindFrameControls(fs, 0, "collect this many live frames in the window profile (145 with --fps alone)")
	profileFile := fs.String("profile-file", "", "initial BTS profile for the private player")
	audioServer, observeUnitSound := bindPlayerAudio(fs)
	bindPlayerFailurePolicy(fs)
	fs.String("renderer", "", "presentation backend for --window: opengl or vulkan (default vulkan)")
	initialAudio := fs.Bool("initial-audio", true, "initial AudioEnable for a new interactive profile")
	var language languageChoice
	language.bind(fs)
	bindCampaignPreferences(fs)
	bandwidth := fs.String("bandwidth", "", "initial BTS connection preference (modem or broadband)")
	hold := fs.Duration("window-hold", 0, "close the window after this interval of live play")
	to := fs.Int("to", -1, "absolute target turn for the mod's single-player autoplay")
	enable := fs.String("enable-option", "", "enable one visible game option for a private T0 start")
	savePath := fs.String("save", "", "write a new save on the target turn")
	trace := fs.Bool("xml-trace", false, "trace SDK asset and XML requests")
	var start campaignStart
	start.bind(fs)
	root, err := parseInstallationFlags(fs, args[1:])
	if err != nil {
		return err
	}
	if err := selectCampaignRenderer(fs, *graphical); err != nil {
		return err
	}
	if err := checkCampaignFailurePolicy(fs, *graphical); err != nil {
		return err
	}
	if err := start.validate(*graphical, *menu, *menuMod, *file); err != nil {
		return err
	}
	if fs.NArg() != 0 || root == "" || *work == "" || start.mod == "" && (*file == "") == (*menuMod == "") {
		return errors.New("sdk-campaign requires --civ4, --work and one of --file, --menu-mod or --start-mod")
	}
	if err := start.resolve(); err != nil {
		return err
	}
	verify := *verifyBudget != 0
	if verify && (*verifyBudget < 0 || *file == "" || *graphical || *to >= 0 || *savePath != "" || *trace || *enable != "" ||
		os.Getenv("X5_CAMPAIGN_DIR") == "" && entry.statistics == nil) {
		return errors.New("invalid private save preflight")
	}
	defaults, err := campaignDefaults(fs)
	if err != nil {
		return err
	}
	initialINI, err := campaignINI(*bandwidth, *graphical && *initialAudio)
	if err != nil {
		return err
	}
	if *menuMod != "" && (!*graphical || !*menu || *to >= 0 || *savePath != "") {
		return errors.New("--menu-mod requires an interactive menu")
	}
	if *to < -1 || *to > math.MaxInt32 {
		return errors.New("invalid campaign target turn")
	}
	if *width <= 0 || *height <= 0 || *width > math.MaxInt32 || *height > math.MaxInt32 {
		return errors.New("invalid campaign dimensions")
	}
	if err := frames.campaign(*fps); err != nil {
		return err
	}
	if *graphical {
		if !filepath.IsAbs(*profileFile) {
			return errors.New("window requires an absolute --profile-file")
		}
		if *trace || *enable != "" {
			return errors.New("--xml-trace and --enable-option are only available without a window")
		}
		if *hold < 0 || (*hold > 0 && *to >= 0) {
			return errors.New("choose one nonnegative --window-hold interval or an absolute --to turn")
		}
	} else if *profileFile != "" && !filepath.IsAbs(*profileFile) {
		return errors.New("campaign profile must be an absolute path")
	} else if language.explicit && !verify || *hold != 0 || *audioServer != "" || *observeUnitSound || *menu || frames.samples > 0 || *uncapped || *noVSync {
		return errors.New("window settings require --window")
	}
	mod := *menuMod
	if start.mod != "" {
		mod = start.mod
	}
	data := entry.snapshot
	if *file != "" {
		if data == nil {
			data, _, err = snapshotSave(*file, 256<<20)
			if err != nil {
				return err
			}
		}
		header, err := save.ReadHeader(data)
		if err != nil {
			return err
		}
		mod, err = savedProfile(header)
		if err != nil || mod == "" {
			return fmt.Errorf("invalid campaign mod %q", header.RequiredMod)
		}
	} else if name, err := save.ModName(mod); err != nil || name != mod {
		return fmt.Errorf("invalid menu mod %q", mod)
	}
	dir := *work
	returning := false
	var choice string
	if os.Getenv("X5_CAMPAIGN_DIR") == "" {

		c, err := mountPlayCatalog(root, mod, "", "", "")
		if err != nil {
			return err
		}
		selection, err := gamecore.Resolve(c)
		rules := selection.Rules
		mod = c.ModName()
		if _, tagged := gamecore.TaggedSetupImage(rules); err == nil && !*graphical && !verify && !tagged {
			err = fmt.Errorf("headless campaign requires tagged setup for %q", mod)
		}
		if err == nil && !gamecore.IsolatedCampaign(rules) && !((*graphical || verify) && c.InstalledModSettings()) {
			err = fmt.Errorf("no isolated campaign adapter for %q", mod)
		}
		if err == nil {
			err = session.CheckApplicationRules(c)
		}
		if err = errors.Join(err, c.Close()); err != nil {
			return err
		}
		err = entry.launchCampaign(fs, out, root, mod, selection.SaveKey, *file, data, *work, *savePath, *graphical)
		if verify {
			if err != nil {
				return err
			}
			return readCampaignStatistics(*work, *verifyBudget, entry.statistics)
		}
		request, ok := err.(*campaignMenuRequest)
		if !ok {
			return err
		}
		if entry.returnMenu != nil {
			return entry.returnMenu(request.mod, request.choice)
		}

		dir, err = os.MkdirTemp(*work, "menu-")
		if err != nil {
			return err
		}
		mod, returning, choice = request.mod, true, request.choice
	} else if err := checkCampaignMounts(root, mod, dir); err != nil {
		return err
	}
	dataRoot := campaignDataRoot(dir)
	docs := filepath.Join(dataRoot, "Documents")
	profileDir := filepath.Join(docs, "My Games", "Beyond the Sword")
	if err := os.MkdirAll(profileDir, 0700); err != nil {
		return err
	}
	ini := filepath.Join(profileDir, "CivilizationIV.ini")
	if err := seedCampaignINI(ini, initialINI, defaults); err != nil {
		return err
	}
	cache := filepath.Join(dir, "Cache")
	if err := os.Mkdir(cache, 0700); err != nil {
		return err
	}
	var pfl string
	local := filepath.Join(dataRoot, "local")
	if *profileFile != "" {
		pfl = filepath.Join(local, "Profiles", "Default Profile.pfl")
		if err := os.MkdirAll(filepath.Dir(pfl), 0700); err != nil {
			return err
		}
		if err := seedCampaignProfile(*profileFile, pfl); err != nil {
			return err
		}
	}
	if *graphical || verify {
		saves := filepath.Join(profileDir, "Saves", "single")
		if err := os.MkdirAll(saves, 0700); err != nil {
			return err
		}
		catalog, err := mountPlayCatalog(root, mod, ini, profileDir, docs)
		if err != nil {
			return err
		}
		selection, err := gamecore.Resolve(catalog)
		if key := os.Getenv("X5_CAMPAIGN_SAVE_KEY"); err == nil && !returning && key != "" && key != selection.SaveKey {
			err = errors.New("selected GameCore save family changed during launch")
		}
		provider := gamecore.ApplicationImage(selection.Rules, selection.Native, *stock)
		if err == nil && (verify || returning || selection.Native == "") {
			selection.Native = provider
			err = selection.CheckMenu()
		}
		if err := errors.Join(err, catalog.Close()); err != nil {
			return err
		}
		if provider == "" {
			return errors.New("campaign has no installed native GameCore")
		}
		if verify {
			opts := resumeOptions{playProfile: true, profileFile: pfl, ini: ini, language: language,
				personal: profileDir, localData: local, documents: docs}
			return writeCampaignStatistics(dir, root, mod, provider, data, *verifyBudget, opts)
		}
		play := []string{"--civ4", root, "--mod", mod, "--gamecore", provider,
			"--sdk-graphics",
			"--ini", ini, "--documents-dir", docs, "--personal-dir", profileDir, "--local-data-dir", local,
			"--profile-file", pfl, "--width", fmt.Sprint(*width), "--height", fmt.Sprint(*height),
			"--saves-dir", saves, "--replays-dir", filepath.Join(profileDir, "Replays"), "--presentation-diagnostics-dir", dir,
			"--window-hold", hold.String()}
		play = appendPlayerOverrides(play, fs)
		if *uncapped {
			play = append(play, "--uncapped")
		}
		if *noVSync {
			play = append(play, "--no-vsync")
		}
		if returning {
			if err := os.Setenv(returnToMainEnv, menuDestination(choice)); err != nil {
				return err
			}
			return runPlay(play, out)
		}
		if start.mod != "" {
			play = append(play, start.playArgs()...)
		} else if *menuMod != "" {
			if err := seedMenuSaves(saves, mod, filepath.SplitList(os.Getenv("X5_MENU_SAMPLES"))); err != nil {
				return err
			}
		} else if *menu {
			if err := importCampaignSave(filepath.Join(saves, filepath.Base(*file)), data); err != nil {
				return err
			}
		} else {
			play = append(play, "--load", *file)
		}
		if frames.samples > 0 {
			profile := filepath.Join(dir, "profile")
			if err := os.Mkdir(profile, 0700); err != nil {
				return err
			}
			play = frames.appendArgs(append(play, "--frame-profile-dir", profile))
		}
		if *to >= 0 {
			play = append(play, "--autoplay-until", fmt.Sprint(*to))
		}
		if *hold > 0 || *to >= 0 {
			play = append(play, "--capture-window", filepath.Join(dir, "view.png"))
		}
		if *savePath != "" {
			play = append(play, "--save-on-exit", *savePath)
		}
		return runPlay(play, out)
	}
	env, err := save.Decode(data, 256<<20)
	if err != nil {
		return err
	}
	h, err := save.ReadTaggedInitHeader(env.InitCore)
	if err != nil {
		return err
	}
	cat, err := assets.MountSinglePlayer(root, mod, ini, assets.UserAssets{DocumentsDirectory: docs})
	if err != nil {
		return err
	}
	defer cat.Close()
	fmt.Fprintf(out, "Bonasus campaign mod=%q work=%q\n", mod, dir)
	setup, err := inspectTaggedSetup(cat, env, h)
	if err != nil {
		return fmt.Errorf("isolated InitCore: %w", err)
	}
	fmt.Fprintf(out, "preflight r%d assets=%08x map=%q turn=%d slots=%d classes=%d types=%d\n", setup.Revision, setup.AssetChecksum, setup.MapScript, setup.GameTurn, len(setup.Slots), setup.ClassMaps, setup.TypeNames)
	var options []string
	for name, on := range setup.GameOptions {
		if on {
			options = append(options, name)
		}
	}
	sort.Strings(options)
	fmt.Fprintf(out, "saved options=%v\n", options)
	if *enable != "" {
		if _, ok := setup.GameOptions[*enable]; !ok || setup.GameTurn != 0 || setup.GameOptions["GAMEOPTION_LOCK_MODS"] {
			return fmt.Errorf("expected a known game option and an unlocked T0 start, got %q at T%d", *enable, setup.GameTurn)
		}
	}
	profile := session.Profile{Language: 0, CodePage: xmlhost.Windows1252, CampaignCache: cache, PostMenu: true}
	if err = setupApplicationProfile(cat, &profile, pfl); err != nil {
		return err
	}
	if *trace {
		profile.XMLTrace = os.Stderr
	}
	result, err := script.WithApplication("", cat, profile, func(rt *script.Runtime) error {

		tabs := &gfc.Owner{}
		if err := tabs.SetClientSize(int32(*width), int32(*height)); err != nil {
			return err
		}
		return rt.BindSimulationCanvas(tabs)
	}, func(rt *script.Runtime, p gamecore.Provider, text *gametext.Catalog) error {
		fmt.Fprintf(out, "provider=%s text=%d\n", p.ImageSHA256, text.Entries())
		return resumeCampaign(rt, p, cat, env, setup, *enable, out, func(resumed session.ResumedGame) error {
			saves := &singlePlayerSaves{
				text: text, loaded: env, catalog: cat, rt: rt, p: p,
				codePage: profile.CodePage, flags: setup.GameOptions,

				directory: filepath.Join(profileDir, "Saves", "single"), isolatedDirectory: true,
			}
			if err := os.MkdirAll(saves.directory, 0700); err != nil {
				return err
			}
			return session.WithAutoSave(p, saves.automatic, func() error {
				return runCampaignTurns(out, saves, *to, *savePath)
			})
		})
	})
	fmt.Fprintf(out, "globals opened=%t closed=%t text=%d art=%d\n", result.Globals.Opened, result.Globals.Closed, result.TextKeys, len(result.ArtFamilies))
	return err
}

func seedMenuSaves(saves, mod string, paths []string) error {
	for _, path := range paths {
		if path == "" {
			continue
		}
		data, _, err := snapshotSave(path, 256<<20)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		h, err := save.ReadHeader(data)
		if err != nil {
			return fmt.Errorf("read menu example %q: %w", path, err)
		}
		required, err := save.ModName(string(h.RequiredMod))
		if err != nil || !strings.EqualFold(required, mod) {
			continue
		}
		if err := seedCampaignFile(filepath.Join(saves, filepath.Base(path)), data); err != nil {
			return err
		}
	}
	return nil
}

func readCampaignWorld(p gamecore.Provider, env *save.Envelope, setup *taggedSetup, out io.Writer) error {
	state, err := session.RestoreTaggedInit(p, env, session.TaggedIdentity{
		Revision: setup.Revision, Bytes: setup.BytesRead, Players: len(setup.Slots), Turn: setup.GameTurn,
		Victories: setup.Victories, Options: setup.CustomMapOptions, Checksum: setup.AssetChecksum, MapScript: setup.MapScript,
		LockedAssets: setup.GameOptions["GAMEOPTION_LOCK_MODS"],
	})
	if err != nil {
		return fmt.Errorf("InitCore: %w", err)
	}
	fmt.Fprintf(out, "InitCore turn=%d humans=%d taken=%d\n", state.Turn, state.Humans, state.Taken)
	g, err := session.RestoreTaggedWorld(p)
	if err != nil {
		return fmt.Errorf("world: %w", err)
	}
	fmt.Fprintf(out, "world turn=%d elapsed=%d cities=%d bytes=%d mapRNG=%d syncRNG=%d\n", g.Turn, g.Elapsed, g.Cities, g.Bytes, g.MapSeed, g.SyncSeed)
	return nil
}

func resumeCampaign(rt *script.Runtime, p gamecore.Provider, cat *assets.Catalog, env *save.Envelope, setup *taggedSetup, enable string, out io.Writer, run func(session.ResumedGame) error) error {
	return rt.WithSavedMap(cat, setup.MapScript, func() error {
		if err := readCampaignWorld(p, env, setup, out); err != nil {
			return err
		}
		if enable != "" {
			if err := session.EnableCampaignOption(p, enable); err != nil {
				return err
			}
			setup.GameOptions[enable] = true
			fmt.Fprintf(out, "T0 enabled option=%s\n", enable)
		}
		py, err := session.RestoreSavedPython(p, rt.LoadPythonState)
		if err != nil {
			return fmt.Errorf("saved Python: %w", err)
		}
		resumed, err := session.ResumeSavedGame(p)
		if err != nil {
			return fmt.Errorf("resume: %w", err)
		}
		fmt.Fprintf(out, "resumed turn=%d player=%d localUnits=%d pythonLoaded=%t\n", resumed.Entry.Turn, resumed.Entry.ActivePlayer, len(resumed.LocalUnits), py.Called)
		return run(resumed)
	})
}

type campaignProgress struct {
	out                               io.Writer
	first                             session.TurnSlice
	target, turn, seat, updates, idle int
}

func (c *campaignProgress) ended(state session.TurnSlice) bool {
	return state.GameOver || state.HasVictory() && !c.first.HasVictory()
}

func (c *campaignProgress) begin(p gamecore.Provider, first session.TurnSlice) error {
	out, target := c.out, c.target
	c.first, c.turn, c.seat = first, first.Turn, first.LocalPlayer
	if first.Turn < 0 || target < first.Turn || target > math.MaxInt32 {
		return fmt.Errorf("invalid turn interval %d..%d", first.Turn, target)
	}
	if !first.LocalKnown || !first.LocalAlive {
		return fmt.Errorf("expected a live local player, got %+v", first)
	}
	left, err := session.AutoPlay(p, first.LocalPlayer, 0)
	if err != nil {
		return err
	}

	reseat := left > 0 && first.LocalHuman && first.HumansAlive == 1 &&
		(first.LocalTurn || first.ActiveTurns == 0 && target > first.Turn)
	if left > 0 && !reseat {
		if first.HumansAlive != 0 || first.LocalHuman || (!first.LocalTurn && first.ActiveTurns != 0) {
			return fmt.Errorf("inconsistent saved autoplay (%d turns): %+v", left, first)
		}
		if left > target-first.Turn {
			return fmt.Errorf("saved autoplay returns control at T%d, after target T%d", first.Turn+left, target)
		}
		fmt.Fprintf(out, "resuming autoplay afterLoad=%d requested=%d turn=%d\n", left, target-first.Turn, first.Turn)
	} else if !reseat && (!first.LocalHuman || first.HumansAlive != 1 || !first.LocalTurn) {
		return fmt.Errorf("cannot start autoplay without an active human seat: %+v", first)
	}
	if err = reportCampaignTurn(out, p, first, 0); err != nil {
		return err
	}
	requested := target - first.Turn

	if requested == 0 || requested == left && (!reseat || !first.LocalTurn) {
		return nil
	}
	if requested == left {

		other := 1
		if left == 1 {
			other = 2
		}
		if _, err = session.AutoPlay(p, first.LocalPlayer, other); err != nil {
			return err
		}
	}
	_, err = session.AutoPlay(p, first.LocalPlayer, requested)
	return err
}

func reportCampaignTurn(out io.Writer, p gamecore.Provider, state session.TurnSlice, updates int) error {
	rng, e := session.ReadRandomState(p)
	if e != nil {
		return e
	}
	fmt.Fprintf(out, "campaign turn=%d elapsed=%d slice=%d updates=%d player=%d localTurn=%t human=%t cities=%d units=%d worldCities=%d mapRNG=%d syncRNG=%d\n", state.Turn, state.Elapsed, state.Slice, updates, state.LocalPlayer, state.LocalTurn, state.LocalHuman, state.Cities, state.Units, state.WorldCities, rng.MapSeed, rng.SyncSeed)
	return nil
}

func (c *campaignProgress) advance(p gamecore.Provider, next session.TurnSlice) error {
	c.updates++
	first := c.first
	if next.Turn < c.turn || next.Turn > c.turn+1 || next.Turn > c.target || next.Elapsed-first.Elapsed != next.Turn-first.Turn {
		return fmt.Errorf("unexpected transition at T%d: %+v", c.turn, next)
	}
	if next.LocalPlayer != c.seat {
		if err := c.handover(p, next); err != nil {
			return err
		}
	} else if !next.LocalAlive {
		return fmt.Errorf("player %d was defeated at T%d", c.seat, next.Turn)
	}
	if next.Turn == c.turn {
		c.idle++
		if c.idle >= 10000 {
			return fmt.Errorf("no turn transition in %d updates: %+v", c.idle, next)
		}
		return nil
	}
	c.turn, c.idle = next.Turn, 0
	if err := reportCampaignTurn(c.out, p, next, c.updates); err != nil {
		return err
	}
	expected := c.target - next.Turn
	left, err := session.AutoPlay(p, c.seat, 0)
	if err != nil {
		return err
	}
	if left != expected {
		return fmt.Errorf("unexpected autoplay counter %d on T%d (expected %d)", left, next.Turn, expected)
	}
	return nil
}

func (c *campaignProgress) handover(p gamecore.Provider, next session.TurnSlice) error {
	alive, err := session.PlayerAlive(p, c.seat)
	if err != nil {
		return err
	}
	if alive || !next.LocalKnown || !next.LocalAlive || next.HumansAlive != 1 {
		return fmt.Errorf("unexpected change of seat %d (alive %t) at T%d: %+v", c.seat, alive, c.turn, next)
	}
	fmt.Fprintf(c.out, "campaign seat turn=%d defeated=%d player=%d\n", next.Turn, c.seat, next.LocalPlayer)
	c.seat = next.LocalPlayer
	if left := c.target - next.Turn; left > 0 {
		_, err = session.AutoPlay(p, c.seat, left)
	}
	return err
}

func (c *campaignProgress) finish(state session.TurnSlice) error {
	target := c.target
	if state.Turn != target || state.LocalPlayer != c.seat {
		return fmt.Errorf("stopped at T%d, expected T%d with player %d: %+v", state.Turn, target, c.seat, state)
	}
	if !state.LocalHuman || !state.LocalTurn || state.HumansAlive != 1 || state.GameOver {
		return fmt.Errorf("active single-player seat was not restored at T%d: %+v", target, state)
	}

	return nil
}

func runCampaignTurns(out io.Writer, saves *singlePlayerSaves, target int, path string) error {
	p := saves.p
	state, err := session.ReadTurnSlice(p)
	if err != nil {
		return err
	}
	first := state
	if target == -1 {
		target = first.Turn
	}

	progress := campaignProgress{out: out, target: target}
	if err = progress.begin(p, first); err != nil {
		return err
	}
	for state.Turn < target {
		if progress.ended(state) {
			return fmt.Errorf("game ended before requested turn at T%d", state.Turn)
		}
		if _, err = session.DrainMessages(p); err != nil {
			return fmt.Errorf("T%d local messages: %w", state.Turn, err)
		}
		next, e := session.UpdateGame(p)
		if e != nil {
			return fmt.Errorf("T%d slice=%d update: %w", state.Turn, state.Slice, e)
		}
		if _, err = session.TakeHUDMessages(p); err != nil {
			return err
		}

		if err = progress.advance(p, next); err != nil {
			return err
		}
		state = next
	}
	if err = progress.finish(state); err != nil {
		return err
	}
	effect, err := session.ReadLastEffect(p)
	if err != nil {
		return err
	}
	if effect != nil {
		fmt.Fprintf(out, "campaign effects=%d last=%q id=%d point=%v\n", effect.Sequence, effect.Type, effect.ID, effect.Point)
	}
	if path != "" {
		result, err := saves.writeManual(path, false)
		if err != nil {
			return fmt.Errorf("save T%d: %w", target, err)
		}
		fmt.Fprintf(out, "saved turn=%d path=%q init=%d world=%d python=%d interface=%d\n", target, path, result.InitBytes, result.WorldBytes, result.PythonBytes, result.InterfaceBytes)
	}
	return nil
}
