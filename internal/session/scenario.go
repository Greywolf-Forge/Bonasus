//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "scenario.h"
#include "setup.h"
#include "setup_points.h"
#include "layout.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gamecore"
)

type scenarioSource struct {
	catalog  setupCatalog
	schema   C.x5_scenario_schema
	game     scenarioGame
	settings GameSetupResult
}

func readScenarioSource(p gamecore.Provider, m ScenarioMetadata) (scenarioSource, error) {
	cat, e := readSetupCatalog(p)
	if e != nil {
		return scenarioSource{}, e
	}
	var s C.x5_scenario_schema
	var f C.x5_failure
	if C.x5_scenario_schema_v1(p.Handle, p.Base, &s, &f) == 0 {
		return scenarioSource{}, errors.New(C.GoString(&f.text[0]))
	}
	if m.Slots != int(s.slots) || len(m.Players) != 9*m.Slots || len(m.Names) != 5*m.Slots {
		return scenarioSource{}, errors.New("scenario and SDK player table disagree")
	}
	if int(s.options) > len(cat[C.X5_OPTION].names) {
		return scenarioSource{}, errors.New("incomplete SDK scenario option family")
	}
	game, e := decodeScenarioGame(m.Game, scenarioLimits{
		era: int32(s.era), speed: int32(s.speed), calendars: int32(s.calendars),
		options: int(s.options), multiplayer: int(s.multiplayer), controls: int(s.controls),
		permanent: cat[C.X5_VICTORY].flags,
	})
	if e != nil {
		return scenarioSource{}, e
	}
	res := GameSetupResult{MaxTurns: game.maxTurns, AdvancedStartPoints: game.advanced}
	for _, pair := range []struct {
		id     int
		family int32
		dst    *string
	}{{C.X5_WORLD, game.world, &res.World}, {C.X5_CLIMATE, game.climate, &res.Climate}, {C.X5_SEA, game.sea, &res.SeaLevel}, {C.X5_ERA, game.era, &res.Era}, {C.X5_SPEED, game.speed, &res.Speed}} {
		*pair.dst, e = cat[pair.id].name(C.int32_t(pair.family))
		if e != nil {
			return scenarioSource{}, e
		}
	}
	res.Options = make(map[string]bool)
	for i, b := range game.options {
		res.Options[cat[C.X5_OPTION].names[i]] = b != 0
	}
	res.Victories = make(map[string]bool)
	for i, b := range game.victories {
		res.Victories[cat[C.X5_VICTORY].names[i]] = b != 0
	}
	return scenarioSource{catalog: cat, schema: s, game: game, settings: res}, nil
}

func (source *scenarioSource) seats(m ScenarioMetadata) ([]SeatState, error) {
	cat, s := source.catalog, source.schema
	var seats []SeatState
	if err := m.validateOwners(); err != nil {
		return nil, err
	}
	for i := range m.Slots {
		row := m.Players[i*9 : (i+1)*9]
		if row[0] == -1 || row[2] == -1 {
			continue
		}
		state := SeatState{Slot: i, Team: int(row[4])}
		for _, f := range []struct {
			family, j int
			dst       *string
		}{{C.X5_CIV, 0, &state.Civilization}, {C.X5_LEADER, 2, &state.Leader}, {C.X5_HANDICAP, 3, &state.Handicap}, {C.X5_COLOR, 5, &state.Color}} {
			if f.j == 5 && row[5] == -1 {
				continue
			}
			name, e := cat[f.family].name(C.int32_t(row[f.j]))
			if e != nil {
				return nil, e
			}
			*f.dst = name
		}
		if row[4] < 0 || row[4] >= int32(s.teams) || row[6] < -1 || row[6] >= int32(s.art_styles) {
			return nil, fmt.Errorf("scenario player %d has team %d/%d or art style %d/%d outside the SDK family", i, row[4], s.teams, row[6], s.art_styles)
		}
		for _, name := range m.Names[i*5 : (i+1)*5] {
			if strings.IndexByte(name, 0) >= 0 {
				return nil, errors.New("scenario labels cannot contain NUL")
			}
		}
		seats = append(seats, state)
	}
	return seats, nil
}

func (source *scenarioSource) locks(p gamecore.Provider) (ScenarioLocks, error) {
	infos, err := menuInfo(p, C.X5_FORCE_CONTROL)
	if err != nil {
		return ScenarioLocks{}, err
	}
	names := make([]string, len(infos))
	for i, info := range infos {
		names[i] = info.Type
	}
	return scenarioLocks(names, source.game.controls)
}

func (source *scenarioSource) accept(p gamecore.Provider, d ScenarioEdits, authored bool) (GameSetupResult, ScenarioLocks, error) {
	locks, err := source.locks(p)
	if err != nil {
		return GameSetupResult{}, locks, err
	}
	var visible [2][]SetupToggle
	advanced := int(C.x5_advanced_option_v1())
	allowPoints := false
	for group, family := range []int{C.X5_OPTION, C.X5_VICTORY} {
		cat := source.catalog[family]
		count := len(cat.names)
		if group == 0 {
			count = len(source.game.options)
		}
		for i, name := range cat.names[:count] {
			ok, err := setupToggleVisible(p, cat, i, group == 1)
			if err != nil {
				return GameSetupResult{}, locks, err
			}
			if !ok {
				continue
			}
			visible[group] = append(visible[group], SetupToggle{Type: name})
			if group == 0 && i == advanced {
				allowPoints = true
			}
		}
	}
	locks.AdvancedStart = locks.AdvancedStart || !allowPoints
	res, err := d.accepted(source.settings, locks, visible[0], visible[1])
	if err != nil {
		return GameSetupResult{}, locks, err
	}
	if !authored && d.AdvancedStartPoints == nil && !locks.AdvancedStart && source.game.advanced == 0 {
		res.AdvancedStartPoints, err = AdvancedStartDefault(p, AdvancedSettings{World: res.World, Era: res.Era, Speed: res.Speed})
	}
	return res, locks, err
}

type scenarioCommit struct {
	speed, handicap    C.int32_t
	options, victories []C.x5_setup_toggle
}

func (source *scenarioSource) prepareEdits(res *GameSetupResult, chosen int, d *ScenarioEdits) (draft scenarioCommit, err error) {
	cat := source.catalog
	if draft.speed, err = cat[C.X5_SPEED].resolve(res.Speed, false); err != nil {
		return draft, err
	}
	handicap := ""
	for i := range res.Seats {
		seat := &res.Seats[i]
		if seat.Slot == chosen {
			if d.Handicap != "" {
				seat.Handicap = d.Handicap
			}
			handicap = seat.Handicap
			break
		}
	}
	if draft.handicap, err = cat[C.X5_HANDICAP].resolve(handicap, false); err != nil {
		return draft, err
	}
	draft.options, err = setupFlags(cat[C.X5_OPTION], res.Options, len(source.game.options), false, "EMPTY")
	if err != nil {
		return draft, err
	}
	draft.victories, err = setupFlags(cat[C.X5_VICTORY], res.Victories, len(source.game.victories), true, "EMPTY")
	return draft, err
}

func (draft scenarioCommit) apply(p gamecore.Provider, cat setupCatalog, chosen int, res GameSetupResult, d *ScenarioEdits) error {
	var failure C.x5_failure
	if C.x5_scenario_edit_v1(p.Handle, p.Base, C.int32_t(chosen), draft.speed, draft.handicap, C.int32_t(res.AdvancedStartPoints),
		unsafe.SliceData(draft.options), C.size_t(len(draft.options)), unsafe.SliceData(draft.victories), C.size_t(len(draft.victories)), &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if !maps.Equal(readSetupFlags(cat[C.X5_OPTION], draft.options), res.Options) ||
		!maps.Equal(readSetupFlags(cat[C.X5_VICTORY], draft.victories), res.Victories) {
		return errors.New("SDK changed scenario rules")
	}
	return applyPlayerNames(p, d.PlayerNames)
}

func ConfigureScenario(p gamecore.Provider, m ScenarioMetadata, seat int, setup GameSetup) (res GameSetupResult, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return res, e
	}
	if setup.WorldSettings != nil {
		return res, errors.New("WorldSettings belongs to generated maps; WorldBuilder keeps its authored world settings")
	}
	if h.gameConfigured || h.mapScript == nil || !assets.IsWorldBuilder(m.Path) || filepath.Base(m.Path) != h.mapScript.name {
		return res, errors.New("scenario requires its selected WorldBuilder identity on a fresh world")
	}
	if name := assets.ScenarioMod(m.Mod); name != "" && !strings.EqualFold(name, h.catalog.ModName()) {
		return res, fmt.Errorf("scenario mod %q differs from active %q", name, h.catalog.ModName())
	}
	if !h.coresPrepared {
		if e = PrepareInitCores(p); e != nil {
			return res, e
		}
	}
	source, e := readScenarioSource(p, m)
	if e != nil {
		return res, e
	}
	cat, s, g := source.catalog, source.schema, source.game
	res = source.settings
	for _, v := range []struct{ name, chosen, authored string }{{"world", setup.World, res.World}, {"climate", setup.Climate, res.Climate}, {"sea level", setup.SeaLevel, res.SeaLevel}, {"era", setup.Era, res.Era}, {"speed", setup.Speed, res.Speed}} {
		if v.chosen != "" && v.chosen != v.authored {
			return res, fmt.Errorf("scenario %s is %q, setup requests %q", v.name, v.authored, v.chosen)
		}
	}
	if setup.MaxTurns != nil && *setup.MaxTurns != g.maxTurns {
		return res, errors.New("setup conflicts with scenario turn limit")
	}
	for _, pair := range []struct{ requested, actual map[string]bool }{{setup.Options, res.Options}, {setup.Victories, res.Victories}} {
		for name, v := range pair.requested {
			if got, ok := pair.actual[name]; !ok || got != v {
				return res, fmt.Errorf("setup conflicts with scenario option %q", name)
			}
		}
	}
	chosen := seat
	noPlayers := !m.HasAuthoredPlayers()
	edits := setup.ScenarioEdits
	var locks ScenarioLocks
	if edits != nil {
		if !h.catalog.AllowsCustomScenario() {
			return res, errors.New("the selected mod disables Custom Scenario")
		}
		res, locks, e = source.accept(p, *edits, !noPlayers)
		if e != nil {
			return res, e
		}
	}
	if noPlayers {
		if len(setup.Seats) == 0 {
			return res, errors.New("WorldBuilder map without authored players requires --setup with civilization choices")
		}
		anyLeader := false
		if i := int(C.x5_unrestricted_option_v1()); i >= 0 && i < len(g.options) {
			anyLeader = res.Options[cat[C.X5_OPTION].names[i]]
		}
		seats := setup.Seats
		var fallback map[int]bool
		if edits != nil {
			if locks.Handicap {
				for _, candidate := range seats {
					if !candidate.Human || candidate.Handicap == "" {
						continue
					}
					id, err := cat[C.X5_HANDICAP].resolve(candidate.Handicap, false)
					if err != nil || id != s.handicap {
						return res, errors.New("scenario locks handicap")
					}
				}
			}
			seats, fallback, e = resolveRandomSeats(p, cat, seats, setup.SyncSeed, anyLeader)
			if e != nil {
				return res, e
			}
		}
		choices, active, err := planSeats(p, cat, seats, int(s.slots), int(s.teams), anyLeader, fallback)
		if err != nil {
			return res, err
		}
		if seat >= 0 && seat != int(active) {
			return res, errors.New("scenario slot differs from selected human seat")
		}
		chosen = int(active)
		m.Players = append([]int32(nil), m.Players...)
		for _, choice := range choices {
			row := m.Players[int(choice.slot)*9:]
			row[0] = int32(choice.civ)
			row[1] = 1
			row[2] = int32(choice.leader)
			row[3] = int32(choice.handicap)
			if row[3] < 0 {
				row[3] = int32(s.handicap)
			}
			row[4] = int32(choice.team)
			row[5] = int32(choice.color)
			row[6] = -1
		}
	} else if len(setup.Seats) != 0 {
		return res, errors.New("this WorldBuilder source defines its players; choose with --scenario-slot")
	}

	res.Seats, e = source.seats(m)
	if e != nil {
		return res, e
	}
	for _, state := range res.Seats {
		if chosen < 0 && m.Players[9*state.Slot+1] != 0 {
			chosen = state.Slot
		}
	}
	if chosen < 0 || chosen >= m.Slots || m.Players[9*chosen] == -1 || m.Players[9*chosen+2] == -1 || m.Players[9*chosen+1] == 0 {
		return res, errors.New("selected scenario player is not a playable authored seat")
	}
	var draft scenarioCommit
	if edits != nil {
		draft, e = source.prepareEdits(&res, chosen, edits)
		if e != nil {
			return res, e
		}
	}
	name := sdkUnits([]rune(h.mapScript.name))
	ptr := func(b []byte) *C.uint8_t { return (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(b))) }
	v := C.x5_scenario_game{
		world: C.int32_t(g.world), climate: C.int32_t(g.climate), sea: C.int32_t(g.sea),
		era: C.int32_t(g.era), speed: C.int32_t(g.speed), calendar: C.int32_t(g.calendar),
		turn: C.int32_t(g.turn), max_turns: C.int32_t(g.maxTurns), elimination: C.int32_t(g.elimination),
		advanced: C.int32_t(g.advanced), score: C.int32_t(g.score),
		map_seed: C.uint32_t(setup.MapSeed), sync_seed: C.uint32_t(setup.SyncSeed),
	}
	var f C.x5_failure
	ok := C.x5_scenario_game_v1(p.Handle, p.Base, &v, (*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(name))), C.size_t(len(name)), truth(noPlayers),
		ptr(g.options), C.size_t(len(g.options)), ptr(g.multiplayer), C.size_t(len(g.multiplayer)),
		ptr(g.controls), C.size_t(len(g.controls)), ptr(g.victories), C.size_t(len(g.victories)), &f)
	check := func(ok C.int) error {
		if ok == 0 {
			h.fail(errors.New(C.GoString(&f.text[0])))
		}
		return Check(p)
	}
	if e = check(ok); e != nil {
		return res, e
	}
	for i := range res.Seats {
		state := &res.Seats[i]
		id := state.Slot
		row := m.Players[id*9 : (id+1)*9]
		var labels []C.x5_wide
		for _, label := range m.Names[id*5 : (id+1)*5] {
			labels = append(labels, sdkUnits([]rune(label))...)
			labels = append(labels, 0)
		}
		state.Human = id == chosen
		setupStatus, finalStatus := s.computer, s.computer
		if row[1] != 0 {
			setupStatus = s.open
		}
		if state.Human {
			finalStatus = s.taken
		}
		if e = check(C.x5_scenario_player_v1(p.Handle, p.Base, C.int32_t(id), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(row))), (*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(labels))), C.size_t(len(labels)), C.int(setupStatus), C.int(finalStatus), truth(noPlayers), &f)); e != nil {
			return res, e
		}
	}
	if e = check(C.x5_scenario_ready_v1(p.Handle, p.Base, C.int32_t(chosen), C.int32_t(len(res.Seats)), C.int32_t(truth(noPlayers)), &f)); e != nil {
		return res, e
	}
	for i := range res.Seats {
		seat := &res.Seats[i]
		var v [3]C.int32_t
		if e = check(C.x5_scenario_slot_v1(p.Handle, p.Base, C.int32_t(seat.Slot), &v[0], &f)); e != nil {
			return res, e
		}
		if seat.Human != (v[2] != 0) {
			return res, errors.New("SDK scenario human slot differs from selection")
		}
		seat.NetID, seat.Claim = int(v[0]), int(v[1])
	}
	if edits != nil {
		if e = draft.apply(p, cat, chosen, res, edits); e != nil {
			h.fail(e)
			return res, e
		}
	}
	h.gameConfigured = true
	res.Stage = "Scenario InitCore configured"
	res.ActivePlayer = chosen
	res.MapSeed, res.SyncSeed = setup.MapSeed, setup.SyncSeed
	return res, nil
}

func ApplyScenarioMap(p gamecore.Provider, apply func() error) (layout Layout, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return layout, e
	}
	m := h.mapScript
	if m == nil || !assets.IsWorldBuilder(m.name) || !h.playersStarted || h.mapAllocated || h.layoutInspected || apply == nil {
		return layout, errors.New("scenario map requires its initialized players and fresh map")
	}
	var f C.x5_failure
	if C.x5_scenario_finders_v1(p.Handle, p.Base, &f) == 0 {
		return layout, errors.New(C.GoString(&f.text[0]))
	}
	if e = h.signs.begin(activeClient.Load().token); e != nil {
		return layout, e
	}
	if e = apply(); e != nil {
		h.fail(e)
		return layout, e
	}
	if e = Check(p); e != nil {
		return layout, e
	}
	layout, e = allocatedLayout(p)
	if e != nil {
		return layout, e
	}
	m.grid = layout
	m.elementsReady = true
	m.terrainReady = true
	h.mapAllocated = true
	h.layoutInspected = true
	return layout, nil
}
