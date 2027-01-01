//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "ground_input.h"
#include "selection.h"
#include "plot_list.h"
#include "movement.h"
#include "city_selection.h"
*/
import "C"

import (
	"errors"
	"math"
	"time"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type pointerState struct {
	motionSource         interfacePointerSource
	entityHover          presentation.InterfaceEntityHover[interfaceEntityIdentity]
	entityQueryPending   *interfaceEntityQueryRequest
	mouseProjection      *GroundHover
	mousePlot            unsafe.Pointer
	mouseCallback        bool
	suppressRightRelease bool
	flyout               flyoutState
	leftOrder            bool
	mode                 int32
	modeMission          int32
	tracksMouse          bool
	appliedHover         *GroundHover
	eventHover           *GroundHover
	gotoPlot             unsafe.Pointer
	firstTurnPlot        unsafe.Pointer
	markerExpires        time.Time
	preview              *InterfacePath
	pendingLook          bool
	pendingCity          *delayedCityClick
	screens              []int32
	reporting            bool
}

type GroundPointer struct {
	CityBar                        uint64
	MainIncarnation                uint32
	Button, ClientX, ClientY       int
	Down, Alt, Shift, Ctrl, Double bool
	DoubleClickMillis              uint32
	View                           GroundProjection
}
type PointerResult struct {
	CameraWheel                                     bool `json:",omitempty"`
	X, Y                                            int
	Reported, Consumed, Selected, Looked, Cancelled bool
	ScreenHandled                                   bool         `json:",omitempty"`
	Unavailable                                     string       `json:",omitempty"`
	Mission                                         *ModeMission `json:",omitempty"`
	Move                                            *MoveResult  `json:",omitempty"`
}

//export x5_goto_plot
func x5_goto_plot(token C.uintptr_t, firstTurn C.int) unsafe.Pointer {
	if h := mapOwner(token); h != nil {
		if firstTurn != 0 {
			return h.pointer.firstTurnPlot
		}
		return h.pointer.gotoPlot
	}
	return nil
}

//export x5_input_screen
func x5_input_screen(token C.uintptr_t, i C.size_t, out *C.int32_t) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	if !h.pointer.reporting || out == nil {
		h.fail(errors.New("interface screen census requires a live mouse reporter and result"))
		return -1
	}
	if uint64(i) >= uint64(len(h.pointer.screens)) {
		return 0
	}
	*out = C.int32_t(h.pointer.screens[i])
	return 1
}

func (st *pointerState) takeGesture(button int) (order, suppress bool) {
	switch button {
	case 1:
		order, st.leftOrder = st.leftOrder, false
	case 2:
		suppress, st.suppressRightRelease = st.suppressRightRelease, false
	}
	return
}

func HandleGroundPointer(p gamecore.Provider, k GroundPointer, screens []int32, localTurn bool) (r PointerResult, err error) {
	r.X, r.Y = -1, -1
	h, err := postMenuOwner(p)
	if err != nil {
		return r, err
	}
	wheel := k.Down && (k.Button == 4 || k.Button == 5)
	if h.keyProjection != nil || h.input == nil || (!wheel && k.Button != 1 && k.Button != 2) {
		return r, errors.New("invalid ground pointer owner or button")
	}
	token := C.uintptr_t(activeClient.Load().token)
	defer h.useGroundEvent(GroundHover{X: k.ClientX, Y: k.ClientY, View: k.View, Active: true})()
	defer h.input.useEventModifiers(k.Alt, k.Ctrl, k.Shift)()
	if wheel {
		if k.Button == 4 {
			h.input.wheel += 120
		} else {
			h.input.wheel -= 120
		}
		focused, e := InterfaceFocused(p)
		if e != nil {
			return r, e
		}
		if focused || h.pointer.flyout.view != nil {
			return r, nil
		}
		checkIncarnation := func() (bool, error) {
			if k.MainIncarnation == 0 {
				return true, nil
			}
			incarnation, err := UnitFrameIncarnation(p)
			return incarnation == k.MainIncarnation, err
		}
		if same, e := checkIncarnation(); e != nil || !same {
			r.Unavailable = "map incarnation changed"
			return r, e
		}
		var hasPlot, changed C.int
		if k.Ctrl {
			var failure C.x5_failure
			if C.x5_cycle_selected_plot(p.Handle, p.Base, truth(k.Button == 4), &hasPlot, &changed, &failure) == 0 {
				return r, errors.New(C.GoString(&failure.text[0]))
			}
		}
		r.Selected = changed != 0
		r.CameraWheel = hasPlot == 0 && !k.Shift
		if r.CameraWheel && k.MainIncarnation != 0 {
			if same, e := checkIncarnation(); e != nil || !same {
				r.CameraWheel = false
				r.Unavailable = "map incarnation changed"
				return r, e
			}
			if _, e := h.changeMainCameraZoom(p, math.Float32frombits(0x3d3020c5), k.Button == 5); e != nil {
				return r, e
			}
		}
		return r, Check(p)
	}
	defer h.input.withButton(k.Button, k.Down)()

	st := &h.pointer
	if k.Button == 1 && !k.Down && h.lines.drawing {
		defer h.lines.finish()
	}
	order, suppress := st.takeGesture(k.Button)
	if order {
		if k.Down {
			if err = h.changeGoto(p, nil); err != nil {
				return r, err
			}
		} else {
			defer func() { err = errors.Join(err, h.changeGoto(p, nil)) }()
		}
	}
	if err = h.applyMousePlot(p, h.currentHover()); err != nil {
		return r, err
	}
	if k.Down && st.flyout.view != nil {
		st.flyout.close()
	}
	oldLook := st.pendingLook
	if k.Button == 1 {
		st.pendingLook = false
	}
	if k.Button == 2 {
		if k.Down {
			if err = h.changeGoto(p, nil); err != nil {
				return r, err
			}
		} else {
			defer func() { err = errors.Join(err, h.changeGoto(p, nil)) }()
		}
	}
	if !h.cityScreen && (!localTurn || h.input.focused.Load() || h.transport.combatFocus) {
		return r, nil
	}
	var f C.x5_failure
	check := func(ok C.int) error {
		if ok == 0 {
			return errors.Join(errors.New(C.GoString(&f.text[0])), Check(p))
		}
		return Check(p)
	}
	if k.Down {
		event := C.int(1)
		if k.Button == 2 {
			event = 3
		} else if k.Double {
			event = 2
		}
		st.reporting, st.screens = true, screens
		var consumed C.int
		rc := C.x5_report_mouse(p.Handle, p.Base, event, C.int(k.ClientX), C.int(k.ClientY), &consumed, &f)
		st.reporting, st.screens = false, nil
		if err = check(rc); err != nil {
			return r, err
		}
		r.Reported, r.Consumed = true, consumed != 0
		if r.Consumed {
			return r, nil
		}
	}
	if h.worldBuilder && k.Down && !k.Double && h.screenMouse != nil {
		call := ScreenLeftDown
		if k.Button == 2 {
			call = ScreenRightDown
		}
		handled, e := h.screenMouse(call, k.Shift, k.Ctrl, k.Alt)
		if e != nil {
			return r, e
		}
		if handled {
			r.ScreenHandled = true
			r.X, r.Y, err = h.mouseCoordinates(p)
			if k.Button == 2 {
				st.suppressRightRelease = true
			}
			return r, err
		}
	}
	if k.Button == 2 && !k.Down && suppress {
		r.ScreenHandled = true
		return r, nil
	}
	if k.Button == 1 && k.Down && k.Double && !h.worldBuilder {
		st.pendingCity = nil
	}
	if k.Button == 2 && !k.Down && st.mode != 0 {
		r.Cancelled = true
		return r, h.setMode(p, 0)
	}

	if k.CityBar != 0 && k.Button == 1 && k.Down && !h.cityScreen && !h.worldBuilder && st.mode == 0 {
		st.pendingCity = nil
		b := h.entities.liveCityBar(k.CityBar)
		if b == nil {
			return r, nil
		}
		r.X, r.Y = b.CityBody.X, b.CityBody.Y
		city, err := b.selectableCity(p)
		if err != nil || city == nil {
			return r, err
		}
		if k.Double {
			return r, (citySelection{p, h}).change(C.X5_CITY_OPEN, city, false)
		}
		var selected C.int
		err = check(C.x5_pointer_select_city(p.Handle, p.Base, city, truth(k.Ctrl), truth(k.Alt), truth(k.Shift), &selected, &f))
		r.Selected = selected != 0
		return r, err
	}

	var strategy int
	if st.mode == 4 && k.Button == 1 && k.Down {
		strategy, err = h.globeLayers.strategyTool()
		if err != nil {
			return r, err
		}
		switch strategy {
		case strategyDelete:
			return r, h.eraseStrategyAt(p, k)
		case strategyDeleteLines:
			return r, nil
		}
	}
	var v C.x5_pointer_hit
	if err = check(C.x5_pointer_pick(token, p.Handle, p.Base, C.int(k.ClientX), C.int(k.ClientY), truth(k.Button == 1 && k.Down && (st.mode == 0 || k.Double)), &v, &f)); err != nil || v.plot == nil {
		return r, err
	}
	r.X, r.Y = int(v.x), int(v.y)
	cities := citySelection{p, h}
	if k.Button == 1 && k.Down && k.Double && st.mode != 4 {
		switch {
		case h.cityScreen:
			err = cities.screenPlot(C.X5_CITY_PLOT_DOUBLE, v, k)
		case v.selectable_city != 0:
			err = cities.change(C.X5_CITY_OPEN, v.city, false)
		default:
			r.Selected, err = cities.selectGround(v, k.Ctrl, true)
			return r, err
		}
		r.Selected = err == nil
		return r, err
	}
	if st.mode != 0 {
		if k.Button == 1 && k.Down {
			switch st.mode {
			case 4:
				if strategy == strategyNewLine {
					return r, h.strokePoint(p, k.View, k.ClientX, k.ClientY, true)
				}
				return r, h.editMapSign(p, v.plot, int32(v.x), int32(v.y), true)
			case pythonPickMode:
				return r, h.pickScriptPlot(p, v.plot)
			case pingMode:
				err = h.sendPlotPing(p, v.plot, r.X, r.Y)
				return r, err
			case signMode:
				if err = h.targetMapSign(p, v.plot, int32(v.x), int32(v.y)); err != nil {
					return r, err
				}

				var tracks, mission C.int
				if err = check(C.x5_mode_info(p.Handle, p.Base, C.int(st.mode), &tracks, &mission, &f)); err != nil {
					return r, err
				}
				st.modeMission = int32(mission)
				if st.modeMission < 0 {
					return r, nil
				}
			}
			if st.modeMission < 0 {
				r.Unavailable = "specialized interface mode pointer receiver"
				return r, nil
			}
			r.Mission, err = h.targetMode(p, v.plot, r.X, r.Y, k.Shift)
		}
		return r, err
	}
	if h.cityScreen {
		switch {
		case k.Button == 1 && k.Down:
			err = cities.screenPlot(C.X5_CITY_PLOT_LEFT, v, k)
		case k.Button == 2 && !k.Down:
			err = cities.screenPlot(C.X5_CITY_PLOT_RIGHT, v, k)
		}
		return r, err
	}
	var selectedCity bool
	if h.selectedCities.len() != 0 {
		head, e := cities.head()
		if e != nil {
			return r, e
		}
		selectedCity = head.ptr != nil
	}
	if k.Button == 1 {
		if k.Down {
			switch {
			case v.right_menu != 0 && !selectedCity && v.selection_plot != 0:
				st.leftOrder = true
				err = h.changeGoto(p, v.plot)
			case v.right_menu == 0 && !selectedCity && k.Shift && !k.Ctrl:
				_, err = st.flyout.open(p, v.plot, k.ClientX, k.ClientY)
			case v.selectable_city != 0:
				if k.DoubleClickMillis == 0 {
					return r, errors.New("city click requires the active window's double-click interval")
				}
				st.pendingCity = &delayedCityClick{x: k.ClientX, y: k.ClientY, alt: k.Alt, shift: k.Shift, ctrl: k.Ctrl, started: GameMilliseconds(), interval: k.DoubleClickMillis}
			default:
				r.Selected, err = cities.selectGround(v, k.Ctrl, k.Alt)
				st.pendingLook = err == nil && !r.Selected
			}
		} else if order {
			if !selectedCity && len(h.selected) > 0 {
				r.Move, err = submitSelectionMove(p, r.X, r.Y, k.Alt, k.Shift, k.Ctrl)
				if err == nil {
					err = h.finishInput(p)
				}
				return r, err
			}
		} else if oldLook {
			err = check(C.x5_pointer_look(token, p.Handle, p.Base, v.point[0], v.point[1], v.point[2], &f))
			r.Looked = err == nil
		}
		return r, err
	}
	if selectedCity {
		if !k.Down {
			err = cities.screenPlot(C.X5_CITY_RALLY, v, k)
		}
		return r, err
	}
	if v.right_menu != 0 {
		if k.Down {
			_, err = st.flyout.open(p, v.plot, k.ClientX, k.ClientY)
		}
		return r, err
	}
	if len(h.selected) == 0 {
		return r, nil
	}
	if k.Down {
		return r, h.changeGoto(p, v.plot)
	}
	if !k.Shift {
		ref := h.selected[0]
		u, e := selectedCommand(p, C.X5_MOVE_READ, UnitRef{int(ref.owner), int(ref.id)}, 0, 0, 0)
		if e != nil {
			return r, e
		}
		if u.present != 0 && u.x == v.x && u.y == v.y {
			if err = check(C.x5_pointer_cancel(p.Handle, p.Base, &f)); err != nil {
				return r, err
			}
			err = h.finishInput(p)
			r.Cancelled = err == nil
			return r, err
		}
	}
	if st.gotoPlot == v.plot {
		r.Move, err = submitSelectionMove(p, r.X, r.Y, k.Alt, k.Shift, k.Ctrl)
		if err == nil {
			err = h.finishInput(p)
		}
		return r, err
	}
	return r, nil
}

func ReleaseGroundInput(p gamecore.Provider) error {
	h, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	h.pointer.pendingLook = false
	h.pointer.leftOrder = false
	h.pointer.suppressRightRelease = false
	h.pointer.pendingCity = nil
	h.pointer.flyout.close()
	return h.changeGoto(p, nil)
}

type Waypoint = presentation.Waypoint
type InterfacePath = presentation.InterfacePath

func (r *entityRegistry) liveCityBar(serial uint64) *entityBinding {
	b := r.cityBar.bodies[serial]
	if b == nil || b.Serial != serial || b.Kind != CityEntity || b.Removed || b.CityBody == nil || b.sdk == 0 {
		return nil
	}
	if holder := r.bySDK[b.sdk]; holder == nil || r.byHolder[holder] != b {
		return nil
	}
	return b
}

func (b *entityBinding) selectableCity(p gamecore.Provider) (unsafe.Pointer, error) {
	var city unsafe.Pointer
	var f C.x5_failure
	rc := C.x5_pointer_city(p.Handle, p.Base, C.uintptr_t(b.sdk), &city, &f)
	return city, nativePointerResult(p, rc, &f)
}

func nativePointerResult(p gamecore.Provider, rc C.int, f *C.x5_failure) error {
	if rc == 0 {
		return errors.Join(errors.New(C.GoString(&f.text[0])), Check(p))
	}
	return Check(p)
}

func (h *services) setPointerPlot(p gamecore.Provider, slot *unsafe.Pointer, next unsafe.Pointer) error {
	old := *slot
	if old == next {
		return nil
	}
	*slot = next
	var f C.x5_failure
	for _, plot := range []unsafe.Pointer{old, next} {
		if plot != nil {
			if err := nativePointerResult(p, C.x5_pointer_flag(p.Handle, p.Base, plot, &f), &f); err != nil {
				return err
			}
		}
	}
	return nil
}
func (h *services) changeGoto(p gamecore.Provider, next unsafe.Pointer) error {
	if h.pointer.gotoPlot == next {
		return nil
	}
	if err := h.setPointerPlot(p, &h.pointer.gotoPlot, next); err != nil {
		return err
	}
	if h.interfaceBits == nil {
		h.interfaceBits = make(map[int32]bool)
	}

	for _, bit := range []int32{4, 8, 16} {
		h.interfaceBits[bit] = true
	}
	var f C.x5_failure
	if h.group != nil {
		found, err := nativeSelection(p, h.group, C.X5_N_FOUND, nil, 0)
		if err != nil {
			return err
		}
		if found.value != 0 {
			if err := h.updateFoundingBorder(p); err != nil {
				return err
			}
		}
	}
	return nativePointerResult(p, C.x5_pointer_report_goto(p.Handle, p.Base, next, &f), &f)
}

func AdvancePointerPreview(p gamecore.Provider, now time.Time) (*InterfacePath, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	st := &h.pointer
	if st.tracksMouse && h.input != nil && st.appliedHover != h.input.hover.Load() {
		if e := h.refreshModeGoto(p); e != nil {
			return nil, e
		}
	}
	if !st.markerExpires.IsZero() && !now.Before(st.markerExpires) {
		st.markerExpires = time.Time{}
		if err := h.setPointerPlot(p, &st.firstTurnPlot, nil); err != nil {
			return nil, err
		}
	}
	if !h.interfaceBits[4] {
		return st.preview, nil
	}
	st.markerExpires = now.Add(time.Second)
	var path *InterfacePath
	if h.group != nil && len(h.selected) > 0 && !h.transport.combatFocus && !h.cityScreen {
		var f C.x5_failure
		var v C.x5_interface_path
		rc := C.x5_pointer_path(p.Handle, p.Base, h.group, st.gotoPlot, &v, &f)
		defer C.free(unsafe.Pointer(v.path))
		if err := nativePointerResult(p, rc, &f); err != nil {
			return nil, err
		}
		rows := unsafe.Slice(v.path, int(v.count))
		if len(rows) > 0 {
			marker, err := MiscEffect(p, "ART_UNITGROUP_WAYPOINTSELECTION")
			if err != nil {
				return nil, err
			}
			beam, err := MiscPath(p, "WAYPOINT_BEAM_TEXTURE")
			if err != nil {
				return nil, err
			}
			path = &InterfacePath{Nodes: make([]Waypoint, len(rows)), Beam: beam, Marker: marker.NIF, PlotSize: marker.PlotSize}
			const interfaceModeRouteTo = 8
			routeTo := st.gotoPlot != nil && st.mode == interfaceModeRouteTo
			for i, n := range rows {
				path.Nodes[i] = Waypoint{
					X: int(n.x), Y: int(n.y), Turn: int(n.turn),
					Start: n.start != 0, Unnumbered: n.numbered == 0 || routeTo,
					Hostile: n.hostile != 0, Invalid: n.valid == 0,
				}
			}
			if err := h.publishWaypointNumbers(p, path); err != nil {
				return nil, err
			}
			for i := 1; i < len(rows); i++ {
				if path.EndTurn(i) == 0 {
					continue
				}
				if rows[i].turn == 1 {
					var plot unsafe.Pointer
					if err := nativePointerResult(p, C.x5_path_marker(p.Handle, p.Base, rows[i].x, rows[i].y, &plot, &f), &f); err != nil {
						return nil, err
					}
					path.FirstTurn = &path.Nodes[i]
					st.markerExpires = time.Time{}
					if err := h.setPointerPlot(p, &st.firstTurnPlot, plot); err != nil {
						return nil, err
					}
				}
				break
			}
		}
	}
	delete(h.interfaceBits, 4)
	st.preview = path
	return path, nil
}
