//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"fmt"

	"bonasusx5/internal/window"
)

type menuEntry struct {
	key       string
	available bool
}

var menuBranches = map[int][]menuEntry{
	0: {
		{"TXT_KEY_MAIN_MENU_SINGLE_PLAYER", true},
		{"TXT_KEY_MAIN_MENU_MULTIPLAYER", true},
		{"TXT_KEY_MAIN_MENU_HALL_OF_FAME", true},
		{"TXT_KEY_MAIN_MENU_CIVILOPEDIA", true},
		{"TXT_KEY_MAIN_MENU_ADVANCED", true},
	},
	1: {
		{"TXT_KEY_MAIN_MENU_PLAY_NOW", true},
		{"TXT_KEY_MAIN_MENU_LOAD_GAME", true},
		{"CHANGED_TXT_KEY_MAIN_MENU_WARLORS", true},
		{"TXT_KEY_MAIN_MENU_SCENARIO", true},
		{"TXT_KEY_MAIN_MENU_CUSTOM_GAME", true},
		{"TXT_KEY_MAIN_MENU_CUSTOM_SCENARIO", true},
	},
	3: {
		{"TXT_KEY_MAIN_MENU_ABOUT_THIS_BUILD", true},
		{"TXT_KEY_MAIN_MENU_LOAD_MOD", true},
		{"TXT_KEY_OPTIONS_TITLE", true},
		{"TXT_KEY_MAIN_MENU_UPDATES", true},
		{"TXT_KEY_MAIN_MENU_CREDITS", true},
	},
	4: {
		{"TXT_KEY_MAIN_MENU_MULTIPLAYER_LAN", false},
		{"TXT_KEY_MAIN_MENU_MULTIPLAYER_INTERNET_GAMES", false},
		{"TXT_KEY_MAIN_MENU_MULTIPLAYER_DIRECTIP", false},
		{"TXT_KEY_MAIN_MENU_HOT_SEAT", false},
		{"TXT_KEY_MAIN_MENU_PBEM", false},
	},
}

func navigationRows(stage int, mountedMod string, plain func(string) (string, error)) ([]window.ChoiceRow, error) {
	entries, ok := menuBranches[stage]
	if !ok {
		return nil, fmt.Errorf("unknown MainStart branch %d", stage)
	}

	if stage == 0 && mountedMod != "" {
		entries = append(append([]menuEntry(nil), entries...), menuEntry{"TXT_KEY_MAIN_MENU_UNLOAD_MOD", true})
	}
	rows := make([]window.ChoiceRow, len(entries))
	for i, entry := range entries {
		label, err := plain(entry.key)
		if err != nil {
			return nil, err
		}
		rows[i] = window.ChoiceRow{
			Label: label, Value: entry.key, Disabled: !entry.available,
			InitialFocus: i == 0 && (stage == 0 || stage == 1),
			OpensModal:   entry.key == "TXT_KEY_MAIN_MENU_ABOUT_THIS_BUILD" || entry.key == "TXT_KEY_MAIN_MENU_UPDATES",
		}
	}
	return rows, nil
}

func (l *scenarioList) bindSinglePlayer(p *customPreview, allowCustomScenario bool) {
	for n := range l.branches[1] {
		row := &l.branches[1][n]
		switch row.Value {
		case "TXT_KEY_MAIN_MENU_PLAY_NOW":
			row.Disabled = !p.hasMap(true)
		case "TXT_KEY_MAIN_MENU_CUSTOM_GAME":
			row.Disabled = !p.hasMap(false)
		case "TXT_KEY_MAIN_MENU_SCENARIO":
			row.Disabled = len(l.files) == 0
		case "TXT_KEY_MAIN_MENU_CUSTOM_SCENARIO":
			row.Disabled = !allowCustomScenario || len(l.files) == 0
		}
	}
}
