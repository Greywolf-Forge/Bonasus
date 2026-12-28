//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "setup.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"errors"
	"fmt"
	"unsafe"
)

func menuInfo(p gamecore.Provider, family C.int32_t) ([]BasicInfo, error) {
	if e := Check(p); e != nil {
		return nil, e
	}
	var rows C.x5_info_types
	var f C.x5_failure
	if C.x5_setup_catalog_v1(p.Handle, p.Base, family, &rows, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_free_info_rows_v1(&rows)
	h := activeClient.Load().host
	var infos []BasicInfo
	for _, row := range unsafe.Slice(rows.items, int(rows.count)) {
		v, e := h.copyInfo(row)
		if e != nil {
			return nil, e
		}
		infos = append(infos, v)
	}
	return infos, nil
}

func ScenarioWorldNames(p gamecore.Provider, text *gametext.Catalog) (map[string]string, error) {
	info, e := menuInfo(p, C.X5_WORLD)
	if e != nil {
		return nil, e
	}
	names := make(map[string]string, len(info))
	for _, i := range info {
		name, e := text.Plain(i.TextKey)
		if e != nil {
			return nil, e
		}
		names[i.Type] = name
	}
	return names, nil
}

func ScenarioRoster(p gamecore.Provider, t *gametext.Catalog, choices []ScenarioChoice) (MenuSetup, error) {
	var menu MenuSetup
	if err := menu.readLeaders(p, t); err != nil {
		return menu, err
	}
	civs, err := menuInfo(p, C.X5_CIV)
	if err != nil {
		return menu, err
	}
	ids := make(map[string]int, len(civs))
	for i, info := range civs {
		ids[info.Type] = i
	}
	menu.CivilizationHelp = make(map[string]string)
	for _, choice := range choices {
		key := choice.Civilization
		if _, ok := menu.CivilizationHelp[key]; ok {
			continue
		}
		id, ok := ids[key]
		if !ok {
			return menu, fmt.Errorf("unknown scenario civilization %q", key)
		}
		menu.CivilizationHelp[key], err = selectionHelp(p, -1, id)
		if err != nil {
			return menu, err
		}
	}
	return menu, nil
}

func ScenarioChoices(p gamecore.Provider, text *gametext.Catalog, m ScenarioMetadata) ([]ScenarioChoice, error) {
	if _, e := postMenuOwner(p); e != nil {
		return nil, e
	}
	if len(m.Players) != 9*m.Slots || len(m.Names) != 5*m.Slots {
		return nil, errors.New("incomplete scenario selection tuples")
	}
	if m.HasAuthoredPlayers() {
		_, _, add, e := seatBuilder(p, text)
		if e != nil {
			return nil, e
		}
		var result []ScenarioChoice

		for i := range m.Slots {
			row := m.Players[9*i:]
			if row[0] >= 0 && row[1] != 0 && row[2] >= 0 {
				if e = add(&result, i, int(row[0]), int(row[2]), true, false, m.Names[5*i], m.Names[5*i+2]); e != nil {
					return nil, e
				}
			}
		}
		return result, nil
	} else {
		if len(m.Game) < 7 {
			return nil, errors.New("missing WorldBuilder setup options")
		}
		optionInfo, e := menuInfo(p, C.X5_OPTION)
		if e != nil {
			return nil, e
		}
		flags := m.Game[6:]
		enabled, e := scenarioFlags(&flags, len(optionInfo))
		if e != nil {
			return nil, e
		}
		i := int(C.x5_unrestricted_option_v1())
		freeLeaders := i >= 0 && i < len(enabled) && enabled[i] != 0
		return playableSeats(p, text, freeLeaders)
	}
}

type seatAppender func(*[]ScenarioChoice, int, int, int, bool, bool, string, string) error

func seatBuilder(p gamecore.Provider, text *gametext.Catalog) ([]BasicInfo, []BasicInfo, seatAppender, error) {
	civs, e := menuInfo(p, C.X5_CIV)
	if e != nil {
		return nil, nil, nil, e
	}
	leaders, e := menuInfo(p, C.X5_LEADER)
	if e != nil {
		return nil, nil, nil, e
	}

	add := func(result *[]ScenarioChoice, slot, c, l int, human, computer bool, cn, ln string) error {
		if c < 0 || c >= len(civs) || l < 0 || l >= len(leaders) {
			return fmt.Errorf("scenario slot %d refers to unavailable civilization/leader %d/%d", slot, c, l)
		}
		if cn == "" {
			cn = civs[c].TextKey
		}
		if ln == "" {
			ln = leaders[l].TextKey
		}
		cn, e = text.Plain(cn)
		if e != nil {
			return e
		}
		ln, e = text.Plain(ln)
		if e != nil {
			return e
		}
		*result = append(*result, ScenarioChoice{slot, civs[c].Type, leaders[l].Type, cn, ln, human, computer})
		return nil
	}

	return civs, leaders, add, nil
}
func playableSeats(p gamecore.Provider, text *gametext.Catalog, freeLeaders bool) ([]ScenarioChoice, error) {
	civs, leaders, add, e := seatBuilder(p, text)
	if e != nil {
		return nil, e
	}
	var result []ScenarioChoice
	for c := range civs {
		for l := range leaders {
			var cap [4]C.int32_t
			var f C.x5_failure
			if C.x5_setup_civ_v1(p.Handle, p.Base, C.int32_t(c), C.int32_t(l), &cap[0], &f) == 0 {
				return nil, errors.New(C.GoString(&f.text[0]))
			}
			if (cap[2] != 0 || freeLeaders) && (cap[0] != 0 || cap[1] != 0) {
				if e = add(&result, -1, c, l, cap[0] != 0, cap[1] != 0, "", ""); e != nil {
					return nil, e
				}
			}
		}
	}
	return result, nil
}

func PreviewScenarioSetup(p gamecore.Provider, text *gametext.Catalog, m ScenarioMetadata) (out ScenarioSetup, err error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return out, err
	}
	if !h.catalog.AllowsCustomScenario() {
		return out, errors.New("the selected mod disables Custom Scenario")
	}
	if !h.coresPrepared {
		if err = PrepareInitCores(p); err != nil {
			return out, err
		}
	}
	src, err := readScenarioSource(p, m)
	if err != nil {
		return out, err
	}
	out.Locks, err = src.locks(p)
	if err != nil {
		return out, err
	}
	out.Menu, err = MenuSetupChoices(p, text)
	if err != nil {
		return out, err
	}
	out.Source = src.settings
	if m.HasAuthoredPlayers() {
		out.Source.Seats, err = src.seats(m)
		if err != nil {
			return out, err
		}
		out.Names, err = scenarioPlayerNames(p, text, m, &out)
		if err != nil {
			return out, err
		}
	}
	if err = out.bindDefaults(); err != nil {
		return out, err
	}

	if out.Menu.AdvancedOption != "" && !out.Locks.AdvancedStart && !m.HasAuthoredPlayers() {
		out.SpeedPoints = make(map[string]int32)
		for _, speed := range out.Menu.Speed.Values {
			axes := AdvancedSettings{World: out.Source.World, Era: out.Source.Era, Speed: speed.Type}
			points, e := AdvancedStartDefault(p, axes)
			if e != nil {
				return out, e
			}
			out.SpeedPoints[speed.Type] = points
		}
	}
	return out, Check(p)
}

func scenarioPlayerNames(p gamecore.Provider, t *gametext.Catalog, m ScenarioMetadata, view *ScenarioSetup) (map[int][4]string, error) {

	civs, err := menuInfo(p, C.X5_CIV)
	if err != nil {
		return nil, err
	}
	names := make(map[int][4]string, len(view.Source.Seats))
	view.Menu.CivilizationHelp = make(map[string]string)
	for _, state := range view.Source.Seats {
		player := m.Players[9*state.Slot:]
		if int(player[0]) >= len(civs) || int(player[2]) >= len(view.Menu.Leaders) {
			return nil, errors.New("incomplete scenario player display catalog")
		}
		full, err := t.Plain(civs[player[0]].TextKey)
		if err != nil {
			return nil, err
		}
		short := view.Menu.CivilizationNames[state.Civilization]
		row := [4]string{view.Menu.Leaders[player[2]].Label, full, short[0], short[1]}
		for column, field := range [...]int{2, 0, 1, 3} {
			if override := m.Names[5*state.Slot+field]; override != "" {
				row[column], err = t.Plain(override)
				if err != nil {
					return nil, err
				}
			}
		}
		names[state.Slot] = row
		if player[1] != 0 {
			help, err := selectionHelp(p, -1, int(player[0]))
			if err != nil {
				return nil, err
			}
			view.Menu.CivilizationHelp[state.Civilization] = help
		}
	}
	return names, nil
}
