//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "setup.h"
*/
import "C"
import (
	"bonasusx5/internal/configfile"
	"bonasusx5/internal/gamecore"
	"errors"
	"fmt"
	"math"
	"unsafe"
)

func postMenuOwner(p gamecore.Provider) (*services, error) {
	if e := Check(p); e != nil {
		return nil, e
	}
	h := activeClient.Load().host
	if e := h.requirePostMenu(); e != nil {
		return nil, e
	}
	return h, nil
}

func (h *services) requirePostMenu() error {
	if !h.postMenu {
		return errors.New("operation requires completed SDK post-menu initialization")
	}
	return nil
}

func PrepareInitCores(p gamecore.Provider) error {
	host, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	return host.prepareInitCores(p)
}

func (host *services) prepareInitCores(p gamecore.Provider) error {
	if host.coresPrepared {
		return errors.New("SDK InitCores have already been prepared")
	}

	for _, key := range []string{"STANDARD_CLIMATE", "STANDARD_SEALEVEL", "STANDARD_ERA", "STANDARD_GAMESPEED", "STANDARD_TURNTIMER", "STANDARD_CALENDAR", "STANDARD_HANDICAP"} {
		if host.defineTypes[key] != "int" {
			return fmt.Errorf("unconverted InitCore default %s", key)
		}
		value, err := getDefineInt(p, key)
		if err != nil {
			return err
		}
		if value < 0 {
			return fmt.Errorf("unresolved InitCore default %s", key)
		}
	}
	var d C.x5_failure
	if C.x5_prepare_cores_v1(p.Handle, p.Base, &d) == 0 {
		return errors.New(C.GoString(&d.text[0]))
	}
	if e := Check(p); e != nil {
		return e
	}
	host.coresPrepared = true
	return nil
}

func resetSDKWorld(p gamecore.Provider) error {
	var failure C.x5_failure
	if C.x5_world_to_menu_v1(p.Handle, p.Base, &failure) == 0 {
		return errors.Join(errors.New(C.GoString(&failure.text[0])), Check(p))
	}
	return Check(p)
}

type setupFamily struct {
	names   []string
	indexes map[string]int
	flags   []bool
}
type setupCatalog map[int]setupFamily

func readSetupCatalog(p gamecore.Provider) (setupCatalog, error) {
	result := make(setupCatalog)
	for i := C.int32_t(C.X5_WORLD); i <= C.X5_VICTORY; i++ {
		var rows C.x5_info_types
		var d C.x5_failure
		if C.x5_setup_catalog_v1(p.Handle, p.Base, i, &rows, &d) == 0 {
			return nil, errors.New(C.GoString(&d.text[0]))
		}
		f := setupFamily{indexes: make(map[string]int)}
		for pos, row := range unsafe.Slice(rows.items, int(rows.count)) {
			name := C.GoString(row._type)
			if name != "" {
				f.indexes[name] = pos
			}
			f.names = append(f.names, name)
			f.flags = append(f.flags, row.default_value == 1)
		}
		C.x5_free_info_rows_v1(&rows)
		result[int(i)] = f
	}
	return result, nil
}
func (f setupFamily) resolve(symbol string, optional bool) (C.int32_t, error) {
	if symbol == "" && optional {
		return -1, nil
	}
	i, ok := f.indexes[symbol]
	if !ok {
		return -1, fmt.Errorf("unknown SDK family member %q", symbol)
	}
	return C.int32_t(i), nil
}
func (f setupFamily) name(i C.int32_t) (string, error) {
	if i < 0 || int(i) >= len(f.names) {
		return "", fmt.Errorf("invalid SDK family ordinal %d", i)
	}
	return f.names[i], nil
}
func setupFlags(f setupFamily, choices map[string]bool, count int, victory bool, bits string) ([]C.x5_setup_toggle, error) {
	if count > len(f.names) {
		return nil, errors.New("incomplete SDK enum-backed option family")
	}
	values := make([]C.x5_setup_toggle, count)
	for i := range values {
		values[i].index = C.int32_t(i)
		on := victory || f.flags[i]
		if bits != "EMPTY" && i < len(bits) {
			on = bits[i] == '1'
		}
		if on {
			values[i].enabled = 1
		}
	}
	for name, on := range choices {
		i, ok := f.indexes[name]
		if !ok || i >= count {
			return nil, fmt.Errorf("unknown active SDK option or victory %q", name)
		}
		if victory && f.flags[i] && !on {
			return nil, fmt.Errorf("SDK victory %s is permanent", name)
		}
		values[i].enabled = 0
		if on {
			values[i].enabled = 1
		}
	}
	return values, nil
}
func readSetupFlags(f setupFamily, values []C.x5_setup_toggle) map[string]bool {
	result := make(map[string]bool, len(values))
	for i, v := range values {
		result[f.names[i]] = v.enabled != 0
	}
	return result
}

func setupBits(values []C.x5_setup_toggle) string {
	bits := make([]byte, len(values))
	for i, v := range values {
		bits[i] = '0'
		if v.enabled != 0 {
			bits[i] = '1'
		}
	}
	return string(bits)
}

func (r GameSetupResult) remember(ini *configfile.Selected, mapName string, options, victories []C.x5_setup_toggle) error {
	for _, seat := range r.Seats {
		if seat.Slot == r.ActivePlayer && seat.Human {
			return ini.SetPreferences("GAME",
				configfile.Preference{Key: "Map", Value: mapName, Description: "Map script"},
				configfile.Preference{Key: "GameOptions", Value: setupBits(options), Description: "Game options"},
				configfile.Preference{Key: "VictoryConditions", Value: setupBits(victories), Description: "Victory conditions"},
				configfile.Preference{Key: "QuickHandicap", Value: seat.Handicap, Description: "Difficulty"},
				configfile.Preference{Key: "GameSpeed", Value: r.Speed, Description: "Game speed"},
				configfile.Preference{Key: "Era", Value: r.Era, Description: "Starting era"},
				configfile.Preference{Key: "SeaLevel", Value: r.SeaLevel, Description: "Sea level"},
				configfile.Preference{Key: "Climate", Value: r.Climate, Description: "Climate"},
				configfile.Preference{Key: "WorldSize", Value: r.World, Description: "World size"})
		}
	}
	return errors.New("cannot remember menu setup without an active human seat")
}

func ConfigureNewGame(p gamecore.Provider, setup GameSetup) (r GameSetupResult, err error) {
	host, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	if setup.ScenarioEdits != nil {
		return r, errors.New("scenario edits require a selected WorldBuilder map")
	}
	if host.gameConfigured {
		return r, errors.New("SDK game setup already applied")
	}
	maxTurns := host.catalog.MaxTurns()
	if setup.MaxTurns != nil {
		maxTurns = *setup.MaxTurns
	}
	if maxTurns < 0 {
		return r, errors.New("MaxTurns must be nonnegative")
	}
	cat, e := readSetupCatalog(p)
	if e != nil {
		return r, e
	}
	var caps [3]C.int32_t
	var d C.x5_failure
	if C.x5_setup_capacity_v1(p.Handle, p.Base, &caps[0], &d) == 0 {
		return r, errors.New(C.GoString(&d.text[0]))
	}
	if len(setup.Seats) == 0 {
		return r, errors.New("new game requires a participating seat")
	}
	f := C.x5_setup_fields{max_turns: C.int32_t(maxTurns), map_seed: C.uint32_t(setup.MapSeed), sync_seed: C.uint32_t(setup.SyncSeed), active: -1}
	fields := []struct {
		family   int
		name     string
		slot     *C.int32_t
		dest     *string
		optional bool
	}{
		{C.X5_WORLD, setup.World, &f.world, &r.World, false}, {C.X5_CLIMATE, setup.Climate, &f.climate, &r.Climate, true},
		{C.X5_SEA, setup.SeaLevel, &f.sea, &r.SeaLevel, true}, {C.X5_ERA, setup.Era, &f.era, &r.Era, true},
		{C.X5_SPEED, setup.Speed, &f.speed, &r.Speed, true},
	}
	worldRNG := &setupRandom{p, C.uint32_t(setup.SyncSeed)}
	seats := setup.Seats
	var selectedWorld WorldSettings
	if setup.WorldSettings != nil {
		selectedWorld, seats, e = resolveWorldSettings(p, cat, *setup.WorldSettings, worldRNG, seats, int(caps[0]))
		if e != nil {
			return r, e
		}
		f.world, f.climate, f.sea = C.int32_t(selectedWorld.World), C.int32_t(selectedWorld.Climate), C.int32_t(selectedWorld.SeaLevel)
	}
	for i, field := range fields {
		if setup.WorldSettings != nil && i < 3 {
			continue
		}
		*field.slot, e = cat[field.family].resolve(field.name, field.optional)
		if e != nil {
			return r, e
		}
	}
	prefs := host.catalog.StartPreferences()
	if setup.UseDefaultRules {
		prefs.OptionBits, prefs.VictoryBits = "EMPTY", "EMPTY"
	}
	options, e := setupFlags(cat[C.X5_OPTION], setup.Options, int(caps[2]), false, prefs.OptionBits)
	if e != nil {
		return r, e
	}
	victories, e := setupFlags(cat[C.X5_VICTORY], setup.Victories, len(cat[C.X5_VICTORY].names), true, prefs.VictoryBits)
	if e != nil {
		return r, e
	}
	freeLeaders := false
	if i := int(C.x5_unrestricted_option_v1()); i >= 0 && i < len(options) {
		freeLeaders = options[i].enabled != 0
	}
	resolved, fallback, e := resolveRandomSeats(p, cat, seats, setup.SyncSeed, freeLeaders)
	if e != nil {
		return r, e
	}
	native, active, e := planSeats(p, cat, resolved, int(caps[0]), int(caps[1]), freeLeaders, fallback)
	if e != nil {
		return r, e
	}
	if setup.AdvancedStartPoints != nil {
		f.edited_points = 1
		f.points = C.int32_t(*setup.AdvancedStartPoints)
	}
	f.active = active
	expectedSeats := append([]C.x5_setup_seat(nil), native...)
	if !host.coresPrepared {
		if e = PrepareInitCores(p); e != nil {
			return r, e
		}
	}
	if maxTurns > 0 {
		var total, pct, start C.int32_t
		if C.x5_setup_calendar_v1(p.Handle, p.Base, &f, &total, &pct, &start, &d) == 0 {
			return r, errors.New(C.GoString(&d.text[0]))
		}
		turn := int64(start)
		if turn == 0 {
			product := int64(total) * int64(pct)
			if product < math.MinInt32 || product > math.MaxInt32 {
				return r, errors.New("selected SDK calendar overflows its start-turn calculation")
			}
			turn = product / 100
		}
		if turn+int64(maxTurns) > math.MaxInt32 {
			return r, errors.New("MaxTurns and selected era overflow the SDK end turn")
		}
	}
	if C.x5_setup_apply_v1(p.Handle, p.Base, &f, unsafe.SliceData(native), C.size_t(len(native)), unsafe.SliceData(options), C.size_t(len(options)), unsafe.SliceData(victories), C.size_t(len(victories)), &d) == 0 {
		return r, errors.New(C.GoString(&d.text[0]))
	}
	if e = applyPlayerNames(p, setup.PlayerNames); e != nil {
		return r, e
	}
	if setup.WorldSettings != nil && (int32(f.world) != selectedWorld.World || int32(f.climate) != selectedWorld.Climate || int32(f.sea) != selectedWorld.SeaLevel) {
		return r, errors.New("SDK changed the accepted WorldSettings group")
	}
	for i, field := range fields {
		*field.dest, e = cat[field.family].name(*field.slot)
		if e != nil {
			return r, e
		}
		if !(setup.WorldSettings != nil && i < 3) && field.name != "" && *field.dest != field.name {
			return r, fmt.Errorf("SDK returned %s for requested %s", *field.dest, field.name)
		}
	}
	r.AdvancedStartPoints = int32(f.points)
	if setup.AdvancedStartPoints != nil && *setup.AdvancedStartPoints != r.AdvancedStartPoints {
		return r, errors.New("SDK returned another Advanced Start budget")
	}
	r.MaxTurns = int32(f.max_turns)
	if r.MaxTurns != maxTurns {
		return r, errors.New("SDK returned another turn limit")
	}
	r.MapSeed, r.SyncSeed, r.ActivePlayer = uint32(f.map_seed), uint32(f.sync_seed), int(f.active)
	if r.MapSeed != setup.MapSeed || r.SyncSeed != setup.SyncSeed {
		return r, errors.New("SDK game seeds differ from selection")
	}
	if f.active != active {
		return r, errors.New("SDK assigned another active player")
	}
	for i, seat := range native {
		want := expectedSeats[i]
		if seat.slot != want.slot || seat.team != want.team || seat.civ != want.civ || seat.leader != want.leader || seat.human != want.human || seat.color != want.color || (want.handicap >= 0 && seat.handicap != want.handicap) {
			return r, fmt.Errorf("SDK altered choices for seat %d", want.slot)
		}
		s := SeatState{Slot: int(seat.slot), Team: int(seat.team), NetID: int(seat.net), Claim: int(seat.claim), Human: seat.human != 0}
		for _, item := range []struct {
			family int
			id     C.int32_t
			dest   *string
		}{{C.X5_CIV, seat.civ, &s.Civilization}, {C.X5_LEADER, seat.leader, &s.Leader}, {C.X5_HANDICAP, seat.handicap, &s.Handicap}, {C.X5_COLOR, seat.color, &s.Color}} {
			*item.dest, e = cat[item.family].name(item.id)
			if e != nil {
				return r, e
			}
		}
		r.Seats = append(r.Seats, s)
	}
	r.Options, r.Victories = readSetupFlags(cat[C.X5_OPTION], options), readSetupFlags(cat[C.X5_VICTORY], victories)
	for k, v := range setup.Options {
		if r.Options[k] != v {
			return r, fmt.Errorf("SDK changed option %s", k)
		}
	}
	for k, v := range setup.Victories {
		if r.Victories[k] != v {
			return r, fmt.Errorf("SDK changed victory %s", k)
		}
	}
	if e = Check(p); e != nil {
		return r, e
	}
	host.worldSetupRandom = worldRNG
	host.gameConfigured = true
	r.Stage = "InitCore configured"
	if setup.RememberForMap != "" {
		if e := r.remember(host.applicationINI, setup.RememberForMap, options, victories); e != nil {
			return r, fmt.Errorf("save new game preferences: %w", e)
		}
	}
	return r, nil
}

func planSeats(p gamecore.Provider, cat setupCatalog, seats []Seat, maxSlots, maxTeams int, freeLeaders bool, fallback map[int]bool) ([]C.x5_setup_seat, C.int32_t, error) {
	var e error
	var d C.x5_failure
	active := C.int32_t(-1)
	native := make([]C.x5_setup_seat, len(seats))
	used := make(map[int]bool)
	for i, seat := range seats {
		if seat.Slot < 0 || seat.Slot >= maxSlots || used[seat.Slot] {
			return nil, -1, fmt.Errorf("invalid or duplicate player slot %d for SDK capacity %d", seat.Slot, maxSlots)
		}
		used[seat.Slot] = true
		team := seat.Slot
		if seat.Team != nil {
			team = *seat.Team
		}
		if team < 0 || team >= maxTeams {
			return nil, -1, fmt.Errorf("invalid team %d for SDK capacity %d", team, maxTeams)
		}
		n := &native[i]
		n.slot, n.team = C.int32_t(seat.Slot), C.int32_t(team)
		for _, v := range []struct {
			family   int
			name     string
			slot     *C.int32_t
			optional bool
		}{
			{C.X5_CIV, seat.Civilization, &n.civ, false}, {C.X5_LEADER, seat.Leader, &n.leader, false},
			{C.X5_HANDICAP, seat.Handicap, &n.handicap, true}, {C.X5_COLOR, seat.Color, &n.color, true},
		} {
			*v.slot, e = cat[v.family].resolve(v.name, v.optional)
			if e != nil {
				return nil, -1, fmt.Errorf("seat %d: %w", seat.Slot, e)
			}
		}
		var info [4]C.int32_t
		if C.x5_setup_civ_v1(p.Handle, p.Base, n.civ, n.leader, &info[0], &d) == 0 {
			return nil, -1, errors.New(C.GoString(&d.text[0]))
		}
		if info[2] == 0 && !freeLeaders && !fallback[seat.Slot] {
			return nil, -1, fmt.Errorf("%s cannot lead %s with current game options", seat.Leader, seat.Civilization)
		}
		role := 1
		if seat.Human {
			role = 0
		}
		eligible := info[role] != 0

		if !eligible && !freeLeaders && info[2] != 0 {
			var other [4]C.int32_t
			for ci := range cat[C.X5_CIV].names {
				if C.x5_setup_civ_v1(p.Handle, p.Base, C.int32_t(ci), n.leader, &other[0], &d) == 0 {
					return nil, -1, errors.New(C.GoString(&d.text[0]))
				}
				if other[role] != 0 && other[2] != 0 {
					eligible = true
					break
				}
			}
		}
		if !eligible {
			return nil, -1, fmt.Errorf("civilization %s and leader %s are unavailable to slot %d", seat.Civilization, seat.Leader, seat.Slot)
		}
		if seat.Human {
			if active != -1 {
				return nil, -1, errors.New("single-player setup has multiple local human seats")
			}
			active = n.slot
			n.human = 1
		}
		if n.color < 0 {
			n.color = info[3]
		}
		if _, e = cat[C.X5_COLOR].name(n.color); e != nil {
			return nil, -1, e
		}
	}
	return native, active, nil
}

func applyPlayerNames(p gamecore.Provider, names *[4]string) error {
	var d C.x5_failure

	if names != nil {
		for field, value := range names {
			if value == "" {
				continue
			}
			runes := sdkUnits([]rune(value))
			if C.x5_set_player_name(p.Handle, p.Base, C.int(field), (*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(runes))), C.size_t(len(runes)), &d) == 0 {
				return errors.New(C.GoString(&d.text[0]))
			}
		}
	}
	return Check(p)
}
