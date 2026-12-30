//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/gfc/theme"
	"bonasusx5/internal/playwatch"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime/debug"
	"strconv"
	"strings"
	"time"
)

type menuStart struct {
	application       *menuApplication
	snapshot          *verifiedWorld
	mapSeed, syncSeed uint32
	setup             *session.GameSetup
	row               assets.Scenario
	seats             []session.Seat
	edits             *session.ScenarioEdits
}
type scenarioPreview struct {
	Roster   *session.MenuSetup     `json:",omitempty"`
	Maps     []string               `json:",omitempty"`
	Custom   *session.ScenarioSetup `json:",omitempty"`
	Slots    int
	Authored bool
	Choices  []session.ScenarioChoice
}

func runScenarioPreview(args []string, out io.Writer) (err error) {
	f := flag.NewFlagSet("inspect-scenario", flag.ContinueOnError)
	f.SetOutput(out)
	reportFD := reportFlag(f)
	core := f.String("gamecore", "", "frozen provider")
	mod := f.String("mod", "", "active mod")
	ini := f.String("ini", "", "selected INI")
	profile := f.String("profile-file", "", "selected BTS profile for Python init")
	var language languageChoice
	language.bind(f)
	personal := f.String("personal-dir", "", "personal BTS directory")
	documents := f.String("documents-dir", "", "explicit Documents directory for original Python scripts")
	file := f.String("file", "", "WorldBuilder file")
	digest := f.String("sha256", "", "expected file SHA-256")
	custom := f.Bool("custom-scenario", false, "preview single-player scenario settings")
	civ, e := parseInstallationFlags(f, args)
	if e != nil {
		return e
	}
	if *reportFD >= 0 {
		report, e := openReportFD(*reportFD)
		if e != nil {
			return e
		}
		defer func() { err = errors.Join(err, report.Close()) }()
		out = report
	}
	if f.NArg() != 0 || *core == "" || civ == "" || *file == "" {
		return errors.New("inspect-scenario requires --gamecore, --civ4 and --file")
	}
	var pin *[32]byte
	if *digest != "" {
		raw, e := hex.DecodeString(*digest)
		if e != nil || len(raw) != 32 {
			return errors.New("invalid scenario SHA-256")
		}
		v := [32]byte(raw)
		pin = &v
	}
	c, e := mountPlayCatalog(civ, *mod, *ini, *personal, *documents)
	if e != nil {
		return e
	}
	defer c.Close()
	var result scenarioPreview
	conf, release, e := menuPreviewProfile(c, language.resolve(c), *profile)
	if e != nil {
		return e
	}
	defer release()
	_, e = script.WithApplication(*core, c, conf, func(r *script.Runtime) error { return r.BindSimulationTabs(&gfc.Owner{}, conf.StartupProfile) }, func(r *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
		m, e := r.ReadSelectedScenario(*file, pin)
		if e != nil {
			return e
		}
		if required := assets.ScenarioMod(m.Mod); required != "" && !strings.EqualFold(required, c.ModName()) {
			return fmt.Errorf("scenario requires mod %q", required)
		}
		result.Slots = m.Slots
		result.Authored = m.HasAuthoredPlayers()
		if *custom {
			view, err := session.PreviewScenarioSetup(p, t, m)
			if err != nil {
				return err
			}
			maps, err := assets.ListStagingScenarios(civ, *personal, c.ModName())
			if err != nil {
				return err
			}
			for _, row := range maps {
				result.Maps = append(result.Maps, row.Filename)
			}
			result.Custom = &view
			if !result.Authored {
				return nil
			}
		}
		result.Choices, e = session.ScenarioChoices(p, t, m)
		if e != nil || result.Custom != nil {
			return e
		}
		roster, err := session.ScenarioRoster(p, t, result.Choices)
		result.Roster = &roster
		return err
	})
	return writeMenuPreview(out, result, e)
}

type menuLabels struct {
	ui                                                                                                                                                                gametext.InterfaceText
	None                                                                                                                                                              string
	MapCaption, Open, ProfileTitle, Cancel                                                                                                                            string
	Details, DefaultName                                                                                                                                              string
	IdentityKinds                                                                                                                                                     [2]string
	FieldPrompts                                                                                                                                                      [2]string
	NameFields                                                                                                                                                        [4]string
	FinalSetup                                                                                                                                                        string
	Settings                                                                                                                                                          string
	Axes                                                                                                                                                              [5]string
	Random, Exit, Back, Next, SelectA, Maps, Civs, SelectCiv, LeadersTitle, RandomCivHelp, AI, Launch, CustomTitle, WorldSetup, WorldSize, Climate, SeaLevel, Options string
}
type scenarioChoices struct {
	files []assets.Scenario
	rows  []window.ChoiceRow
}

type scenarioList struct {
	scenarioChoices
	contentTitle      string
	scenePath         string
	sceneErr          error
	cursor            *session.CursorArt
	font              theme.FontFace
	mainStart         theme.MainStartTheme
	mapSeed, syncSeed uint32
	language          int32
	labels            menuLabels
	branches          map[int][]window.ChoiceRow
}

func readScenarioList(c *assets.Catalog, civ, mod, personal string, language int32, input *session.InputState, p gamecore.Provider, t *gametext.Catalog) (list scenarioList, err error) {
	list.files, err = assets.ListScenarios(civ, personal, mod)
	if err != nil {
		return list, err
	}
	list.language = language
	list.mapSeed, list.syncSeed = startSeeds(c)
	list.cursor = input.Cursor()
	source, entry, e := session.ThemeSource(p)
	if e != nil {
		return list, e
	}
	styles, e := theme.Load(source, entry)
	if e != nil {
		return list, e
	}
	list.font, e = styles.NormalFont()
	if e != nil {
		return list, e
	}
	list.mainStart, e = styles.MainStart()
	if e != nil {
		return list, e
	}
	return localizedScenarioList(list, c, p, t)
}

func localizedScenarioList(list scenarioList, c *assets.Catalog, p gamecore.Provider, t *gametext.Catalog) (scenarioList, error) {
	var e, err error
	list.labels.ui = t.InterfaceText()
	for _, v := range []struct {
		k   string
		out *string
	}{{"RANDOM", &list.labels.Random}, {"EXIT_GAME", &list.labels.Exit}, {"GO_BACK", &list.labels.Back}, {"OK", &list.labels.Next}, {"NONE", &list.labels.None}, {"OPTIONS", &list.labels.Options}, {"SETTINGS", &list.labels.Settings}, {"SELECT_A", &list.labels.SelectA}, {"SELECT_A_MAP", &list.labels.Maps}, {"CHOOSE_CIVILIZATION", &list.labels.Civs}, {"SELECT_A_CIV", &list.labels.SelectCiv}, {"LEADERS_TITLE", &list.labels.LeadersTitle}, {"AI", &list.labels.AI}, {"LAUNCH", &list.labels.Launch}} {
		s, e := t.Plain("TXT_KEY_MAIN_MENU_" + v.k)
		if e != nil {
			return list, e
		}
		*v.out = s
	}
	list.labels.RandomCivHelp, e = t.Plain("TXT_KEY_CIV_SELECT_RANDOM_CIV")
	if e != nil {
		return list, e
	}
	for _, field := range []struct {
		key string
		dst *string
	}{
		{"SELECT_A_DIFFICULTY", &list.labels.FieldPrompts[0]}, {"SELECT_GAME_SPEED", &list.labels.FieldPrompts[1]},
		{"SELECT_WORLD_SETUP", &list.labels.WorldSetup}, {"SELECT_WORLD_SIZE_TITLE", &list.labels.WorldSize},
		{"SELECT_CLIMATE_TITLE", &list.labels.Climate}, {"SELECT_SEALEVEL_TITLE", &list.labels.SeaLevel},
	} {
		*field.dst, err = t.Plain("TXT_KEY_MAIN_MENU_" + field.key)
		if err != nil {
			return list, err
		}
	}
	for i, key := range []string{"SIZE", "CLIMATE", "SEALEVEL", "ERA", "SPEED"} {
		list.labels.Axes[i], err = t.Plain("TXT_KEY_MENU_" + key)
		if err != nil {
			return list, err
		}
	}
	for i, key := range []string{"LEADER_NAME", "CIV_DESC", "CIV_SHORT_DESC", "CIV_ADJ"} {
		list.labels.NameFields[i], err = t.Plain("TXT_KEY_MENU_" + key)
		if err != nil {
			return list, err
		}
	}
	for _, field := range []struct {
		key string
		dst *string
	}{
		{"TXT_KEY_MENU_MAP", &list.labels.MapCaption},
		{"TXT_KEY_MENU_LEADER_TYPE", &list.labels.IdentityKinds[0]}, {"TXT_KEY_MENU_CIV_TYPE", &list.labels.IdentityKinds[1]},
		{"TXT_KEY_MAIN_MENU_OPEN", &list.labels.Open},
		{"TXT_KEY_MAIN_MENU_PLAYER_DETAILS_TITLE", &list.labels.ProfileTitle},
		{"TXT_KEY_POPUP_CANCEL", &list.labels.Cancel},
	} {
		*field.dst, err = t.Plain(field.key)
		if err != nil {
			return list, err
		}
	}
	list.labels.Details, err = t.Plain("TXT_KEY_MENU_YOUR_DETAILS")
	if err != nil {
		return list, err
	}
	list.labels.DefaultName, err = t.Plain("TXT_KEY_MAIN_MENU_DETAILS_DEFAULT")
	if err != nil {
		return list, err
	}
	list.labels.FinalSetup, err = t.Plain("TXT_KEY_MENU_FINAL_SETUP")
	if err != nil {
		return list, err
	}
	list.labels.CustomTitle, err = t.Plain("TXT_KEY_CUSTOM_GAME_TITLE")
	if err != nil {
		return list, err
	}
	list.contentTitle, err = t.Plain("CHANGED_TXT_KEY_MAIN_MENU_WARLORS")
	if err != nil {
		return list, err
	}
	list.branches = make(map[int][]window.ChoiceRow, len(menuBranches))
	for stage := range menuBranches {
		rows, err := navigationRows(stage, c.ModName(), t.Plain)
		if err != nil {
			return list, err
		}
		list.branches[stage] = rows
	}
	list.rows, err = scenarioMenuRows(list.files, false, p, t)
	return list, err
}

func readExpansionChoices(civ, personal, mod string, p gamecore.Provider, t *gametext.Catalog) (choices scenarioChoices, err error) {
	choices.files, err = assets.ListExpansionContent(civ, personal, mod)
	if err == nil {
		choices.rows, err = scenarioMenuRows(choices.files, true, p, t)
	}
	return choices, err
}

func scenarioKey(stage int, row assets.Scenario) string {
	key := sha256.Sum256([]byte(row.Mod + "\x00" + row.Filename + "\x00" + string(row.SHA256[:])))
	return fmt.Sprintf("%d:%x", stage, key)
}

func (choices scenarioChoices) needsProfiles(mod string) bool {
	for _, file := range choices.files {
		if file.Mod != "" && !strings.EqualFold(file.Mod, mod) {
			return true
		}
	}
	return false
}

func (choices scenarioChoices) bindProfiles(mod string, hasMap bool, libraries []modLibrary, pending string, stage int) int {
	ready := make(map[string]bool, len(libraries))
	for _, library := range libraries {
		ready[strings.ToLower(library.rules.Name)] = library.err == nil && library.Ready()
	}
	resume := -1
	for i, row := range choices.files {
		local := row.Mod == "" || strings.EqualFold(row.Mod, mod)
		if local {
			choices.rows[i].Disabled = row.Random && !hasMap
		} else {
			choices.rows[i].Disabled = !ready[strings.ToLower(row.Mod)]
		}
		if pending != "" && local && !choices.rows[i].Disabled && scenarioKey(stage, row) == pending {
			resume = i
		}
	}
	return resume
}

func scenarioMenuRows(files []assets.Scenario, content bool, p gamecore.Provider, t *gametext.Catalog) ([]window.ChoiceRow, error) {
	worlds, e := session.ScenarioWorldNames(p, t)
	if e != nil {
		return nil, e
	}
	var rows []window.ChoiceRow
	for _, row := range files {
		var paragraphs []string
		for _, part := range []struct{ key, arg string }{{"TXT_KEY_WB_SIZE_TAG", worlds[row.WorldSize]}, {"", row.Description}, {"TXT_KEY_MOD_FOLDER_TAG", row.ModFolder}} {
			if part.arg == "" {
				continue
			}
			var s string
			var e error
			if part.key != "" {
				s, e = t.Format(part.key, []gametext.Argument{{IsText: true, Text: part.arg}})
			} else {
				s, e = t.Plain(part.arg)
			}
			if e != nil {
				return nil, e
			}
			paragraphs = append(paragraphs, s)
		}
		label := row.Label
		if content && label != row.Filename {
			key := "TXT_KEY_MAIN_MENU_BTS_SCENARIO"
			if row.Random {
				key = "TXT_KEY_MAIN_MENU_BTS_MOD"
			}
			category, e := t.Plain(key)
			if e != nil {
				return nil, e
			}
			label = strings.TrimSuffix(row.Filename, filepath.Ext(row.Filename)) + " (" + category + ")"
		}
		rows = append(rows, window.ChoiceRow{Label: label, Title: row.Filename, Value: row.Filename, Detail: strings.Join(paragraphs, "\n")})
	}
	return rows, nil
}

func menuWork[T any](w *window.Window, work func(context.Context) (T, error)) (T, error) {
	return menuWorkWithText(w, nil, work)
}

func menuWorkWithText[T any](w *window.Window, widths <-chan textWidthQuery, work func(context.Context) (T, error)) (T, error) {
	return menuWorkWithGeometry(w, w.Step, widths, nil, nil, work)
}

func menuWorkWithGeometry[T any](w *window.Window, pump func() (bool, error), widths <-chan textWidthQuery, geometry <-chan geometryRequest, answerGeometry func(geometryRequest, bool), work func(context.Context) (T, error)) (T, error) {
	defer playwatch.Display.Enter(playwatch.MenuTask).Leave()
	ctx, cancel := context.WithCancel(context.Background())
	type result struct {
		v T
		e error
	}
	done := make(chan result, 1)
	go func(out chan<- result) { v, e := work(ctx); out <- result{v, e} }(done)

	defer func() {
		cancel()
		for done != nil {
			select {
			case <-done:
				done = nil
			case q := <-widths:
				q.answer(w)
			case request := <-geometry:
				answerGeometry(request, true)
			}
		}
	}()
	tick := time.NewTicker(time.Second / 60)
	defer tick.Stop()
	for {
		select {
		case r := <-done:
			done = nil
			return r.v, r.e
		case q := <-widths:
			q.answer(w)
		case request := <-geometry:
			answerGeometry(request, false)
		case <-tick.C:
			closed, e := pump()
			if e != nil || closed {
				var zero T
				if e != nil {
					return zero, e
				}
				return zero, window.ErrClosed
			}
		}
	}
}

func (meta *scenarioPreview) seatPage(l menuLabels, computer bool) (window.ChoicePage, []session.ScenarioChoice, error) {
	menu := meta.Roster
	if meta.Custom != nil {
		menu = &meta.Custom.Menu
	}
	if menu == nil {
		return window.ChoicePage{}, nil, errors.New("missing scenario leader catalog")
	}
	page := window.ChoicePage{Title: l.SelectCiv, Back: l.Back, Accept: l.Next,
		Leaders: &window.MenuLeaders{Title: l.LeadersTitle}}
	if computer {
		page.Title = l.AI
		page.Rows = append(page.Rows, window.ChoiceRow{Label: l.Launch})
		page.Leaders.Rows = append(page.Leaders.Rows, []window.ChoiceRow{leaderChoice(menu, "", l.Launch)})
	}
	var choices []session.ScenarioChoice
	byCiv := make(map[string]int)
	for _, v := range meta.Choices {
		if computer && !v.Computer || !computer && !v.Human {
			continue
		}

		index, found := byCiv[v.Civilization]
		if meta.Authored || !found {
			index = len(page.Rows)
			byCiv[v.Civilization] = index
			choices = append(choices, v)
			page.Rows = append(page.Rows, window.ChoiceRow{Label: v.CivLabel, Title: v.CivLabel, Value: v.Civilization, Detail: menu.CivilizationHelp[v.Civilization]})
			page.Leaders.Rows = append(page.Leaders.Rows, nil)
		}
		leaders := page.Leaders.Rows[index]
		page.Leaders.Rows[index] = append(leaders, leaderChoice(menu, v.Leader, v.LeaderLabel))
	}
	if len(page.Rows) == 0 {
		return window.ChoicePage{}, nil, errors.New("scenario offers no playable civilization")
	}
	return page, choices, nil
}

func chooseSeats(w *window.Window, l menuLabels, menu *window.MainStart, meta scenarioPreview, explicit, trace bool) (slot int, seats []session.Seat, back bool, err error) {
	if !meta.Authored && explicit {
		return -1, nil, false, nil
	}
	for {
		computer := !meta.Authored && len(seats) > 0
		page, choices, e := meta.seatPage(l, computer)
		if e != nil {
			return -1, nil, false, e
		}
		page, err = menu.CivilizationSelector(page)
		if err != nil {
			return -1, nil, false, err
		}
		page.Ready = func() { fmt.Fprintf(os.Stderr, "Scenario menu seats ready: %d choices\n", len(choices)) }
		i, e := chooseMap(w, page, trace)
		if e != nil {
			return -1, nil, false, e
		}
		if i < 0 {
			if len(seats) == 0 {
				return -1, nil, true, nil
			}
			seats = seats[:len(seats)-1]
			continue
		}
		if computer {
			if i == 0 {
				return 0, seats, false, nil
			}
			i--
		}
		v := choices[i]
		if meta.Authored {
			return v.Slot, nil, false, nil
		}
		v.Leader = page.Leaders.Selected
		seats = append(seats, session.Seat{Slot: len(seats), Civilization: v.Civilization, Leader: v.Leader, Human: !computer})
		if len(seats) == meta.Slots {
			return 0, seats, false, nil
		}
	}
}

func runScenarioMenu(loader playLoader, personal, directory string, language languageChoice, cfg window.Config, out io.Writer, diagnostics *playDiagnostics) error {
	f, civ, mod, ini := loader.flags, loader.installation, loader.mod, loader.ini
	c, e := mountPlayCatalog(civ, mod, ini, personal, loader.documentsDirectory())
	if e != nil {
		return e
	}
	defer c.Close()
	if documents := c.DocumentsDirectory(); documents != "" {
		if e := f.Set("documents-dir", documents); e != nil {
			return e
		}
	}
	crtInput, e := loadApplicationCRTInput(c, f.Lookup("windows-nls-dir").Value.String())
	if e != nil {
		return e
	}
	profile, e := playProfileFile(c, f.Lookup("profile-file").Value.String(), f.Lookup("local-data-dir").Value.String(), personal, ini)
	if e != nil {
		return e
	}
	cfg, e = playWindowConfig(f, c, profile, cfg)
	if e != nil {
		return e
	}
	if isolated, err := needsIsolatedPlayer(c); err != nil {
		return err
	} else if isolated {
		return runIsolatedPlayer(loader, c, profile, cfg, language.resolve(c), nil, nil, out)
	}
	player := mountedPlayer{loader: loader, catalog: c, crt: crtInput, profile: profile, personal: personal, directory: directory, language: language.resolve(c), out: out, diagnostics: diagnostics}
	return player.run(cfg, nil)
}

type directWorld struct {
	link     *worldLink
	verified bool
	run      func(*window.Window, *menuApplication) error
}

type mountedPlayer struct {
	loader                       playLoader
	catalog                      *assets.Catalog
	crt                          *session.CRTProcessInput
	profile, personal, directory string
	language                     int32
	out                          io.Writer
	diagnostics                  *playDiagnostics
}

func (m mountedPlayer) run(cfg window.Config, first *directWorld) error {
	return menuExitError(withPresentationScene(cfg, func(w *window.Window) error {
		return m.present(w, first)
	}))
}

func (m mountedPlayer) present(w *window.Window, first *directWorld) (menuErr error) {
	loader, c, crtInput := m.loader, m.catalog, m.crt
	f, core, civ, mod, ini := loader.flags, loader.provider, loader.installation, loader.mod, loader.ini
	personal, directory, profile, languageID := m.personal, m.directory, m.profile, m.language
	out, diagnostics := m.out, m.diagnostics
	destination := os.Getenv(returnToMainEnv)
	skipIntro := destination == "1" || scenarioStage(destination) != 0
	os.Unsetenv(returnToMainEnv)
	var startup window.LoadingBackground
	if first == nil && !skipIntro {
		if err := startup.ShowInitialization(w, c); err != nil {
			fmt.Fprintf(os.Stderr, "Startup card unavailable: %v\n", err)
		}
		defer func() { menuErr = errors.Join(menuErr, startup.Close()) }()
	}
	saved, e := startupProfile(profile)
	if e != nil {
		return e
	}
	sources, e := c.MapSources()
	if e != nil {
		return e
	}
	prepareMaps := func(language int32) *setupPreview {
		if len(sources) == 0 {
			return nil
		}
		args := []string{"inspect-setup", "--play-now-options", "--language", strconv.Itoa(int(language)), "--gamecore", core, "--civ4", civ, "--mod", mod, "--ini", ini, "--personal-dir", personal, "--profile-file", profile}
		if documents := c.DocumentsDirectory(); documents != "" {
			args = append(args, "--documents-dir", documents)
		}
		return startSetupPreview(args)
	}

	var preview *setupPreview
	if first == nil {
		preview = prepareMaps(languageID)
	}
	defer func() { preview.close() }()
	resident, e := startPlayerApplication(w, core, c, crtInput, saved, languageID, f.Lookup("audio-server").Value.String(), f.Lookup("observe-unit-sound").Value.String() == "true", diagnostics, first)
	if e != nil {
		return e
	}
	resident.observe = f.Lookup("window-hold").Value.String() != "0s"
	resident.link.pacing.noVSync = f.Lookup("no-vsync").Value.String() == "true"
	defer func() { menuErr = errors.Join(menuErr, resident.close(w)) }()
	show := func(afterWorld bool) error {
		defer playwatch.Screen.Enter(playwatch.Menu).Leave()
		returning := skipIntro || afterWorld

		pump := w.Step
		if returning {
			pump = func() (bool, error) { return false, w.PollInput() }
		}
		var index int32
		if saved != nil {
			index = saved.MainMenu
		}
		list, e := menuWorkWithGeometry(w, pump, resident.link.textWidths, nil, nil, func(context.Context) (scenarioList, error) {

			if afterWorld {
				debug.FreeOSMemory()
			}
			var list scenarioList
			err := resident.call(func(_ *script.Runtime, p gamecore.Provider, t *gametext.Catalog) (err error) {
				list, err = readScenarioList(c, civ, mod, personal, languageID, &resident.link.input, p, t)
				if err != nil {
					return err
				}
				banks, err := session.CaptionGameFonts(p)
				if err != nil {
					return err
				}

				resident.link.gameFonts.Store(banks)
				resident.link.font.Store(&list.font)
				list.scenePath, list.sceneErr = session.MainMenuScene(p, index)
				return nil
			})
			return list, err
		})
		if e != nil {
			return e
		}
		if e = w.SetEngineSettings(resident.link.engine.Load()); e != nil {
			return e
		}
		font, e := w.UseGameCaptionFont(list.font, resident.link.gameFonts.Load())
		if e != nil {
			return e
		}
		if v := list.cursor; v != nil {
			if _, e = w.ApplyCursor(v.Index, v.Type, v.Path); e != nil {
				return e
			}
		}
		line, e := json.Marshal(font)
		if e != nil {
			return e
		}
		fmt.Fprintf(os.Stderr, "Menu caption font %s\n", line)
		if !returning {
			if e = startup.Close(); e != nil {
				return e
			}
			if e = w.Clear(17, 28, 40); e != nil {
				return e
			}
		}
		if !returning && c.ModName() == "" {
			if e := resident.intro(w, profile); e != nil {
				return e
			}
		}
		_, e = menuWorkWithGeometry(w, pump, resident.link.textWidths, nil, nil, func(context.Context) (struct{}, error) {
			return struct{}{}, resident.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
				return session.EnterMainSoundtrack(p, saved)
			})
		})
		if e != nil {
			fmt.Fprintf(os.Stderr, "Menu soundtrack unavailable: %v\n", e)
		}
		if list.sceneErr == nil {
			list.sceneErr = w.OpenMenuScene(list.scenePath)
		}
		if list.sceneErr != nil {
			fmt.Fprintf(os.Stderr, "Menu scene %q unavailable: %v\n", list.scenePath, list.sceneErr)
		} else {
			fmt.Fprintf(os.Stderr, "Menu scene ready: %s\n", list.scenePath)
		}
		defer w.CloseMenuScene()
		startMenu, e := w.NewMainStart(list.mainStart, list.font)
		if e != nil {
			return e
		}
		list.mainStart = theme.MainStartTheme{}
		defer startMenu.Close()
		startMenu.PlaySound = resident.playMenuSound
		if name := c.ModName(); name != "" {
			if e := startMenu.ShowModCaption(w, name); e != nil {
				return e
			}
		}

		launch := func(active string, args []string, selected *menuStart) error {
			preview.close()
			startMenu.Close()
			if !strings.EqualFold(active, mod) {
				w.CloseMenuScene()
				return restartMenuProfile(args, selected)
			}
			w.FreezeMenuScene()
			selected.application = resident
			return runWorldIn(args, out, true, w, selected, diagnostics)
		}
		l := list.labels
		stage := 0
		if c.SinglePlayerOnly() || scenarioStage(destination) != 0 {
			stage = 1
		}
		var scenarioAt, contentAt, customScenarioAt int
		var content *scenarioChoices
		var custom *customPreview
		generated := func(simple bool) (bool, error) {
			name, setup, err := chooseGenerated(w, l, startMenu, *custom, resident, simple, f.Lookup("window-hold").Value.String() != "0s")
			if err != nil {
				return false, err
			}
			if setup == nil {
				return false, nil
			}
			world, climate, sea := setup.World, setup.Climate, setup.SeaLevel
			if signed := setup.WorldSettings; signed != nil {
				catalogName := func(field session.SetupField, id int32) string {
					if id == -1 {
						return l.Random
					}
					return field.Values[id].Type
				}
				world = catalogName(custom.Setup.World, signed.World)
				climate = catalogName(custom.Setup.Climate, signed.Climate)
				sea = catalogName(custom.Setup.SeaLevel, signed.SeaLevel)
			}
			fmt.Fprintf(os.Stderr, "Custom menu starting %s: %s, %s, %s, %s, %s, %d players\n", name, world, climate, sea, setup.Era, setup.Speed, len(setup.Seats))
			return true, launch(mod, menuPlayArgs(f, list.language, mod, "--map", name), &menuStart{setup: setup, mapSeed: list.mapSeed, syncSeed: list.syncSeed})
		}

		for {
			switch stage {
			case 0, 1, 3, 4:
				if stage == 1 && custom == nil {
					maps, err := preview.await(w)
					if maps == nil {
						return err
					}
					if err != nil {

						fmt.Fprintf(os.Stderr, "Map preview failed: %v\n", err)
						maps = &customPreview{}
					}
					for _, m := range maps.Maps {
						if m.Error != "" {
							fmt.Fprintf(os.Stderr, "Map %s unavailable: %s\n", m.Name, m.Error)
						}
					}
					custom = maps
					list.bindSinglePlayer(custom, c.AllowsCustomScenario())
					if next := scenarioStage(destination); next != 0 {
						if next != customScenarioStage || c.AllowsCustomScenario() {
							stage = next
							continue
						}
						destination = ""
					}
				}
				page := window.ChoicePage{MainStart: startMenu, Rows: list.branches[stage], Back: l.Back}
				if stage == 0 {
					page.Back = l.Exit
				}
				if f.Lookup("window-hold").Value.String() != "0s" {
					page.Mapped = func(bounds window.MainStartBounds) {
						data, _ := json.Marshal(bounds)
						fmt.Fprintf(os.Stderr, "MainStart controls %d %s\n", stage, data)
					}
				}
				page.Ready = func() { fmt.Fprintf(os.Stderr, "Scenario menu navigation ready: %d\n", stage) }
				if f.Lookup("window-hold").Value.String() != "0s" {
					page.PointedRow = func(row int) { fmt.Fprintf(os.Stderr, "Mapped menu row %d %d\n", stage, row) }
				}
				phase := playwatch.MenuChoice
				if stage == 0 {
					phase = playwatch.MainMenu
				}
				scope := playwatch.Screen.Enter(phase)
				i, e := w.Choose(page)
				scope.Leave()
				if e != nil {
					return e
				}
				if i < 0 {
					if stage == 0 {
						return nil
					}
					stage = 0
					continue
				}
				action := page.Rows[i].Value
				switch action {
				case "TXT_KEY_MAIN_MENU_UNLOAD_MOD":

					return &menuProfileChange{args: menuPlayArgs(f, list.language, "")}
				case "TXT_KEY_MAIN_MENU_MULTIPLAYER":
					stage = 4
					continue
				case "TXT_KEY_MAIN_MENU_SINGLE_PLAYER":
					stage = 1
					continue
				case "CHANGED_TXT_KEY_MAIN_MENU_WARLORS":
					stage = 5
					continue
				case "TXT_KEY_MAIN_MENU_CUSTOM_SCENARIO":
					stage = customScenarioStage
					continue
				case "TXT_KEY_MAIN_MENU_SCENARIO":
					stage = 2
					continue
				case "TXT_KEY_OPTIONS_TITLE":
					if e := resident.showScript(w, profile, f.Lookup("audio-server").Value.String(), (*script.Runtime).ShowOptions); e != nil {
						return e
					}
					previous := list.language
					if e := resident.call(func(_ *script.Runtime, p gamecore.Provider, text *gametext.Catalog) error {
						language, e := session.ApplicationLanguage(p)
						if e != nil || language == previous {
							return e
						}
						list.language = language
						list, e = localizedScenarioList(list, c, p, text)
						return e
					}); e != nil {
						return e
					}
					if previous != list.language {
						l = list.labels
						content = nil
						custom = nil
						preview.close()
						preview = prepareMaps(list.language)
					}
					continue
				case "TXT_KEY_MAIN_MENU_CIVILOPEDIA":
					if e := resident.showScript(w, profile, "", (*script.Runtime).ShowCivilopedia); e != nil {
						return e
					}
					continue
				case "TXT_KEY_MAIN_MENU_ADVANCED":
					stage = 3
					continue
				case "TXT_KEY_MAIN_MENU_LOAD_MOD":
					target, accepted, err := chooseMod(w, startMenu, loader, c, personal, page.Rows[i].Label, l)
					if err != nil {
						return err
					}

					if !accepted {
						continue
					}
					reload := !strings.EqualFold(target, c.ModName())
					if !reload && target != "" && os.Getenv("X5_CAMPAIGN_DIR") != "" {

						_, rules, native, e := gamecore.MountedFiles(c)
						if e != nil {
							return e
						}
						reload = gamecore.IsolatedCampaign(rules) && native != loader.provider
					}
					if reload {
						return &menuProfileChange{args: menuPlayArgs(f, list.language, target), mod: target}
					}
					stage = 0
					continue
				case "TXT_KEY_MAIN_MENU_UPDATES":
					if exit, e := checkUpdates(w, page, page.Rows[i].Label, l); e != nil || exit {
						return e
					}
					continue
				case "TXT_KEY_MAIN_MENU_ABOUT_THIS_BUILD":
					if e := resident.about(w, page, c, l); e != nil {
						return e
					}
					continue
				case "TXT_KEY_MAIN_MENU_CREDITS":
					if e := resident.credits(w, startMenu, civ, l.Back); e != nil {
						return e
					}
					continue
				case "TXT_KEY_MAIN_MENU_HALL_OF_FAME":
					dir, e := playReplayDirectory(f.Lookup("replays-dir").Value.String(), personal)
					if e != nil {
						return e
					}
					if e = resident.hall(w, dir, profile); e != nil {
						return e
					}
					continue
				case "TXT_KEY_MAIN_MENU_LOAD_GAME":
					startDir, err := menuSaveDirectory(f, personal, directory)
					if err != nil {
						return err
					}
					next, err := chooseSavedWorld(w, resident, loader, startDir)
					if err != nil {
						return err
					}
					if next == nil {
						continue
					}
					defer next.file.Close()
					fmt.Fprintf(os.Stderr, "Load menu starting %s (mod=%q)\n", next.path, next.mod)
					return launch(next.mod, menuPlayArgs(f, list.language, next.mod, "--load", next.path), &menuStart{snapshot: next})
				case "TXT_KEY_MAIN_MENU_PLAY_NOW", "TXT_KEY_MAIN_MENU_CUSTOM_GAME":
					exit, err := generated(action == "TXT_KEY_MAIN_MENU_PLAY_NOW")
					if err != nil || exit {
						return err
					}
					continue
				}
				return fmt.Errorf("unavailable MainStart action %s", action)
			case 2, 5, customScenarioStage:
				choices, at, title := &list.scenarioChoices, &scenarioAt, l.Maps
				if stage == customScenarioStage {
					at = &customScenarioAt
				}
				if stage == 5 {
					if content == nil {
						v, err := menuWorkWithText(w, resident.link.textWidths, func(context.Context) (scenarioChoices, error) {
							var value scenarioChoices
							e := resident.call(func(_ *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
								var err error
								value, err = readExpansionChoices(civ, personal, mod, p, t)
								return err
							})
							return value, e
						})
						if err != nil {
							return err
						}
						content = &v
					}
					choices, at, title = content, &contentAt, list.contentTitle
				}
				var libraries []modLibrary
				if choices.needsProfiles(mod) {
					libraries, e = menuWork(w, func(ctx context.Context) ([]modLibrary, error) {
						return inspectModLibraries(ctx, loader, personal, c.ApplicationExecutable() != "")
					})
					if e != nil {
						return e
					}
				}
				i := choices.bindProfiles(mod, custom.hasMap(true), libraries, destination, stage)
				destination = ""
				page := window.ChoicePage{MapSelector: startMenu, Picker: resident.worldPicker(), MapDescription: true, MapDetailsOnly: stage == 5, Title: title, Back: l.Back, Accept: l.Next, Rows: choices.rows, Selected: *at}
				page.Ready = func() {
					if stage == 5 {
						fmt.Fprintf(os.Stderr, "Expansion content ready: %d rows\n", len(choices.rows))
						return
					}
					fmt.Fprintf(os.Stderr, "Scenario menu maps ready: %d rows\n", len(choices.rows))
				}
				if i < 0 {
					i, e = chooseMap(w, page, f.Lookup("window-hold").Value.String() != "0s")
					if e != nil {
						return e
					}
				}
				if i < 0 {
					stage = 1
					continue
				}
				*at = i
				row := choices.files[i]
				if choices.rows[i].Disabled {
					continue
				}
				if row.Mod != "" && !strings.EqualFold(row.Mod, mod) {
					return &menuProfileChange{args: menuPlayArgs(f, list.language, row.Mod), mod: row.Mod, choice: scenarioKey(stage, row)}
				}
				active := mod
				if row.Mod != "" {
					active = row.Mod
				}
				if row.Random {
					exit, err := generated(true)
					if err != nil || exit {
						return err
					}

					stage = 1
					continue
				}
				meta, e := menuWork(w, func(ctx context.Context) (m scenarioPreview, err error) {
					args := []string{"inspect-scenario", "--language", strconv.Itoa(int(list.language)), "--gamecore", core, "--civ4", civ, "--mod", active, "--ini", ini, "--personal-dir", personal, "--profile-file", profile, "--file", row.Path, "--sha256", fmt.Sprintf("%x", row.SHA256)}
					if documents := c.DocumentsDirectory(); documents != "" {
						args = append(args, "--documents-dir", documents)
					}
					if stage == customScenarioStage {
						args = append(args, "--custom-scenario")
					}
					return menuPreview[scenarioPreview](ctx, args)
				})
				if errors.Is(e, window.ErrClosed) {
					return e
				}
				if e != nil {

					fmt.Fprintln(os.Stderr, e)
					message := e.Error()
					var failure *previewFailure
					if errors.As(e, &failure) {
						message = failure.Reason
					}
					_, closed := w.Choose(window.ChoicePage{MenuPanel: startMenu, Title: row.Filename, Back: l.Back, Message: message})
					if closed != nil {
						return closed
					}
					continue
				}
				trace := f.Lookup("window-hold").Value.String() != "0s"
				var slot int
				var seats []session.Seat
				var edits *session.ScenarioEdits
				var back bool
				switch {
				case stage == customScenarioStage && !meta.Authored:
					slot = 0
				case stage == customScenarioStage && len(meta.Choices) == 1:
					slot = meta.Choices[0].Slot
				default:
					slot, seats, back, e = chooseSeats(w, l, startMenu, meta, f.Lookup("setup").Value.String() != "", trace)
					if e != nil {
						return e
					}
					if back {
						continue
					}
				}
				if stage == customScenarioStage {
					seats, edits, back, e = chooseCustomScenario(w, l, startMenu, meta, slot, row.Filename, trace)
					if e != nil {
						return e
					}
					if back {
						stage = 1
						continue
					}
				}
				args := menuPlayArgs(f, list.language, active, "--scenario", row.Path, "--scenario-slot", strconv.Itoa(slot))
				fmt.Fprintf(os.Stderr, "Scenario menu starting %s (mod=%q, slot=%d, sha256=%x)\n", row.Filename, active, slot, row.SHA256)
				return launch(active, args, &menuStart{row: row, seats: seats, edits: edits, mapSeed: list.mapSeed, syncSeed: list.syncSeed})
			}
		}
	}
	var reload *verifiedWorld
	var afterWorld bool
	for {
		var err error
		switch {
		case first != nil:
			err = first.run(w, resident)
			first = nil
		case reload != nil:

			fmt.Fprintf(os.Stderr, "Loading verified game in current application %s\n", reload.path)
			args := menuPlayArgs(f, languageID, reload.mod, "--load", reload.path)
			err = runWorldIn(args, out, true, w, &menuStart{application: resident, snapshot: reload}, diagnostics)
			err = errors.Join(err, reload.file.Close())
			reload = nil
		default:
			err = show(afterWorld)
		}
		transition := residentTransition(err)
		if transition == nil {
			return err
		}
		if e := w.EndWorldScreens(resident.link.overlay.controls.Snapshot()); e != nil {
			return errors.Join(err, e)
		}
		resident.link.beginCycle()
		resident.link.pacing.noVSync = f.Lookup("no-vsync").Value.String() == "true"
		resident.link.view.Publish(presentation.ViewState{MainMenu: transition.next == nil})
		if e := resident.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
			var e error
			languageID, e = session.ApplicationLanguage(p)
			return e
		}); e != nil {

			return errors.Join(err, e)
		}
		if transition.next != nil {
			reload = transition.next
			continue
		}
		fmt.Fprintln(os.Stderr, "Returning to main menu")
		afterWorld = true
		saved, e = startupProfile(profile)
		if e != nil {
			return e
		}
		preview = prepareMaps(languageID)
	}
}

var menuJoinErrorType = reflect.TypeOf(errors.Join(window.ErrClosed, window.ErrClosed))

func menuExitError(err error) error {
	if err == nil || err == window.ErrClosed {
		return nil
	}
	if reflect.TypeOf(err) != menuJoinErrorType {
		return err
	}
	for _, cause := range err.(interface{ Unwrap() []error }).Unwrap() {
		if menuExitError(cause) != nil {
			return err
		}
	}
	return nil
}

func chooseMap(w *window.Window, page window.ChoicePage, trace bool) (int, error) {
	var traceErr error
	if trace {
		var lastLeaderBounds string
		page.Mapped = func(b window.MainStartBounds) {
			if b.LeaderRows != nil {
				data, e := json.Marshal(struct {
					Civ, Leader      string
					Choices, Leaders [][4]float32
				}{b.CivilizationValue, b.LeaderValue, b.Rows, b.LeaderRows})
				if e != nil {
					traceErr = e
					return
				}
				if string(data) != lastLeaderBounds {
					lastLeaderBounds = string(data)
					fmt.Fprintf(os.Stderr, "Civilization choices %s\n", data)
				}
			}
			if b.Description != nil {
				data, e := json.Marshal(struct {
					*window.MenuDocumentBounds
					Rows [][4]float32
				}{b.Description, b.Rows})
				if e != nil {
					traceErr = errors.Join(traceErr, e)
					return
				}
				fmt.Fprintf(os.Stderr, "Selector document %s\n", data)
			}
			if b.Heading != "" {
				fmt.Fprintf(os.Stderr, "Selector heading %q name %q face %d/%d panel %v columns %v\n", b.Heading, b.SelectedName, b.TitleFontSize, b.NameFontSize, b.Panel, b.Columns)
			}
			fmt.Fprintf(os.Stderr, "Map confirmation %g %g %g %g\n", b.Accept[0], b.Accept[1], b.Accept[2], b.Accept[3])
		}
	}
	selected, err := w.Choose(page)
	return selected, errors.Join(err, traceErr)
}
