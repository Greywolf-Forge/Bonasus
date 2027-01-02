//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "players.h"
*/
import "C"
import (
	"bonasusx5/internal/platform"
	"errors"
	"runtime/cgo"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/async"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/processinput"
	"bonasusx5/internal/userprofile"
)

const sliceMilliseconds = 250

//export x5_mission_tick_ms
func x5_mission_tick_ms() C.int { return sliceMilliseconds }

type InputState struct {
	cursor             atomic.Pointer[CursorArt]
	cursorChanges      async.Inbox[CursorArt]
	buttons            atomic.Uint32
	wheel              int32
	requestGroundFocus atomic.Bool
	eventButtons       uint32
	hover              atomic.Pointer[GroundHover]
	modifiers          atomic.Uint32
	eventModifiers     uint32
	focused            atomic.Bool
}

const (
	modifierAlt uint32 = 1 << iota
	modifierControl
	modifierShift
)

func (i *InputState) currentModifiers() uint32 {
	if i == nil {
		return 0
	}
	if i.eventModifiers != 0 {
		return i.eventModifiers & (modifierAlt | modifierControl | modifierShift)
	}
	return i.modifiers.Load()
}
func (i *InputState) modifier(mask uint32) int32 {
	if i.currentModifiers()&mask != 0 {
		return 1
	}
	return 0
}
func modifierBits(alt, control, shift bool) uint32 {
	var bits uint32
	if alt {
		bits |= modifierAlt
	}
	if control {
		bits |= modifierControl
	}
	if shift {
		bits |= modifierShift
	}
	return bits
}
func (i *InputState) SetModifiers(alt, control, shift bool) {
	i.modifiers.Store(modifierBits(alt, control, shift))
}
func (i *InputState) useEventModifiers(alt, control, shift bool) func() {
	previous := i.eventModifiers

	const active = 1 << 31
	i.eventModifiers = active | modifierBits(alt, control, shift)
	return func() { i.eventModifiers = previous }
}

func InputKeyDown(p gamecore.Provider, key int32, modifier uint32) (bool, error) {
	if err := Check(p); err != nil {
		return false, err
	}
	h := activeClient.Load().host
	if modifier != 0 {
		return h.input.modifier(modifier) != 0, nil
	}
	return h.processInput != nil && h.processInput.Pressed(key), nil
}

func UsePointerModifiers(p gamecore.Provider, alt, ctrl, shift bool) (func(), error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	input := activeClient.Load().host.input
	if input == nil {
		return nil, nil
	}
	return input.useEventModifiers(alt, ctrl, shift), nil
}

type selectedObject struct{ owner, id int32 }

type playerHost struct {
	mapProfile                 *userprofile.Profile
	globeLayers                *globeLayerState
	indicatorLayout            indicatorLayout
	engineSettings             presentation.EngineSettings
	windowSize                 presentation.Mode
	lines                      strategyLines
	helpTarget                 helpTarget
	helpSeen                   helpObservation
	retiredCityHelpFrame       *gfc.Frame
	helpRead                   bool
	score                      scoreState
	storedVisibility           InterfaceVisibility
	mainMinimapReceiver        func() (bool, *minimap.Surface)
	mainCameraMinimapBorrow    func() (gfc.MinimapCameraBorrow, bool)
	mainCameraMinimapFirstCopy func() error
	changedMinimaps            func() []*minimap.Surface
	nonpassingScreens          func() bool
	spaceShipScreenUp          func() bool
	beginWorldScreens          func() error
	endWorldScreens            func() error
	updateScreens              func() error
	showYields                 bool
	bareMap                    bool
	selectionState
	playerPreferences                       []bool
	worldBuilder, autoRun, advancedStart    bool
	builderMinimap                          bool
	endTurnMessage, hasMovedUnit            bool
	input                                   *InputState
	processInput                            *processinput.Owner
	cheatLevel                              int32
	openSlots                               map[int32]bool
	selected                                []selectedObject
	selectedCities                          cityList
	cycleSelection, endTurnCounter, cityTab int32
	playersStarted                          bool
	busy                                    bool
	cursorRevision                          uint64
}

//export x5_selection_ref
func x5_selection_ref(token C.uintptr_t, city C.int, owner, id *C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	var first selectedObject
	if city != 0 {
		n := h.selectedCities.head()
		if n == nil {
			return 0
		}
		first = cityNodeID(n)
	} else {
		if len(h.selected) == 0 {
			return 0
		}
		first = h.selected[0]
	}
	*owner = C.int32_t(first.owner)
	*id = C.int32_t(first.id)
	return 1
}

//export x5_player_host
func x5_player_host(token C.uintptr_t, op, value C.int32_t) C.int {
	h := cgo.Handle(token).Value().(*services)
	if h.tid != platform.ThreadID() || !h.opened || h.closed {
		h.fail(errors.New("SDK player service outside owner"))
		return 0
	}
	switch op {
	case C.X5_OPEN_SLOT:
		if h.openSlots == nil {
			h.openSlots = make(map[int32]bool)
		}
		h.openSlots[int32(value)] = true
	case C.X5_CLOSE_SLOT:
		delete(h.openSlots, int32(value))
	case C.X5_ALT, C.X5_CTRL, C.X5_SHIFT:
		return C.int(h.input.modifier(1 << uint(op-C.X5_ALT)))
	case C.X5_KEY_DOWN:
		if h.processInput != nil && h.processInput.Pressed(int32(value)) {
			return 1
		}
		return 0
	case C.X5_CLIENT_INPUT:
		sample := h.currentHover()
		if value == 4 && h.input != nil {
			return C.int(h.input.wheel)
		}
		if sample != nil {
			switch value {
			case 0:
				return C.int(sample.View.ClientW)
			case 1:
				return C.int(sample.View.ClientH)
			case 2:
				return C.int(sample.X)
			case 3:
				return C.int(sample.Y)
			}
		}
		if (value == 0 || value == 1) && h.mainCameraPixels != nil {
			w, height, err := h.mainCameraPixels()
			if err != nil {
				h.fail(err)
				return 0
			}
			if value == 0 {
				return C.int(w)
			}
			return C.int(height)
		}
		return 0
	case C.X5_MOUSE_DOWN:
		if value >= 1 && value <= 3 {
			return C.int(h.input.buttonMask() >> uint(value-1) & 1)
		}
		return 0
	case C.X5_MODE_GET:
		return C.int(h.pointer.mode)
	case C.X5_MODE_SET:
		if e := h.setMode(activeClient.Load().provider, int32(value)); e != nil {
			h.fail(e)
		}
	case C.X5_SPACE_SHIP_UP:

		if h.spaceShipScreenUp == nil {
			h.fail(errors.New("SDK spaceship query requires the screen owner"))
			return 0
		}
		return truth(h.spaceShipScreenUp())
	case C.X5_SCORE_VISIBLE:
		return truth(!h.score.hidden)
	case C.X5_SCORE_TOGGLE_VISIBLE:
		if err := h.toggleScoreVisibility(); err != nil {
			h.fail(err)
			return 0
		}
		return 1
	case C.X5_SCORE_MINIMIZED:
		return truth(h.score.minimized)
	case C.X5_SCORE_TOGGLE_MIN:
		h.toggleScoreMinimized()
	case C.X5_SCORE_FLASH, C.X5_SCORE_FLASH_ON, C.X5_SCORE_FLASH_OFF:
		v, e := h.scoreContact(activeClient.Load().provider, int32(value), int(op)-int(C.X5_SCORE_FLASH))
		if e != nil {
			h.fail(e)
		}
		return truth(v)
	case C.X5_SHOW_INTERFACE:
		return C.int(h.showInterface())
	case C.X5_SKIPPED_SAVE_CHECKSUM:
		return truth(h.cold != nil && h.cold.skippedChecksum)
	case C.X5_SP_BAD_CONNECTION:

		return -1
	case C.X5_MP_DIPLOMACY, C.X5_PITBOSS:

		return 0
	case C.X5_END_MESSAGE_GET:
		return truth(h.endTurnMessage)
	case C.X5_END_MESSAGE_SET:
		h.endTurnMessage = value != 0
	case C.X5_HAS_MOVED_GET:
		return truth(h.hasMovedUnit)
	case C.X5_HAS_MOVED_SET:
		h.hasMovedUnit = value != 0
	case C.X5_UPDATE_SCREENS:
		if h.updateScreens != nil {
			if e := h.updateScreens(); e != nil {
				h.fail(e)
			}
		}
	case C.X5_CITY_TAB_SET:
		h.setCityTab(int32(value))
	case C.X5_SHOW_YIELDS:
		return truth(h.showYields)
	case C.X5_TOGGLE_YIELDS:
		if err := h.toggleYieldVisibility(activeClient.Load().provider); err != nil {
			h.fail(err)
		}
	case C.X5_TOGGLE_BARE_MAP:
		if err := h.toggleBareMap(); err != nil {
			h.fail(err)
		}
	case C.X5_BARE_MAP:
		return truth(h.bareMapMode())
	case C.X5_WB_MODE:
		return truth(h.worldBuilder)
	case C.X5_AUTORUN:
		return truth(h.autoRun)
	case C.X5_ADVANCED_START:
		return truth(h.advancedStart)
	case C.X5_NO_TECH_SPLASH:
		return truth(h.catalog.NoTechSplash())
	case C.X5_POPUP_UP:
		return truth(h.popupUp(GameMilliseconds))
	case C.X5_POPUP_QUEUED:
		return truth(h.popupQueued())
	case C.X5_SELECTION_LENGTH:
		return C.int(len(h.selected))
	case C.X5_BUSY_SET:
		if e := h.setBusy(activeClient.Load().provider, value != 0); e != nil {
			h.fail(e)
		}
	case C.X5_CURSOR_UPDATE:
		ok, e := h.updateCursor(activeClient.Load().provider)
		if e != nil {
			h.fail(e)
		}
		return truth(ok)
	case C.X5_END_COUNTER_GET:
		return C.int(h.endTurnCounter)
	case C.X5_END_COUNTER_SET:
		h.endTurnCounter = int32(value)
	case C.X5_END_COUNTER_CHANGE:

		h.endTurnCounter += int32(value)
	case C.X5_CYCLE_GET:
		return C.int(h.cycleSelection)
	case C.X5_CYCLE_CHANGE, C.X5_CYCLE_SELECTION:
		n := int32(value)
		if op == C.X5_CYCLE_CHANGE {
			n += h.cycleSelection
		}

		h.cycleSelection = min(n, 10)
	default:
		h.fail(errors.New("unknown SDK player service"))
	}
	return 0
}

type PlayerState struct {
	Slot, Team, Civilization, Leader, Color, Gold, Cities, Units int
	Alive, Human                                                 bool
}

type GlobalsInspection struct {
	Result
	CivilizationSlots, PlayerSlots, TeamSlots int
	BarbarianPlayer, BarbarianTeam            int
}

func InspectGlobals(path string) (out GlobalsInspection, err error) {
	out.Result, err = runGlobals(path, nil, gamecore.WithCoreDataProvider, func(p gamecore.Provider) error {
		var slots C.x5_roster
		var failure C.x5_failure
		if C.x5_roster_slots_v1(p.Handle, p.Base, &slots, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		out.CivilizationSlots = int(slots.civ_players)
		out.PlayerSlots, out.TeamSlots = int(slots.players), int(slots.teams)
		out.BarbarianPlayer, out.BarbarianTeam = int(slots.barbarian), int(slots.barb_team)
		return nil
	})
	return out, err
}

type RosterState struct {
	CursorRevision   uint64
	Teams, Barbarian int
	Players          []PlayerState
	Dirty            []int32
}

func resolvePalette(colors []C.int32_t, total, reserved C.int32_t) {
	counts := make(map[C.int32_t]int, len(colors))
	seen := make(map[C.int32_t]bool)
	for _, v := range colors {
		counts[v]++
	}
	for i, v := range colors {
		if v >= 0 && seen[v] {
			for k := total - 1; k >= 0; k-- {
				if k != reserved && counts[k] == 0 {
					counts[v]--
					counts[k]++
					colors[i] = k
					break
				}
			}
		}
		seen[colors[i]] = true
	}
}

func InitializePlayers(p gamecore.Provider) (res RosterState, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return res, e
	}
	if !h.gameStarted || h.mapScript == nil || h.playersStarted {
		return res, errors.New("SDK player initialization requires Game.init and the live map session")
	}
	var roster C.x5_roster
	var d C.x5_failure
	check := func(ok C.int) error {
		if ok == 0 {
			err := errors.New(C.GoString(&d.text[0]))
			h.fail(err)
			return err
		}
		return Check(p)
	}
	if e = check(C.x5_roster_v1(p.Handle, p.Base, &roster, &d)); e != nil {
		return res, e
	}
	for team := C.int32_t(0); team < roster.teams; team++ {
		if e = check(C.x5_team_init_v1(p.Handle, p.Base, team, &d)); e != nil {
			return res, e
		}
	}
	res.Teams, res.Barbarian = int(roster.teams), int(roster.barbarian)
	colors := make([]C.int32_t, int(roster.civ_players))
	if e = check(C.x5_color_plan_v1(p.Handle, p.Base, unsafe.SliceData(colors), roster.civ_players, &d)); e != nil {
		return res, e
	}
	resolvePalette(colors, roster.colors, roster.barb_color)
	for i := C.int32_t(0); i < roster.players; i++ {
		color := C.int32_t(-1)
		if i < roster.civ_players {
			color = colors[i]
		}
		var state C.x5_player
		if e = check(C.x5_player_init_v1(p.Handle, p.Base, i, color, &roster, &state, &d)); e != nil {
			return res, e
		}
		if h.openSlots[int32(i)] != (state.alive != 0) {
			return res, errors.New("opened player transport slots disagree with SDK alive players")
		}
		res.Players = append(res.Players, PlayerState{Slot: int(state.slot), Team: int(state.team), Civilization: int(state.civ),
			Leader: int(state.leader), Color: int(state.color), Gold: int(state.gold), Cities: int(state.cities), Units: int(state.units),
			Alive: state.alive != 0, Human: state.human != 0})
	}
	h.playersStarted = true
	res.Dirty = h.dirtyBits()
	res.CursorRevision = h.cursorRevision
	return res, nil
}

func NoTechSplash(p gamecore.Provider) (bool, error) {
	if e := Check(p); e != nil {
		return false, e
	}
	return activeClient.Load().host.catalog.NoTechSplash(), nil
}

func BindWorldVisibility(p gamecore.Provider, yields, bare bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host

	if h.plots.initialEntry != nil && h.mapScript != nil && h.mapScript.turnPrepared && h.showYields != yields {
		if err := h.toggleYieldVisibility(p); err != nil {
			return err
		}
	}
	if h.mapProfile == nil {
		h.bareMap = bare
	}
	if h.plots.initialEntry != nil && h.bareMap != bare {
		return h.toggleBareMap()
	}
	return nil
}

func BindSpaceShipScreen(p gamecore.Provider, up func() bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.python == nil || up == nil || h.spaceShipScreenUp != nil {
		return errors.New("invalid or duplicate spaceship screen receiver")
	}
	h.spaceShipScreenUp = up
	return nil
}

func BindScreenReceivers(p gamecore.Provider, receiver func() (bool, *minimap.Surface), changed func() []*minimap.Surface, nonpassing func() bool, beginWorld, endWorld, update func() error) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	h.mainMinimapReceiver = receiver
	h.changedMinimaps = changed
	h.nonpassingScreens = nonpassing
	h.beginWorldScreens = beginWorld
	h.endWorldScreens = endWorld
	h.updateScreens = update
	return nil
}

//export x5_main_minimap
func x5_main_minimap(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil || h.mainMinimapReceiver == nil {
		return 0
	}
	screen, child := h.mainMinimapReceiver()
	if child != nil {
		return 2
	}
	return truth(screen)
}

func (h *services) setCityTab(tab int32) {
	h.cityTab = tab
	h.setDirty(C.X5_SELECTION_BUTTONS_DIRTY, true)
}
func CityTab(p gamecore.Provider) (int32, error) {
	if e := Check(p); e != nil {
		return 0, e
	}
	return activeClient.Load().host.cityTab, nil
}
func SetCityTab(p gamecore.Provider, value int32) error {
	if e := Check(p); e != nil {
		return e
	}
	activeClient.Load().host.setCityTab(value)
	return nil
}
