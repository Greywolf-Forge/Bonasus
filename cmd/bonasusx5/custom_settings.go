//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/script"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type customSetting struct {
	window.ChoiceSetting
	apply func(int)
}

func (r *customRoster) opponentSetting(title, handicap string) customSetting {
	pick := customSetting{ChoiceSetting: window.ChoiceSetting{Title: title, Enabled: true}}
	for i := range r.rows {
		pick.Values = append(pick.Values, strconv.Itoa(i))
	}
	pick.Refresh = func() (int, []bool) {
		active, capacity := r.computers()
		disabled := make([]bool, len(r.rows))
		for i := capacity + 1; i < len(disabled); i++ {
			disabled[i] = true
		}
		return active, disabled
	}
	pick.Selected, pick.DisabledItems = pick.Refresh()
	pick.apply = func(target int) {
		active, _ := r.computers()
		r.adjustComputers(target-active, handicap)
	}
	return pick
}

func (r *customRoster) settings(l menuLabels, m *session.MenuSetup, src script.MapMenuEntry, setup *session.GameSetup) ([]customSetting, error) {
	var fields []customSetting
	for i, axis := range []struct {
		field   *session.SetupField
		target  *string
		enabled bool
	}{
		{&m.World, &setup.World, true}, {&m.Climate, &setup.Climate, src.Climate}, {&m.SeaLevel, &setup.SeaLevel, src.SeaLevel},
		{&m.Era, &setup.Era, true}, {&m.Speed, &setup.Speed, true},
	} {
		if r.scenario != nil {

			axis.enabled = axis.field == &m.Speed && !r.locks().Speed
		}
		f := axis.field
		if f.Default < 0 || f.Default >= len(f.Values) {
			return nil, fmt.Errorf("invalid %s default %d", f.Title, f.Default)
		}
		pick := customSetting{ChoiceSetting: window.ChoiceSetting{Title: l.Axes[i], Selected: f.Default, Enabled: axis.enabled}}
		for j, v := range f.Values {
			pick.Values = append(pick.Values, v.Label)
			if *axis.target == v.Type {
				pick.Selected = j
			}
		}
		pick.apply = func(id int) {
			*axis.target = f.Values[id].Type
			if i == 0 {
				r.resize(f.Values[id])
			}
		}
		if axis.enabled {
			pick.apply(pick.Selected)
		}
		fields = append(fields, pick)
	}
	axisCount := len(fields)
	setup.MapOptions = nil
	for i, opt := range src.Options {
		pick := customSetting{ChoiceSetting: window.ChoiceSetting{Title: opt.Name, Enabled: true}}
		if opt.Random || opt.Default == -1 {
			pick.Values = append(pick.Values, l.Random)
		}
		offset := len(pick.Values)
		pick.Values = append(pick.Values, opt.Values...)
		pick.Selected = int(opt.Default) + offset
		if pick.Selected < 0 || pick.Selected >= len(pick.Values) {
			return nil, fmt.Errorf("invalid %s default %d", opt.Name, opt.Default)
		}
		setup.MapOptions = append(setup.MapOptions, opt.Default)
		if opt.LabelFailed {
			continue
		}
		pick.apply = func(id int) { setup.MapOptions[i] = int32(id - offset) }
		fields = append(fields, pick)
	}
	if len(fields) == axisCount {

		setup.MapOptions = nil
	}
	return fields, nil
}

func chooseStaging(w *window.Window, l menuLabels, menu *window.MainStart, preview *customPreview, app *menuApplication, sources []script.MapMenuEntry, at int, trace bool) (string, *session.GameSetup, error) {
	roster, err := newCustomRoster(&preview.Setup)
	if err != nil {
		return "", nil, err
	}
	preview.points = func(chosen session.AdvancedSettings) (points int32, err error) {
		err = app.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
			var err error
			points, err = session.AdvancedStartDefault(p, chosen)
			return err
		})
		return points, err
	}
	pick := customSetting{ChoiceSetting: window.ChoiceSetting{Title: l.MapCaption, Enabled: true}}
	first := -1
	for i, src := range sources {
		pick.Values = append(pick.Values, src.Name)
		pick.DisabledItems = append(pick.DisabledItems, src.Error != "")
		if first < 0 && src.Error == "" {
			first = i
		}
	}
	if first < 0 {
		return "", nil, fmt.Errorf("no usable map in the active profile")
	}
	if pick.DisabledItems[at] {
		at = first
	}
	var setup session.GameSetup
	for {
		selection := at
		src, err := menuWorkWithText(w, app.link.textWidths, func(context.Context) (script.MapMenuEntry, error) {
			var entry script.MapMenuEntry
			err := app.call(func(r *script.Runtime, _ gamecore.Provider, _ *gametext.Catalog) error {
				var err error
				entry, err = r.StagingMap(app.catalog, sources[selection].Name)
				return err
			})
			return entry, err
		})
		if err != nil {
			return "", nil, err
		}
		settings, err := roster.settings(l, &preview.Setup, src, &setup)
		if err != nil {
			return "", nil, err
		}
		pick.Selected = selection
		pick.Switch = func(value int) bool { at = value; return at != selection }
		if trace {
			fmt.Fprintf(os.Stderr, "Custom staging map %q ordinal=%d options=%d hidden=%d maps=%q\n", src.Name, at, len(src.Options), src.Hidden, pick.Values)
		}
		settings = append([]customSetting{pick}, settings...)
		if len(roster.rows) > 1 {
			settings = append(settings, roster.opponentSetting(l.AI, preview.Setup.AIHandicap))
		}
		seats, back, err := chooseRoster(w, l, preview, &setup, roster, menu, settings, trace)
		if err != nil {
			return "", nil, err
		}
		if at != selection {
			continue
		}
		if back {
			_, err := menuWorkWithText(w, app.link.textWidths, func(context.Context) (struct{}, error) {
				return struct{}{}, app.call(func(_ *script.Runtime, p gamecore.Provider, _ *gametext.Catalog) error {
					return session.CancelStaging(p)
				})
			})
			return "", nil, err
		}
		setup.Seats = seats
		return src.Name, &setup, nil
	}
}

func scenarioMapSetting(title, file string, names []string) customSetting {
	selection := slices.Index(names, file)
	if selection < 0 {
		selection = len(names)
		names = append(slices.Clip(names), file)
	}
	return customSetting{ChoiceSetting: window.ChoiceSetting{Title: title, Values: names, Selected: selection}}
}

func chooseCustomScenario(w *window.Window, l menuLabels, menu *window.MainStart, meta scenarioPreview, slot int, file string, trace bool) ([]session.Seat, *session.ScenarioEdits, bool, error) {
	view := meta.Custom
	if view == nil {
		return nil, nil, false, fmt.Errorf("missing Custom Scenario preview for %q", file)
	}
	r, err := newScenarioRoster(view, slot)
	if err != nil {
		return nil, nil, false, err
	}
	g := view.Source
	setup := session.GameSetup{World: g.World, Climate: g.Climate, SeaLevel: g.SeaLevel, Era: g.Era, Speed: g.Speed}
	preview := customPreview{Setup: view.Menu, points: r.scenarioPoints, defaults: make(map[session.AdvancedSettings]int32)}
	fields, err := r.settings(l, &preview.Setup, script.MapMenuEntry{}, &setup)
	if err != nil {
		return nil, nil, false, err
	}
	fixed := scenarioMapSetting(l.MapCaption, file, meta.Maps)
	fields = append([]customSetting{fixed}, fields...)
	seats, back, err := chooseRoster(w, l, &preview, &setup, r, menu, fields, trace)
	if err != nil || back {
		return nil, nil, back, err
	}
	return seats, r.scenarioEdits(setup), false, nil
}
