//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/hostenv"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type customPreview struct {
	points       func(session.AdvancedSettings) (int32, error)
	defaults     map[session.AdvancedSettings]int32
	PreferredMap string
	Maps         []script.MapMenuEntry
	Setup        session.MenuSetup
}

func menuPreviewProfile(c *assets.Catalog, language int32, path string) (session.Profile, func(), error) {
	conf := session.Profile{PostMenu: true, Language: language}
	if err := setupApplicationProfile(c, &conf, path); err != nil {
		return conf, nil, err
	}
	if conf.StartupProfile != nil {

		conf.StartupProfile.Selection = nil
	}
	if configurePlayPort == nil {
		return conf, func() {}, nil
	}
	if err := configurePlayPort(c, &conf); err != nil {
		return conf, nil, err
	}
	if conf.CampaignCache == "" {
		return conf, func() {}, nil
	}
	cache, err := os.MkdirTemp(conf.CampaignCache, "preview-")
	if err != nil {
		return conf, nil, err
	}
	conf.CampaignCache = cache
	return conf, func() { os.RemoveAll(cache) }, nil
}

func runCustomPreview(args []string, out io.Writer) (err error) {
	f := flag.NewFlagSet("inspect-setup", flag.ContinueOnError)
	f.SetOutput(out)
	reportFD := reportFlag(f)
	playNow := f.Bool("play-now-options", false, "inspect option tables only for maps available in Play Now")
	core := f.String("gamecore", "", "frozen provider")
	mod := f.String("mod", "", "active mod")
	ini := f.String("ini", "", "selected INI")
	profile := f.String("profile-file", "", "selected BTS profile for Python init")
	personal := f.String("personal-dir", "", "personal BTS directory")
	documents := f.String("documents-dir", "", "explicit Documents directory for original Python scripts")
	var language languageChoice
	language.bind(f)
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
	if f.NArg() != 0 || *core == "" || civ == "" {
		return errors.New("inspect-setup requires --gamecore and --civ4")
	}
	c, e := mountPlayCatalog(civ, *mod, *ini, *personal, *documents)
	if e != nil {
		return e
	}
	defer c.Close()
	result := customPreview{PreferredMap: c.StartPreferences().Map}
	conf, release, e := menuPreviewProfile(c, language.resolve(c), *profile)
	if e != nil {
		return e
	}
	defer release()
	_, e = script.WithApplication(*core, c, conf, func(r *script.Runtime) error { return r.BindSimulationTabs(&gfc.Owner{}, conf.StartupProfile) }, func(r *script.Runtime, p gamecore.Provider, t *gametext.Catalog) error {
		var e error
		result.Setup, e = session.PreviewMenuSetup(p, t)
		if e != nil {
			return e
		}
		result.Maps, e = r.MapMenu(c, !*playNow)
		return e
	})
	return writeMenuPreview(out, result, e)
}

type previewFailure struct {
	Reason string
	cause  error
}

func (p *previewFailure) Error() string { return p.cause.Error() }
func (p *previewFailure) Unwrap() error { return p.cause }

func writeMenuPreview(out io.Writer, result any, err error) error {
	if err == nil {
		return json.NewEncoder(out).Encode(result)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(err.Error()), "\n")
	return errors.Join(err, json.NewEncoder(out).Encode(previewFailure{Reason: first}))
}

func previewError(raw []byte, cause error) error {
	var failure previewFailure
	if json.Unmarshal(raw, &failure) != nil || failure.Reason == "" {
		return cause
	}
	failure.cause = cause
	return &failure
}

func menuPreview[T any](ctx context.Context, args []string) (v T, err error) {
	cmd := exec.CommandContext(ctx, platform.Self(), args...)
	cmd.Env = hostenv.Child()
	report, e := platform.Temporary("bonasusx5-preview")
	if e != nil {
		return v, e
	}
	defer report.Close()
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	childErr := platform.RunReport(cmd, report)
	const budget = 256 << 20
	raw, readErr := io.ReadAll(io.NewSectionReader(report, 0, budget+1))
	if len(raw) > budget {
		readErr = errors.New("menu preview report exceeds byte budget")
	}
	if readErr != nil {
		return v, errors.Join(childErr, readErr)
	}
	if childErr != nil {
		return v, previewError(raw, fmt.Errorf("%s: %w", args[0], childErr))
	}
	e = json.Unmarshal(raw, &v)
	return v, e
}

func selectableMap(v script.MapMenuEntry, simple bool) bool {
	return v.Error == "" && (!simple || !v.Advanced)
}

func (preview *customPreview) hasMap(simple bool) bool {
	for _, v := range preview.Maps {
		if selectableMap(v, simple) {
			return true
		}
	}
	return false
}

func (preview *customPreview) mapRows(simple bool) ([]window.ChoiceRow, []script.MapMenuEntry, int) {
	var maps []window.ChoiceRow
	var sources []script.MapMenuEntry
	at := 0
	for _, v := range preview.Maps {
		if simple && !selectableMap(v, true) {
			continue
		}
		sources = append(sources, v)
		d := v.Description
		if v.Error != "" {
			d = v.Error
		}
		maps = append(maps, window.ChoiceRow{Label: v.Name, Title: v.Name, Detail: d, Disabled: v.Error != ""})
		if strings.EqualFold(v.Name, preview.PreferredMap) {
			at = len(sources) - 1
		}
	}
	return maps, sources, at
}

func (resident *menuApplication) worldPicker() window.WorldPicker {
	if resident == nil {
		return nil
	}
	return func(name string, v [3]int32) (out window.WorldArt, err error) {
		err = resident.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
			a, e := session.ReadWorldPicker(p, name, session.WorldSettings{World: v[0], Climate: v[1], SeaLevel: v[2]})
			if e != nil {
				return e
			}
			out = window.WorldArt{Model: a.Model, Climate: a.Climate, Decal: a.Decal, Gloss: a.Gloss, Scale: a.Scale}
			return nil
		})
		return
	}
}

func chooseGenerated(w *window.Window, l menuLabels, menu *window.MainStart, preview customPreview, resident *menuApplication, simple, trace bool) (string, *session.GameSetup, error) {
	maps, sources, at := preview.mapRows(simple)
	m := &preview.Setup
	if !simple {
		return chooseStaging(w, l, menu, &preview, resident, sources, at, trace)
	}
	picker := resident.worldPicker()
	for {
		mapPage := window.ChoicePage{Picker: picker, Title: l.Maps, Back: l.Back, Accept: l.Next, Rows: maps, Selected: at, MapSelector: menu, MapDescription: true}
		mapPage.Ready = func() { fmt.Fprintf(os.Stderr, "Custom menu maps ready: %d entries\n", len(maps)) }
		i, e := chooseMap(w, mapPage, trace)
		if e != nil || i < 0 {
			return "", nil, e
		}
		at = i
		src := sources[i]
		if src.Error != "" {
			if _, e = w.Choose(window.ChoicePage{MenuPanel: menu, Title: src.Name, Back: l.Back, Message: src.Error}); e != nil {
				return "", nil, e
			}
			continue
		}
		setup := session.GameSetup{UseDefaultRules: true}
		worldPreview := func() [3]int32 {
			w := setup.WorldSettings
			return [3]int32{w.World, w.Climate, w.SeaLevel}
		}
		type page struct {
			def             session.SetupField
			apply           func(int)
			worldGroup      bool
			mapOption       bool
			humanSeats      bool
			personalDetails bool
			finalSettings   bool
			selected        int
		}
		var pages []page
		pages = append(pages, page{worldGroup: true})
		for _, opt := range src.Options {
			setup.MapOptions = append(setup.MapOptions, opt.Default)
		}
		opts := src.Options[:len(src.Options)-src.Hidden]
		for ordinal, opt := range opts {
			var f session.SetupField
			f.Title = opt.Name
			includeRandom := opt.Random || opt.Default == -1
			offset := 0
			if includeRandom {
				f.Values = append(f.Values, session.SetupItem{Label: l.Random})
				offset = 1
			}
			for _, v := range opt.Values {
				f.Values = append(f.Values, session.SetupItem{Label: v})
			}
			pages = append(pages, page{def: f, selected: int(opt.Default) + offset, mapOption: true, apply: func(i int) { setup.MapOptions[ordinal] = int32(i - offset) }})
		}

		pages = append(pages, page{humanSeats: true})
		pages = append(pages, page{personalDetails: true}, page{finalSettings: true})
		var fieldBounds func(window.MainStartBounds)
		if trace {
			fieldBounds = func(b window.MainStartBounds) { fmt.Fprintf(os.Stderr, "Setup form footer %v %v\n", b.Back, b.Accept) }
		}
		for n := 0; n >= 0; {
			if n == len(pages) {
				return src.Name, &setup, nil
			}
			p := &pages[n]
			if p.personalDetails {
				ok, err := choosePlayerDetails(w, menu, l, m, setup.Seats[0], &setup, playerNameDefaults(m, setup.Seats[0], l.DefaultName), l.Details, l.Back, false, fieldBounds, func() {
					fmt.Fprintln(os.Stderr, "Play Now player details ready")
				})
				if err != nil {
					return "", nil, err
				}
				if !ok {
					n--
					continue
				}
				n++
				continue
			}
			if p.finalSettings {
				fields := make([]window.MenuField, 0, 2)
				for _, field := range []session.SetupField{m.Handicap, m.Speed} {
					control := window.MenuField{Title: field.Title, Selected: field.Default}
					for _, value := range field.Values {
						control.Options = append(control.Options, value.Label)
					}
					fields = append(fields, control)
				}
				var focused func(int, int)
				if trace {
					focused = func(i, j int) { fmt.Fprintf(os.Stderr, "Final visible selection %d %d\n", i, j) }
					fmt.Fprintf(os.Stderr, "Final catalog defaults %d %d %d %d\n", fields[0].Selected, len(fields[0].Options), fields[1].Selected, len(fields[1].Options))
				}
				index, err := w.Choose(window.ChoicePage{Picker: picker, PreviewMap: src.Name, PreviewSettings: worldPreview(), PlayerIcon: m.LeaderButtons[setup.Seats[0].Leader], Title: l.FinalSetup, FieldFocused: focused, FieldPrompts: l.FieldPrompts[:], PlayerPortrait: m.LeaderPortraits[setup.Seats[0].Leader], PlayerBackdrop: m.LeaderBackgrounds[setup.Seats[0].Leader], SummarySections: finalSetupSummary(m, l, src.Name, &setup), Fields: fields, Mapped: fieldBounds, MenuFooter: menu, Back: l.Back, Accept: l.Next,
					Ready: func() { fmt.Fprintln(os.Stderr, "Play Now final settings ready") }})
				if err != nil {
					return "", nil, err
				}
				if index < 0 {
					n--
					continue
				}
				for i := range setup.Seats {
					if setup.Seats[i].Human {
						setup.Seats[i].Handicap = m.Handicap.Values[fields[0].Selected].Type
					}
				}
				setup.Speed = m.Speed.Values[fields[1].Selected].Type
				if trace {
					fmt.Fprintf(os.Stderr, "Final catalog accepted %d %d\n", fields[0].Selected, fields[1].Selected)
				}
				n++
				continue
			}
			if p.worldGroup {
				group, err := worldChoices(l, m, src, setup.WorldSettings)
				if err != nil {
					return "", nil, err
				}
				if trace {
					group.Mapped = func(b window.WorldChoiceBounds) {
						raw, _ := json.Marshal(b)
						fmt.Fprintf(os.Stderr, "World settings controls %s\n", raw)
					}
				}
				page := window.ChoicePage{Picker: picker, World: group, MenuFooter: menu, Title: l.WorldSetup, Back: l.Back, Accept: l.Next,
					Ready: func() { fmt.Fprintln(os.Stderr, "Play Now world settings ready") }}
				k, err := w.Choose(page)
				if err != nil {
					return "", nil, err
				}
				if k < 0 {
					n--
					continue
				}
				setup.WorldSettings = &session.WorldSettings{World: group.Selected[0], Climate: group.Selected[1], SeaLevel: group.Selected[2]}
				if trace {
					fmt.Fprintf(os.Stderr, "Play Now world settings accepted: %d %d %d\n", group.Selected[0], group.Selected[1], group.Selected[2])
				}
				n++
				continue
			}
			if p.humanSeats {
				if resident == nil {
					return "", nil, errors.New("civilization selection requires the live application")
				}
				roster, err := menuWorkWithText(w, resident.link.textWidths, func(context.Context) (session.MenuSetup, error) {
					var options session.MenuSetup
					err := resident.call(func(r *script.Runtime, provider gamecore.Provider, text *gametext.Catalog) error {
						return r.WithMap(resident.catalog, src.Name, func(active session.MapSettings) error {
							if err := validateMenuOptions(src, active, setup.MapOptions); err != nil {
								return err
							}
							var err error
							options, err = session.PlayNowCivilizations(provider, text, active, setup.MapOptions, *m)
							return err
						})
					})
					return options, err
				})
				if err != nil {
					return "", nil, err
				}
				*m = roster

				desired := 1
				if world := setup.WorldSettings.World; world >= 0 {
					desired = m.World.Values[world].Players
				}
				seats, back, err := quickSeats(w, l, menu, m, desired, setup.Seats, trace)
				if err != nil {
					return "", nil, err
				}
				if back {

					if err := resident.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
						return session.CancelStaging(p)
					}); err != nil {
						return "", nil, err
					}
					setup.Seats = nil
					setup.PlayerNames = nil
					n--
				} else {
					setup.Seats = seats
					n++
				}
				continue
			}
			rows := make([]window.ChoiceRow, len(p.def.Values))
			for j, v := range p.def.Values {
				rows[j] = window.ChoiceRow{Label: v.Label, Title: v.Label}
			}
			kind := "setting"
			if p.mapOption {
				kind = "map option"
			}
			view := window.ChoicePage{MapSelector: menu, Title: p.def.Title, Back: l.Back, Accept: l.Next, Rows: rows, Selected: p.selected}
			if p.mapOption {

				view.Picker, view.PreviewMap, view.PreviewSettings = picker, src.Name, worldPreview()
				view.Title = l.SelectA + view.Title
				for i := range rows {
					rows[i].Title = src.Name
				}
			}
			view.Ready = func() {
				fmt.Fprintf(os.Stderr, "Custom menu %s %d: %s (%d entries, selected %d)\n", kind, n, p.def.Title, len(rows), p.selected)
			}
			k, e := chooseMap(w, view, trace && p.mapOption)
			if e != nil {
				return "", nil, e
			}
			if k < 0 {
				n--
				continue
			}
			p.selected = k
			p.apply(k)
			if p.mapOption {
				fmt.Fprintf(os.Stderr, "Custom map choice accepted: %s = %s\n", p.def.Title, p.def.Values[k].Label)
			}
			n++
		}
	}
}

func finalSetupSummary(m *session.MenuSetup, l menuLabels, script string, setup *session.GameSetup) [][]string {
	identity := playerNameDefaults(m, setup.Seats[0], l.Random)
	names := identity
	if setup.PlayerNames != nil {
		for i, value := range setup.PlayerNames {
			if value != "" {
				names[i] = value
			}
		}
	}
	lines := []string{l.MapCaption + " " + script}
	world := setup.WorldSettings
	ids := []int{int(world.World), int(world.Climate), int(world.SeaLevel), m.Era.Default}
	if m.Era.Current != nil {
		ids[3] = int(*m.Era.Current)
	}
	for i, field := range []*session.SetupField{&m.World, &m.Climate, &m.SeaLevel, &m.Era} {
		value := l.Random
		if id := ids[i]; id >= 0 && id < len(field.Values) {
			value = field.Values[id].Label
		}
		lines = append(lines, l.Axes[i]+" "+value)
	}
	player := make([]string, 0, len(names)+len(l.IdentityKinds))
	for i, name := range names {
		player = append(player, l.NameFields[i]+" "+name)
	}
	for i, kind := range l.IdentityKinds {
		player = append(player, kind+" "+identity[i])
	}
	return [][]string{lines, player}
}

func choosePlayerDetails(w *window.Window, menu *window.MainStart, l menuLabels, m *session.MenuSetup, human session.Seat, setup *session.GameSetup, shown [4]string, title, back string, modal bool, mapped func(window.MainStartBounds), ready func()) (bool, error) {
	fields := make([]window.MenuField, len(shown))
	for i := range shown {
		if setup.PlayerNames != nil && setup.PlayerNames[i] != "" {
			shown[i] = setup.PlayerNames[i]
		}
		fields[i] = window.MenuField{Title: l.NameFields[i], Text: shown[i]}
	}
	header := l.Random
	if human.Leader != "" {
		names := playerNameDefaults(m, human, l.DefaultName)
		header = names[0]
		if human.Civilization != "" {
			header += " - " + names[1]
		}
	}
	index, err := w.Choose(window.ChoicePage{Title: title, PlayerIcon: m.LeaderButtons[human.Leader], PlayerHeading: header, PlayerPortrait: m.LeaderPortraits[human.Leader], PlayerBackdrop: m.LeaderBackgrounds[human.Leader], Fields: fields, ModalFields: modal, MenuFooter: menu, Back: back, Accept: l.Next, Mapped: mapped, Ready: ready})
	if err != nil || index < 0 {
		return false, err
	}
	for i, field := range fields {
		if field.Text != "" && field.Text != shown[i] {
			if setup.PlayerNames == nil {
				setup.PlayerNames = new([4]string)
			}
			setup.PlayerNames[i] = field.Text
		}
	}
	return true, nil
}

func playerNameDefaults(m *session.MenuSetup, human session.Seat, fallback string) [4]string {
	names := [4]string{fallback, fallback, fallback, fallback}
	for _, row := range m.Civilizations {
		if human.Civilization == row.Civilization {
			names[1] = row.CivLabel
			break
		}
	}
	for _, row := range m.Leaders {
		if human.Leader == row.Type {
			names[0] = row.Label
			break
		}
	}
	if text, ok := m.CivilizationNames[human.Civilization]; ok {
		names[2], names[3] = text[0], text[1]
	}
	return names
}

func leaderChoice(m *session.MenuSetup, key, label string) window.ChoiceRow {
	return window.ChoiceRow{Label: label, Title: label, Value: key, Detail: m.LeaderHelp[key], Portrait: m.LeaderPortraits[key], Backdrop: m.LeaderBackgrounds[key], Icon: m.LeaderButtons[key], IconSize: 58}
}

func quickSeats(w *window.Window, l menuLabels, menu *window.MainStart, m *session.MenuSetup, desired int, previous []session.Seat, trace bool) ([]session.Seat, bool, error) {
	var human session.Seat
	for _, seat := range previous {
		if seat.Human {
			human = seat
			break
		}
	}
	if m.MaxPlayers < 1 {
		return nil, false, errors.New("active SDK has no civilization slots")
	}
	random := leaderChoice(m, "", l.Random)
	random.Detail = l.RandomCivHelp
	rows := []window.ChoiceRow{{Label: l.Random, Title: l.Random}}
	leaders := &window.MenuLeaders{Title: l.LeadersTitle, Rows: [][]window.ChoiceRow{{random}}, Selected: human.Leader}
	perCiv := make(map[string][]window.ChoiceRow)
	all := []window.ChoiceRow{random}
	for _, leader := range m.Leaders {
		option := leaderChoice(m, leader.Type, leader.Label)
		all = append(all, option)
		for _, civ := range m.LeaderCivilizations[leader.Type] {
			perCiv[civ.Type] = append(perCiv[civ.Type], option)
		}
	}
	selected := 0
	for _, civ := range m.Civilizations {
		if !civ.Human {
			continue
		}
		options := perCiv[civ.Civilization]
		if m.AnyLeaderDefault {
			options = all
		}
		if civ.Civilization == human.Civilization {
			selected = len(rows)
		}
		rows = append(rows, window.ChoiceRow{Label: civ.CivLabel, Title: civ.CivLabel, Value: civ.Civilization, Detail: m.CivilizationHelp[civ.Civilization]})
		leaders.Rows = append(leaders.Rows, options)
	}
	ready := func() {
		fmt.Fprintf(os.Stderr, "Play Now human choices ready: %d, world players %d, selected %d\n", len(rows), desired, selected)
	}
	page, e := menu.CivilizationSelector(window.ChoicePage{Title: l.SelectCiv, Rows: rows, Leaders: leaders, Selected: selected, Ready: ready, Accept: l.Next, Back: l.Back})
	if e != nil {
		return nil, false, e
	}
	i, e := chooseMap(w, page, trace)
	if e != nil || i < 0 {
		return nil, i < 0, e
	}
	seats := make([]session.Seat, max(1, min(desired, m.MaxPlayers)))
	for j := range seats {
		seats[j].Slot = j
	}
	seats[0].Human = true
	seats[0].Civilization, seats[0].Leader = rows[i].Value, leaders.Selected
	return seats, false, nil
}
func menuPlayArgs(f *flag.FlagSet, language int32, mod string, source ...string) []string {
	args := []string{"--language", strconv.Itoa(int(language)), "--mod", mod}
	args = append(args, source...)

	direct := flagSetExplicitly(f, "map") || flagSetExplicitly(f, "scenario")
	f.Visit(func(v *flag.Flag) {
		switch v.Name {
		case "mod", "language", "load", "map", "scenario", "scenario-slot":
			return
		case "setup", "save-on-exit":
			if direct || (v.Name == "setup" && len(source) > 0 && source[0] == "--load") {
				return
			}
		}
		args = append(args, "--"+v.Name+"="+v.Value.String())
	})
	return args
}

func mergeSetupFlags(initial, changed map[string]bool) map[string]bool {
	if initial == nil {
		return changed
	}
	for key, value := range changed {
		initial[key] = value
	}
	return initial
}

func worldChoices(l menuLabels, m *session.MenuSetup, src script.MapMenuEntry, previous *session.WorldSettings) (*window.WorldChoice, error) {
	group := &window.WorldChoice{MapScript: src.Name, Titles: [3]string{l.WorldSize, l.Climate, l.SeaLevel}, Enabled: [3]bool{true, src.Climate, src.SeaLevel}}
	for i, field := range []*session.SetupField{&m.World, &m.Climate, &m.SeaLevel} {
		if field.Current == nil || len(field.Values) == 0 {
			return nil, fmt.Errorf("world settings field %q lacks an active SDK selection or catalog", field.Title)
		}
		group.Values[i] = append(group.Values[i], l.Random)
		for _, v := range field.Values {
			group.Values[i] = append(group.Values[i], v.Label)
		}
		group.Selected[i] = *field.Current
	}
	if previous != nil {
		group.Selected = [3]int32{previous.World, previous.Climate, previous.SeaLevel}
	}
	return group, nil
}

type setupPreview struct {
	cancel context.CancelFunc
	done   chan struct{}
	value  customPreview
	err    error
}

func startSetupPreview(args []string) *setupPreview {
	ctx, cancel := context.WithCancel(context.Background())
	p := &setupPreview{cancel: cancel, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		defer cancel()
		p.value, p.err = menuPreview[customPreview](ctx, args)
	}()
	return p
}

func (p *setupPreview) close() {
	if p == nil {
		return
	}
	p.cancel()
	<-p.done
}

func (p *setupPreview) await(w *window.Window) (*customPreview, error) {

	if p == nil {
		return &customPreview{}, nil
	}
	select {
	case <-p.done:
		return &p.value, p.err
	default:
	}

	return menuWork(w, func(ctx context.Context) (*customPreview, error) {
		select {
		case <-p.done:
			return &p.value, p.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})
}

func validateMenuOptions(src script.MapMenuEntry, active session.MapSettings, selected []int32) error {
	if len(src.Options) != len(active.Defaults) || src.Hidden != active.Hidden || len(selected) != len(src.Options) {
		return fmt.Errorf("map %s option layout changed after preview", src.Name)
	}
	for i, opt := range src.Options {
		v := selected[i]
		if active.Defaults[i] != opt.Default || v < -1 || int(v) >= len(opt.Values) || (v == -1 && !opt.Random && opt.Default != -1) {
			return fmt.Errorf("map %s option %d has inconsistent selection %d or default %d", src.Name, i, v, active.Defaults[i])
		}
	}
	return nil
}
