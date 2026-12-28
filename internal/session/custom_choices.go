//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "setup.h"
#include "setup_random.h"
#include "setup_traits.h"
#include "setup_points.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
)

func setupToggleVisible(p gamecore.Provider, family setupFamily, i int, victory bool) (bool, error) {
	if victory {
		return !family.flags[i], nil
	}
	var visible C.int32_t
	var failure C.x5_failure
	if C.x5_option_visible_v1(p.Handle, p.Base, C.int32_t(i), &visible, &failure) == 0 {
		return false, errors.New(C.GoString(&failure.text[0]))
	}
	return visible != 0, nil
}

func MenuSetupChoices(p gamecore.Provider, t *gametext.Catalog) (m MenuSetup, err error) {
	return menuSetupChoices(p, t, nil)
}

func menuSetupChoices(p gamecore.Provider, t *gametext.Catalog, current map[C.int32_t]int32) (m MenuSetup, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return m, e
	}
	prefs := h.catalog.StartPreferences()
	fields := []struct {
		out            *SetupField
		family         C.int32_t
		pref, key, def string
	}{
		{&m.World, C.X5_WORLD, prefs.World, "TXT_KEY_MAIN_MENU_SELECT_WORLD_SIZE_TITLE", ""},
		{&m.Climate, C.X5_CLIMATE, prefs.Climate, "TXT_KEY_MAIN_MENU_SELECT_CLIMATE_TITLE", "STANDARD_CLIMATE"},
		{&m.SeaLevel, C.X5_SEA, prefs.SeaLevel, "TXT_KEY_MAIN_MENU_SELECT_SEALEVEL_TITLE", "STANDARD_SEALEVEL"},
		{&m.Era, C.X5_ERA, prefs.Era, "TXT_KEY_MENU_ERA", "STANDARD_ERA"},
		{&m.Speed, C.X5_SPEED, prefs.Speed, "TXT_KEY_MAIN_MENU_SELECT_GAME_SPEED_TITLE", "STANDARD_GAMESPEED"},
		{&m.Handicap, C.X5_HANDICAP, prefs.Handicap, "TXT_KEY_MAIN_MENU_SELECT_DIFFICULTY_TITLE", "STANDARD_HANDICAP"},
	}
	for _, f := range fields {
		title, e := t.Plain(f.key)
		if e != nil {
			return m, e
		}
		f.out.Title = title
		if f.def != "" {
			idx, e := getDefineInt(p, f.def)
			if e != nil {
				return m, e
			}
			f.out.Default = int(idx)
		}
		rows, e := menuInfo(p, f.family)
		if e != nil {
			return m, e
		}
		for i, info := range rows {
			label, e := t.Plain(info.TextKey)
			if e != nil {
				return m, e
			}
			item := SetupItem{Type: info.Type, Label: label}
			if f.family == C.X5_WORLD {
				var n C.int32_t
				var d C.x5_failure
				if C.x5_world_players_v1(p.Handle, p.Base, C.int32_t(i), &n, &d) == 0 {
					return m, errors.New(C.GoString(&d.text[0]))
				}
				item.Players = int(n)
			}
			f.out.Values = append(f.out.Values, item)
			if f.pref == info.Type {
				f.out.Default = i
			}
		}
		if id, ok := current[f.family]; ok {
			if id < -1 || int(id) >= len(rows) {
				return m, fmt.Errorf("active SDK %s ID %d outside menu inventory", title, id)
			}
			f.out.Current = &id
			if id >= 0 {
				f.out.Default = int(id)
			}
		}
	}
	var caps [3]C.int32_t
	var d C.x5_failure
	if C.x5_setup_capacity_v1(p.Handle, p.Base, &caps[0], &d) == 0 {
		return m, errors.New(C.GoString(&d.text[0]))
	}
	m.MaxPlayers = int(caps[0])
	opts, e := readSetupCatalog(p)
	if e != nil {
		return m, e
	}
	for _, group := range []struct {
		family    C.int32_t
		key, bits string
		out       *SetupToggles
		count     int
	}{
		{C.X5_OPTION, "TXT_KEY_MAIN_MENU_CUSTOM_SETUP_OPTIONS", prefs.OptionBits, &m.Options, int(caps[2])},
		{C.X5_VICTORY, "TXT_KEY_MAIN_MENU_VICTORIES", prefs.VictoryBits, &m.Victories, len(opts[int(C.X5_VICTORY)].names)},
	} {
		title, e := t.Plain(group.key)
		if e != nil {
			return m, e
		}
		group.out.Title = title
		victory := group.family == C.X5_VICTORY
		catalog := opts[int(group.family)]
		flags, e := setupFlags(catalog, nil, group.count, victory, group.bits)
		if e != nil {
			return m, e
		}
		rows, e := menuInfo(p, group.family)
		if e != nil {
			return m, e
		}
		for i, state := range flags {
			row := rows[i]
			if !victory && i == int(C.x5_unrestricted_option_v1()) {
				m.AnyLeaderOption = row.Type
				m.AnyLeaderDefault = state.enabled != 0
			}
			visible, err := setupToggleVisible(p, catalog, i, victory)
			if err != nil {
				return m, err
			}
			if !visible {
				continue
			}
			label, e := t.Plain(row.TextKey)
			if e != nil {
				return m, e
			}
			if !victory && i == int(C.x5_advanced_option_v1()) {
				m.AdvancedOption = row.Type
			}
			group.out.Choices = append(group.out.Choices, SetupToggle{row.Type, label, state.enabled != 0})
		}
	}
	for _, field := range []struct {
		key string
		out *string
	}{
		{"TXT_KEY_ADVANCED_START_POINTS", &m.AdvancedLabel},
		{"TXT_KEY_MAIN_MENU_LEADERS_TITLE", &m.LeaderTitle},
		{"TXT_KEY_MAIN_MENU_PLAYERS", &m.PlayersTitle},
		{"TXT_KEY_MAIN_MENU_PLAYER", &m.PlayerTitle},
		{"TXT_KEY_MAIN_MENU_CLOSED", &m.ClosedTitle},
		{"TXT_KEY_PITBOSS_TEAM", &m.TeamTitle},
	} {
		*field.out, e = t.Plain(field.key)
		if e != nil {
			return m, e
		}
	}
	for _, field := range []struct {
		key string
		out *string
	}{
		{"STANDARD_HANDICAP", &m.StandardHandicap}, {"AI_HANDICAP", &m.AIHandicap},
	} {
		index, e := getDefineInt(p, field.key)
		if e != nil {
			return m, e
		}
		if index < 0 || int(index) >= len(m.Handicap.Values) {
			return m, fmt.Errorf("%s points outside SDK handicap table: %d", field.key, index)
		}
		*field.out = m.Handicap.Values[index].Type
	}

	if e := m.readLeaders(p, t); e != nil {
		return m, e
	}
	if e := m.readCivilizations(p, t, false); e != nil {
		return m, e
	}
	if m.AdvancedOption != "" {
		for _, f := range []*SetupField{&m.World, &m.Era, &m.Speed} {
			if f.Default < 0 || f.Default >= len(f.Values) {
				return m, fmt.Errorf("no active SDK default for %s", f.Title)
			}
		}
		m.AdvancedAxes = AdvancedSettings{World: m.World.Values[m.World.Default].Type, Era: m.Era.Values[m.Era.Default].Type, Speed: m.Speed.Values[m.Speed.Default].Type}
		m.AdvancedDefault, e = AdvancedStartDefault(p, m.AdvancedAxes)
		if e != nil {
			return m, e
		}
	}
	return m, nil
}

func (m *MenuSetup) readLeaders(p gamecore.Provider, t *gametext.Catalog) (err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	var d C.x5_failure
	leaders, e := menuInfo(p, C.X5_LEADER)
	if e != nil {
		return e
	}
	m.LeaderPortraits = make(map[string]string, len(leaders)+1)
	m.LeaderBackgrounds = make(map[string]string, len(leaders))
	m.LeaderButtons = make(map[string]string, len(leaders)+1)
	for i := -1; i < len(leaders); i++ {
		var path, portrait *C.char
		if C.x5_leader_menu_art(p.Handle, p.Base, C.int(i), &path, &portrait, &d) == 0 {
			return errors.New(C.GoString(&d.text[0]))
		}
		key := ""
		if i >= 0 {
			key = leaders[i].Type
			info, e := h.privateLeaderQueries(p, int32(i))
			if e != nil {
				return e
			}
			m.LeaderBackgrounds[key], _, e = info.backgroundKFM()
			if e != nil {
				return e
			}
		}
		m.LeaderPortraits[key], err = h.codePage.Decode([]byte(C.GoString(portrait)))
		if err != nil {
			return err
		}
		m.LeaderButtons[key], err = h.codePage.Decode([]byte(C.GoString(path)))
		if err != nil {
			return err
		}
	}
	m.LeaderHelp = make(map[string]string, len(leaders))
	m.LeaderTraits = make(map[string]string, len(leaders))
	for i, row := range leaders {
		label, e := t.Plain(row.TextKey)
		if e != nil {
			return e
		}
		var traits C.x5_help_result
		if C.x5_leader_short_traits_v1(p.Handle, p.Base, C.int(i), &traits, &d) == 0 {
			return errors.New(C.GoString(&d.text[0]))
		}
		short, e := wideText(traits.data, traits.count)
		C.x5_screen_help_free(traits.storage)
		if e != nil {
			return e
		}
		if e = Check(p); e != nil {
			return e
		}
		m.LeaderTraits[row.Type] = short
		m.LeaderHelp[row.Type], err = selectionHelp(p, i, -1)
		if err != nil {
			return err
		}
		m.Leaders = append(m.Leaders, SetupItem{Type: row.Type, Label: label})
	}
	return Check(p)
}

func selectionHelp(p gamecore.Provider, leader, civ int) (string, error) {
	var result C.x5_help_result
	var d C.x5_failure
	if C.x5_civ_selection_help_v1(p.Handle, p.Base, C.int(leader), C.int(civ), &result, &d) == 0 {
		return "", errors.New(C.GoString(&d.text[0]))
	}
	defer C.x5_screen_help_free(result.storage)
	if err := Check(p); err != nil {
		return "", err
	}
	return wideText(result.data, result.count)
}

func (m *MenuSetup) readCivilizations(p gamecore.Provider, t *gametext.Catalog, playNow bool) error {
	var d C.x5_failure
	m.Seats, m.Civilizations = nil, nil
	civs, e := menuInfo(p, C.X5_CIV)
	if e != nil {
		return e
	}
	m.CivilizationNames = make(map[string][2]string, len(civs))
	for i, civ := range civs {
		var names [2]string
		for field := range names {
			var key *C.x5_wide
			var n C.size_t
			var failure C.x5_failure
			if C.x5_civilization_name_key(p.Handle, p.Base, C.int32_t(i), C.int(field), &key, &n, &failure) == 0 {
				return errors.New(C.GoString(&failure.text[0]))
			}
			k, err := wideText(key, n)
			if err != nil {
				return err
			}

			names[field], err = t.Object(k, 0, false)
			if err != nil {
				return err
			}
		}
		m.CivilizationNames[civ.Type] = names
	}
	if len(m.Leaders) == 0 {
		return errors.New("active SDK has no leader records")
	}
	m.LeaderCivilizations = make(map[string][]SetupItem)
	rows := make([]civilizationEntry, len(civs))
	for i, c := range civs {
		label, e := t.Object(c.TextKey, 0, false)
		if e != nil {
			return e
		}
		rows[i] = civilizationEntry{id: i, label: label}
	}
	if playNow {
		orderCivilizations(rows)
		m.CivilizationHelp = make(map[string]string, len(civs))
	}
	for _, row := range rows {
		i := row.id
		c := civs[i]
		civ := ScenarioChoice{Civilization: c.Type, CivLabel: row.label}
		for j, leader := range m.Leaders {
			var caps [4]C.int32_t
			if C.x5_setup_civ_v1(p.Handle, p.Base, C.int32_t(i), C.int32_t(j), &caps[0], &d) == 0 {
				return errors.New(C.GoString(&d.text[0]))
			}
			if j == 0 {
				civ.Human = caps[0] != 0
				civ.Computer = caps[1] != 0
				if playNow && civ.Human {
					civ.CivLabel, e = civilizationListLabel(p, i)
					if e != nil {
						return e
					}
					m.CivilizationHelp[c.Type], e = selectionHelp(p, -1, i)
					if e != nil {
						return e
					}
				}
				if civ.Human || civ.Computer {
					m.Civilizations = append(m.Civilizations, civ)
				}
			}
			if caps[2] == 0 {
				continue
			}
			m.LeaderCivilizations[leader.Type] = append(m.LeaderCivilizations[leader.Type], SetupItem{Type: c.Type, Label: civ.CivLabel})
			if civ.Human || civ.Computer {
				pair := civ
				pair.Slot = -1
				pair.Leader = leader.Type
				pair.LeaderLabel = leader.Label
				m.Seats = append(m.Seats, pair)
			}
		}
	}
	return Check(p)
}

func PlayNowCivilizations(p gamecore.Provider, t *gametext.Catalog, active MapSettings, selected []int32, menu MenuSetup) (MenuSetup, error) {
	h, err := preMenuOwner(p)
	if err != nil {
		return MenuSetup{}, err
	}
	if h.gameConfigured || h.mapScript == nil || h.mapScript.name != active.Module ||
		len(selected) != len(active.Defaults) || active.Hidden < 0 || active.Hidden > len(selected) {
		return MenuSetup{}, errors.New("civilization details require the active menu map and its options")
	}

	for i, v := range selected {
		if i >= len(selected)-active.Hidden && v == active.Defaults[i] {
			continue
		}
		if err := writeMapOption(p, i, v); err != nil {
			return MenuSetup{}, err
		}
	}
	if err := menu.readCivilizations(p, t, true); err != nil {
		return MenuSetup{}, err
	}
	return menu, nil
}

func civilizationListLabel(p gamecore.Provider, id int) (string, error) {
	var label *C.x5_wide
	var n C.size_t
	var failure C.x5_failure
	if C.x5_civ_list_label_v1(p.Handle, p.Base, C.int(id), &label, &n, &failure) == 0 {
		return "", errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return "", err
	}
	return wideText(label, n)
}
