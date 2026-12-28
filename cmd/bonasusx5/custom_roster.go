//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type rosterOptions struct{ ids, labels []string }

func (opts *rosterOptions) add(id, label string) {
	opts.ids = append(opts.ids, id)
	opts.labels = append(opts.labels, label)
}
func (opts rosterOptions) cell(id string) window.ChoiceCell {
	return window.ChoiceCell{Values: opts.labels, Selected: slices.Index(opts.ids, id)}
}

func chooseRoster(w *window.Window, l menuLabels, preview *customPreview, setup *session.GameSetup, r *customRoster, menu *window.MainStart, settings []customSetting, trace bool) ([]session.Seat, bool, error) {
	table, err := r.setupTable(w, l, preview, setup, menu, trace)
	if err != nil {
		return nil, false, err
	}
	table.SettingsTitle = l.Settings
	for _, setting := range settings {
		table.Settings = append(table.Settings, setting.ChoiceSetting)
	}
	table.ApplySetting = func(i, selection int) (func() (string, error), error) {
		before := pointsSettings(*setup)
		settings[i].apply(selection)
		if trace {
			fmt.Fprintf(os.Stderr, "Custom setting changed %d %d: %s\n", i, selection, settings[i].Values[selection])
		}
		if pointsSettings(*setup) == before {
			return nil, nil
		}
		setup.AdvancedStartPoints = nil
		for _, group := range table.Sections {
			if group.Edit != nil {
				return func() (string, error) {
					ed, err := preview.pointsEdit(setup, group.Edit.Check)
					if err != nil {
						return "", err
					}
					return ed.Value, nil
				}, nil
			}
		}
		return nil, nil
	}
	accepted, err := w.ChooseTable(table)
	if err != nil || !accepted {
		return nil, !accepted, err
	}
	return r.seats(), false, nil
}

func (r *customRoster) setupTable(w *window.Window, l menuLabels, preview *customPreview, setup *session.GameSetup, menu *window.MainStart, trace bool) (window.ChoiceTable, error) {
	m := &preview.Setup
	table := r.table(l, m, menu, trace)

	table.RowAction = &window.ChoiceRowAction{
		Title: l.ProfileTitle, Image: "Icons/Civ4/profile.tga", Style: "Button_Metal_Style",
		Enabled: func(i int) bool { return r.rows[i].status == rosterLocal },
		Open: func(i int) error {
			var mapped func(window.MainStartBounds)
			if trace {
				mapped = func(b window.MainStartBounds) {
					fmt.Fprintf(os.Stderr, "Custom profile footer %v %v\n", b.Back, b.Accept)
				}
			}
			human := r.rows[i].seat
			names := playerNameDefaults(m, human, l.DefaultName)
			if r.authored() {
				names = r.scenario.Names[i]
			}
			ok, err := choosePlayerDetails(w, menu, l, m, human, setup, names, l.ProfileTitle, l.Cancel, true, mapped, func() {
				if trace {
					fmt.Fprintln(os.Stderr, "Custom profile ready")
				}
			})
			if ok && setup.PlayerNames != nil && setup.PlayerNames[0] != "" {
				r.localName = setup.PlayerNames[0]
			}
			if trace {
				fmt.Fprintf(os.Stderr, "Custom profile returned accepted=%t\n", ok)
			}
			return err
		},
	}
	if trace {
		table.RowAction.Mapped = func(rect [4]float32) { fmt.Fprintf(os.Stderr, "Custom profile control %v\n", rect) }
	}
	for i, source := range []session.SetupToggles{m.Options, m.Victories} {
		group := window.ChoiceChecks{Title: source.Title, ReadOnly: r.locks().Options}
		target := &setup.Options
		if i == 1 {
			target = &setup.Victories
			group.ReadOnly = r.locks().Victories
		} else {
			group.Title = l.Options
		}
		for ordinal, opt := range source.Choices {
			group.Labels = append(group.Labels, opt.Label)
			enabled := opt.Enabled
			if value, ok := (*target)[opt.Type]; ok {
				enabled = value
			}
			group.Initial = append(group.Initial, enabled)
			if i == 0 && opt.Type == m.AdvancedOption {
				var err error
				group.Edit, err = preview.pointsEdit(setup, ordinal)
				if err != nil {
					return window.ChoiceTable{}, err
				}
				group.Edit.ReadOnly = r.locks().AdvancedStart
			}
		}
		group.Change = func(index int, enabled bool) bool {
			if group.ReadOnly {
				return false
			}
			opt := source.Choices[index]
			if enabled == opt.Enabled {
				delete(*target, opt.Type)
			} else {
				if *target == nil {
					*target = make(map[string]bool)
				}
				(*target)[opt.Type] = enabled
			}
			if trace {
				fmt.Fprintf(os.Stderr, "Custom section changed %s %t\n", opt.Type, enabled)
			}
			if i == 0 && opt.Type == m.AnyLeaderOption {
				r.anyLeader(enabled)
				return true
			}
			return false
		}
		table.Sections = append(table.Sections, group)
	}
	if trace {
		table.SectionsMapped = func(b window.ChoiceCheckBounds) {
			raw, _ := json.Marshal(b)
			fmt.Fprintf(os.Stderr, "Custom sections controls %s\n", raw)
		}
	}
	return table, nil
}

func (r *customRoster) table(l menuLabels, m *session.MenuSetup, menu *window.MainStart, trace bool) window.ChoiceTable {

	var civs, leaders [2]rosterOptions
	var handicaps rosterOptions
	eligible := [2]map[string]bool{{}, {}}
	for _, v := range m.Seats {
		if v.Computer {
			eligible[0][v.Leader] = true
		}
		if v.Human {
			eligible[1][v.Leader] = true
		}
	}
	for i := range civs {
		civs[i].add("", l.Random)
		leaders[i].add("", l.Random)
		for _, v := range m.Civilizations {
			if i == 0 && v.Computer || i == 1 && v.Human {
				civs[i].add(v.Civilization, v.CivLabel)
			}
		}
		for _, v := range m.Leaders {
			if eligible[i][v.Type] {
				leaders[i].add(v.Type, v.Label+" ["+m.LeaderTraits[v.Type]+"]")
			}
		}
	}
	fixed := make(map[string]rosterOptions, len(m.LeaderCivilizations))
	for id, relations := range m.LeaderCivilizations {
		var opts rosterOptions
		for _, v := range relations {
			opts.add(v.Type, v.Label)
		}
		fixed[id] = opts
	}
	for _, v := range m.Handicap.Values {
		handicaps.add(v.Type, v.Label)
	}
	teams := make([]string, len(r.rows))
	for i := range teams {
		teams[i] = fmt.Sprintf("%s %d", m.TeamTitle, i+1)
	}
	const (
		status = iota
		team
		leader
		civ
		handicap
		fields
	)
	role := func(s rosterRow) int {
		if s.status == rosterLocal {
			return 1
		}
		return 0
	}
	civChoices := func(s rosterRow) rosterOptions {
		if !r.unrestricted && s.seat.Leader != "" {
			return fixed[s.seat.Leader]
		}
		return civs[role(s)]
	}
	row := func(i int) []window.ChoiceCell {
		s := r.rows[i]
		cells := make([]window.ChoiceCell, fields)
		if s.status == rosterLocal {
			name := r.localName
			if name == "" {
				name = m.PlayerTitle
			}
			cells[status] = window.ChoiceCell{Label: name, ReadOnly: true}
		} else {
			cells[status] = window.ChoiceCell{Values: []string{l.Open, l.AI, m.ClosedTitle}, Selected: int(s.status)}
		}
		cells[team] = window.ChoiceCell{Values: teams, Selected: s.team}
		cells[civ] = civChoices(s).cell(s.seat.Civilization)
		cells[leader] = leaders[role(s)].cell(s.seat.Leader)
		if r.authored() && s.occupied() {

			labels := r.scenario.Names[i]
			cells[leader] = window.ChoiceCell{Values: []string{labels[0] + " [" + m.LeaderTraits[s.seat.Leader] + "]"}}
			cells[civ] = window.ChoiceCell{Values: []string{labels[2]}}
		}
		value := s.seat.Handicap
		if value == "" {
			value = m.StandardHandicap
		}
		cells[handicap] = handicaps.cell(value)
		for col := status; col < fields; col++ {
			cell := &cells[col]
			switch col {
			case status:
				cell.ReadOnly = r.authored() || s.status == rosterLocal
			case handicap:
				cell.ReadOnly = r.locks().Handicap || s.status != rosterLocal
			default:
				cell.ReadOnly = r.authored() || !s.occupied()
			}

			if cell.ReadOnly && cell.Selected >= 0 && cell.Selected < len(cell.Values) {
				cell.Values = cell.Values[cell.Selected : cell.Selected+1]
				cell.Selected = 0
			}
		}
		return cells
	}
	change := func(i, column, value int) error {
		s := &r.rows[i]
		cell := row(i)[column]
		if cell.ReadOnly || value < 0 || value >= len(cell.Values) {
			return errors.New("Custom Game received an unavailable player choice")
		}
		switch column {
		case status:
			next := rosterStatus(value)
			if next == rosterAI && !s.occupied() {
				s.seat.Handicap = m.AIHandicap
			}
			s.status = next
		case team:
			s.team = value
		case civ:
			s.seat.Civilization = civChoices(*s).ids[value]
		case leader:
			name := leaders[role(*s)].ids[value]
			if name == s.seat.Leader {
				break
			}
			s.seat.Leader = name
			if name == "" {
				s.seat.Civilization = ""
				break
			}
			if !r.unrestricted {
				choices := fixed[name]
				if !slices.Contains(choices.ids, s.seat.Civilization) {
					s.seat.Civilization = choices.ids[0]
				}
			}
		case handicap:
			s.seat.Handicap = handicaps.ids[value]
		}
		if trace {
			fmt.Fprintf(os.Stderr, "Custom roster changed %d column %d: civ=%s leader=%s\n", i, column, s.seat.Civilization, s.seat.Leader)
		}
		return nil
	}
	ready := func() error {
		occupied := 0
		for _, row := range r.rows {
			if row.occupied() {
				occupied++
			}
		}
		fmt.Fprintf(os.Stderr, "Custom roster ready: %d slots, %d occupied\n", len(r.rows), occupied)
		return nil
	}
	var mapped func([4]float32, [][4]float32, float32)
	var footerMapped func(window.MainStartBounds)
	if trace {
		footerMapped = func(b window.MainStartBounds) {
			fmt.Fprintf(os.Stderr, "Custom roster footer %v %v\n", b.Back, b.Accept)
		}
		mapped = func(panel [4]float32, columns [][4]float32, rowPitch float32) {
			fmt.Fprintf(os.Stderr, "Custom roster frame %v\n", panel)
			fmt.Fprintf(os.Stderr, "Custom roster row pitch %g\n", rowPitch)
			raw, err := json.Marshal(columns)
			if err == nil {
				fmt.Fprintf(os.Stderr, "Custom roster columns %s\n", raw)
			}
		}
	}
	return window.ChoiceTable{
		Menu: menu, Mapped: mapped, FooterMapped: footerMapped,
		Ready: ready, Title: l.CustomTitle, Back: l.Back, Accept: l.Launch, Columns: []string{m.PlayerTitle, m.TeamTitle, m.LeaderTitle, l.Civs, m.Handicap.Title},
		Weights: []uint8{15, 10, 27, 10, 10}, Rows: len(r.rows), VisibleRows: r.visibleRows, Row: row, Change: change,
	}
}
