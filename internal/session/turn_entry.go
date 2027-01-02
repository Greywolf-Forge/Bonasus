//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "turn_entry.h"
#include "basic.h"
#include "players.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
	"unsafe"
)

type TurnEntry struct {
	ActivePlayer, Turn, Elapsed, Slice, ActiveTurns int
	ClockMillis                                     uint32
	GraphicsInitialized, PreGameStart               bool
	SelectedUnits                                   []UnitRef
}
type UnitRef struct{ Owner, ID int }

func PrepareTurn(p gamecore.Provider) (r TurnEntry, e error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	m := h.mapScript
	if m == nil || !m.readyForEntry() || m.turnPrepared {
		return r, errors.New("turn setup requires fresh finalized world")
	}
	r, e = prepareTurn(p, h)
	if e == nil {
		m.turnPrepared = true
	}
	return r, e
}

func prepareTurn(p gamecore.Provider, h *services) (r TurnEntry, e error) {
	v, e := prepareWorldGraphics(p, h)
	if e != nil {
		return r, e
	}

	if h.cold != nil && h.plots.live && v.graphics != 0 {
		if e = SetSoundSelectionReady(p, true); e != nil {
			return r, e
		}
	}

	if e = h.resetMainCameraAfterLoading(p); e != nil {
		return r, e
	}
	var f C.x5_failure
	for _, phase := range []C.int32_t{C.X5_T_SELECTION, C.X5_T_STATISTICS, C.X5_T_CLOCK} {
		if C.x5_turn_entry_v1(p.Handle, p.Base, phase, &v, &f) == 0 {
			e = errors.New(C.GoString(&f.text[0]))
			h.fail(e)
			return r, e
		}
		if e = Check(p); e != nil {
			return r, e
		}
		if phase != C.X5_T_SELECTION {
			continue
		}
		if h.plots.live {
			if h.mapProfile != nil && h.showYields != h.mapProfile.Yields {
				if e = h.toggleYieldVisibility(p); e != nil {
					return r, e
				}
			}

			if e = h.updateYieldSymbols(p); e != nil {
				return r, e
			}
		}

		if e = h.closeForms(p); e != nil {
			return r, e
		}
	}
	r = TurnEntry{ActivePlayer: int(v.active), Turn: int(v.turn), Elapsed: int(v.elapsed), Slice: int(v.slice), ActiveTurns: int(v.active_turns), ClockMillis: uint32(v.millis), GraphicsInitialized: v.graphics != 0}
	if h.plots.live {
		if r.PreGameStart, e = prepareClientUI(p, h); e != nil {
			h.fail(e)
			return r, e
		}
	}

	if e := h.initializeMapSigns(); e != nil {
		return TurnEntry{}, e
	}

	if e := h.loadWallModels(p); e != nil {
		return TurnEntry{}, e
	}
	for _, u := range h.selected {
		r.SelectedUnits = append(r.SelectedUnits, UnitRef{int(u.owner), int(u.id)})
	}
	return r, nil
}

func prepareClientUI(p gamecore.Provider, h *services) (bool, error) {
	if h.python == nil {
		return false, errors.New("graphical world requires the application interpreter")
	}
	var f C.x5_failure
	if C.x5_focus_starting_capital_v1(C.uintptr_t(activeClient.Load().token), p.Handle, p.Base, &f) == 0 {
		return false, errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return false, err
	}

	if h.mainCamera != nil && !h.cameraLooked && len(h.selected) != 0 {
		if err := h.applySelectionCamera(p); err != nil {
			return false, err
		}
	}
	result, err := h.python.call("CvAppInterface", "preGameStart", nil, VoidCall)
	if err != nil {
		return false, err
	}
	h.plotLayoutReady = result.Called
	return result.Called, Check(p)
}

//export x5_popup_target
func x5_popup_target(token C.uintptr_t, requested, active, count C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	if requested == -1 {
		requested = active
	}
	if requested == -1 {
		return -1
	}
	if requested < 0 || requested >= count {
		h.fail(errors.New("popup recipient outside active SDK"))
		return -1
	}
	return requested
}

type PendingPopup struct {
	Player, Type        int
	Text                string
	Data1, Data2, Data3 int
}
type GameStartReceipt struct {
	FinalInitialized    bool
	Pending             []PendingPopup
	Headless            bool
	SoundSelectionReady *bool
}

func ReportGameStart(p gamecore.Provider) (r GameStartReceipt, e error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	m := h.mapScript
	if m == nil || !m.turnPrepared || m.gameStartReported || !h.appInitialized || h.python == nil {
		return r, errors.New("GameStart requires one prepared application world")
	}
	if e = h.reportLifecycleEvent(p, 2); e != nil {
		h.fail(e)
		return r, e
	}
	if e = m.confirmGameStart(p); e != nil {
		h.fail(e)
		return r, e
	}
	m.gameStartReported = true
	r.FinalInitialized = m.finalized
	r.Pending, e = ReadPendingPopups(p)
	r.Headless = !h.mappedClient
	if h.selectionReady != nil {
		v := *h.selectionReady
		r.SoundSelectionReady = &v
	}
	return r, e
}

func ReadPendingPopups(p gamecore.Provider) ([]PendingPopup, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	if !h.playersStarted && (h.cold == nil || h.cold.playerBytes <= 0) {
		return nil, errors.New("popup queues require initialized native players")
	}
	var q C.x5_pending_popups
	var f C.x5_failure
	if C.x5_pending_popups_v1(p.Handle, p.Base, &q, &f) == 0 {
		e = errors.New(C.GoString(&f.text[0]))
		h.fail(e)
		return nil, e
	}
	defer C.x5_free_popups_v1(q.rows)
	var rows []PendingPopup
	for _, row := range unsafe.Slice(q.rows, int(q.count)) {
		text, e := wideText(row.text, row.count)
		if e != nil {
			return nil, e
		}
		rows = append(rows, PendingPopup{Player: int(row.owner), Type: int(row.kind), Text: text, Data1: int(row.data1), Data2: int(row.data2), Data3: int(row.data3)})
	}
	return rows, Check(p)
}

func BindPlayerOptions(p gamecore.Provider, values []bool) error {
	if e := Check(p); e != nil {
		return e
	}
	h := activeClient.Load().host
	if h.playerPreferences != nil && h.postMenu && len(h.playerPreferences) != len(values) {
		return errors.New("PFL player option count differs from the active SDK")
	}
	h.playerPreferences = values
	return nil
}

func ResetPlayerOptions(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	var counts [2]C.int32_t
	var failure C.x5_failure
	if C.x5_option_counts_v1(p.Handle, p.Base, &counts[0], &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if int(counts[0]) != len(h.playerPreferences) {
		return errors.New("selected profile does not match active SDK player option count")
	}
	for i := range h.playerPreferences {
		var value C.int
		if C.x5_player_option_default_v1(p.Handle, p.Base, C.int(i), &value, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		if err := h.setPlayerOption(p, i, value != 0); err != nil {
			return err
		}
	}
	return nil
}

func (h *services) setPlayerOption(p gamecore.Provider, index int, value bool) error {
	h.playerPreferences[index] = value
	active, count, err := dealSeat(p)
	if err != nil || active == -1 {
		return err
	}
	if active < 0 || active >= count {
		return errors.New("invalid player for option notification")
	}
	h.transport.enqueue(localMessage{app: playerOptionMessage{int32(active), index, value}})
	return nil
}

type playerOptionMessage struct {
	player int32
	index  int
	value  bool
}

func (m playerOptionMessage) execute(p gamecore.Provider) error {
	var f C.x5_failure
	if C.x5_set_player_option_v2(p.Handle, p.Base, C.int32_t(m.player), C.int(m.index), C.int(truth(m.value)), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}

	if err := Check(p); err != nil {
		return err
	}
	activeClient.Load().host.setDirty(C.X5_SELECTION_BUTTONS_DIRTY, true)
	return nil
}

//export x5_option_service
func x5_option_service(token C.uintptr_t, index, write, value C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if index < 0 || int(index) >= len(h.playerPreferences) {
		h.fail(errors.New("unavailable active player preference"))
		return 0
	}
	if write == 0 {
		return truth(h.playerPreferences[index])
	}
	p := activeClient.Load().provider
	if err := h.setPlayerOption(p, int(index), value != 0); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

type TurnSlice struct {
	GreatWall                                                     *WallActivity  `json:",omitempty"`
	VisualRevision                                                uint64         `json:",omitempty"`
	Statistics                                                    *VictoryReport `json:",omitempty"`
	MotionCount                                                   uint64
	LastMotion                                                    *EntityMotion `json:",omitempty"`
	GameState, Winner, Victory, HumansAlive                       int
	Turn, Slice, Elapsed, ActiveTurns, LocalPlayer, Units, Cities int
	AdvancedStartPoints                                           int
	WorldCities                                                   int
	LocalTurn, GameOver                                           bool

	LocalKnown, LocalHuman, LocalAlive bool
	LocalTeam                          int
}

func UpdateGame(p gamecore.Provider) (TurnSlice, error) {
	return inspectSlice(p, true)
}

func ReadTurnSlice(p gamecore.Provider) (TurnSlice, error) { return inspectSlice(p, false) }

func (s TurnSlice) HasVictory() bool { return s.Winner >= 0 || s.Victory >= 0 }

func inspectSlice(p gamecore.Provider, advance bool) (r TurnSlice, e error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	if !h.localGameActive() {
		return r, errors.New("SDK turn slice requires a started or resumed world")
	}
	if advance {
		if e = h.transport.beforeGameUpdate(p); e != nil {
			return r, e
		}
	}
	var v C.x5_turn_slice
	var f C.x5_failure
	if C.x5_inspect_slice_v1(p.Handle, p.Base, truth(advance), &v, &f) == 0 {
		e = errors.New(C.GoString(&f.text[0]))
		h.fail(e)
		return r, e
	}
	if e = Check(p); e != nil {
		return r, e
	}
	r = TurnSlice{LocalKnown: v.local_known != 0, LocalHuman: v.local_human != 0, LocalAlive: v.local_alive != 0, LocalTeam: int(v.local_team), AdvancedStartPoints: int(v.local_advanced_points), VisualRevision: h.entities.visualRevision, MotionCount: h.entities.motions, GameState: int(v.game_state), GameOver: v.game_over != 0, WorldCities: int(v.world_cities), Winner: int(v.winner), Victory: int(v.victory), HumansAlive: int(v.humans), Turn: int(v.turn), Slice: int(v.slice), Elapsed: int(v.elapsed), ActiveTurns: int(v.active_turns), LocalPlayer: int(v.local), Units: int(v.units), Cities: int(v.cities), LocalTurn: v.local_turn != 0}
	r.GreatWall = h.walls.activity()
	if h.victoryReport != nil {
		report := *h.victoryReport
		r.Statistics = &report
	}
	if h.entities.motions > 0 {
		m := h.entities.lastMotion
		r.LastMotion = &m
	}
	return r, nil
}
