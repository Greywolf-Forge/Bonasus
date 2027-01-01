//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "engine.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"math"
	"sync/atomic"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/minimap"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type AutoSaveMoment struct {
	Initial, HasUnits, Disabled bool
	Turn, Slice                 int32
}

type TurnView struct {
	generation uint64
	view       *presentation.Visibility
}

func (v *TurnView) Generation() uint64                   { return v.generation }
func (v *TurnView) Visibility() *presentation.Visibility { return v.view }

type TurnViews struct{ latest atomic.Pointer[TurnView] }

func (v *TurnViews) Latest() *TurnView { return v.latest.Load() }

type engineState struct {
	unitFrame unitFrameState

	plotAnimationDisabled   bool
	defaultAnimationPageMax int32
	animationDefaultsKnown  bool
	inlineTime              nap.InlineTimeCache
	builderUI               func(BuilderPhase, bool) error
	screenMouse             func(ScreenMouse, bool, bool, bool) (bool, error)
	savedBuilderDebug       bool
	walls                   wallState
	triggerState
	replayWriter               func(ReplayIdentity) error
	replayDirectory            *string
	writingReplay              bool
	partialMinimap             func(*minimap.Surface) error
	camera                     *CameraTarget
	cameraLooked               bool
	globeReturnZoom            float32
	globeToggleRequested       bool
	ordinaryLens               *presentation.OrdinaryLens
	keyProjection              *GroundProjection
	landscape                  LandscapeHeight
	windowLandscapeUnavailable string
	turns                      TurnViews
	autosave                   func(AutoSaveMoment) error
	gameFiles                  *GameFiles
	autoSaveDisabled           bool
	saving                     bool
	dirtyEngine                map[int32]bool
}

func WithAutoSave(p gamecore.Provider, save func(AutoSaveMoment) error, run func() error) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if save == nil || run == nil || h.autosave != nil {
		return errors.New("invalid or already bound autosave service")
	}
	h.autosave = save
	defer func() { h.autosave = nil }()
	return run()
}

//export x5_engine_autosave
func x5_engine_autosave(token C.uintptr_t, initial C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if h.autosave == nil || h.saving {
		h.fail(errors.New("no active autosave service or recursive AutoSave"))
		return 0
	}
	h.saving = true
	defer func() { h.saving = false }()
	p := activeClient.Load().provider
	if m := h.mapScript; initial != 0 && m != nil && m.awaitingStartEvent {
		if err := m.confirmGameStart(p); err != nil {
			h.fail(err)
			return 0
		}
	}
	var v C.x5_save_moment
	var f C.x5_failure
	if C.x5_save_moment_v1(p.Handle, p.Base, &v, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
		return 0
	}
	if v.multiplayer != 0 {
		h.fail(errors.New("single-player autosave service received a multiplayer session"))
		return 0
	}
	if err := h.autosave(AutoSaveMoment{
		Initial: initial != 0, HasUnits: v.has_units != 0, Disabled: h.autoSaveDisabled,
		Turn: int32(v.turn), Slice: int32(v.slice),
	}); err != nil {
		h.fail(err)
		return 0
	}
	return 1
}

//export x5_engine_dirty
func x5_engine_dirty(token C.uintptr_t, key C.int32_t, set C.int, value C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if set != 0 {
		if value != 0 {
			if h.dirtyEngine == nil {
				h.dirtyEngine = make(map[int32]bool)
			}
			h.dirtyEngine[int32(key)] = true
		} else {
			delete(h.dirtyEngine, int32(key))
		}
	}
	if h.dirtyEngine[int32(key)] {
		return 1
	}
	return 0
}

type HUDStatus struct {
	Timer, Center string
}

func ReadHUDStatus(p gamecore.Provider) (HUDStatus, error) {
	var v HUDStatus
	if _, err := postMenuOwner(p); err != nil {
		return v, err
	}
	var raw C.x5_hud_status
	var f C.x5_failure
	if C.x5_hud_status_v1(p.Handle, p.Base, &raw, &f) == 0 {
		return v, errors.New(C.GoString(&f.text[0]))
	}
	if raw.data != nil {
		defer C.free(unsafe.Pointer(raw.data))
	}
	if e := Check(p); e != nil {
		return v, e
	}
	if raw.timer == 0 && raw.center == 0 {
		return v, nil
	}
	if raw.data == nil || raw.timer > math.MaxInt/4 || raw.center > math.MaxInt/4-raw.timer {
		return v, errors.New("invalid SDK HUD status span")
	}
	var err error
	if raw.timer != 0 {
		v.Timer, err = wideText(raw.data, raw.timer)
		if err != nil {
			return HUDStatus{}, err
		}
	}
	if raw.center != 0 {
		all := unsafe.Slice(raw.data, raw.timer+raw.center)
		v.Center, err = wideText(&all[raw.timer], raw.center)
		if err != nil {
			return HUDStatus{}, err
		}
	}
	return v, nil
}

func SaveDate(p gamecore.Provider, turn int32) (string, error) {
	return turnDate(p, turn, true)
}

func turnDate(p gamecore.Provider, turn int32, save bool) (string, error) {
	if _, err := postMenuOwner(p); err != nil {
		return "", err
	}
	var ptr *C.x5_wide
	var n C.size_t
	var f C.x5_failure
	if C.x5_turn_date_v1(p.Handle, p.Base, C.int32_t(turn), truth(save), &ptr, &n, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	defer C.free(unsafe.Pointer(ptr))
	if n > math.MaxInt || ptr == nil {
		return "", errors.New("invalid SDK turn date")
	}
	if e := Check(p); e != nil {
		return "", e
	}
	return wideText(ptr, n)
}

func ObserveTurns(p gamecore.Provider) (*TurnViews, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	return &h.turns, nil
}

//export x5_engine_turn
func x5_engine_turn(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	p := activeClient.Load().provider
	var graphics C.int
	var f C.x5_failure
	if C.x5_engine_scene_v1(p.Handle, p.Base, &graphics, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
		return 0
	}
	if graphics != 0 && h.mainMinimapReceiver != nil {
		_, target := h.mainMinimapReceiver()
		if target != nil && !target.PendingPlots().Empty() {
			if h.partialMinimap == nil {
				h.fail(errors.New("changed minimap has no graphical scene consumer"))
				return 0
			}
			if err := h.partialMinimap(target); err != nil {
				h.fail(err)
				return 0
			}
		}
	}
	view, err := CaptureVisibility(p)
	if err != nil && !errors.Is(err, ErrNoPerspective) {
		h.fail(err)
		return 0
	}
	gen := uint64(1)
	if prev := h.turns.latest.Load(); prev != nil {
		if prev.generation == math.MaxUint64 {
			h.fail(errors.New("turn generation overflow"))
			return 0
		}
		gen = prev.generation + 1
	}
	h.turns.latest.Store(&TurnView{generation: gen, view: view})
	return 1
}

//export x5_engine_camera_locked_v1
func x5_engine_camera_locked_v1(token C.uintptr_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	view, ok := h.viewport.Read()
	if !ok || !view.HasCamera {
		h.fail(errors.New("engine camera lock requires an installed map camera"))
		return -1
	}
	locked, err := view.Look.Locked()
	if err != nil {
		h.fail(err)
		return -1
	}
	if locked {
		return 1
	}
	return 0
}
