//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "ground_input.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"unsafe"
)

type GroundHover struct {
	Indicator string
	Widget    *gfc.Input
	CityBar   uint64
	X, Y      int
	View      GroundProjection
	Active    bool
}

func (i *InputState) PublishHover(sample GroundHover) {
	if old := i.hover.Load(); old == nil || *old != sample {
		i.hover.Store(&sample)
	}
}

func (h *services) useGroundEvent(sample GroundHover) func() {
	h.pointer.eventHover = &sample
	h.keyProjection = &sample.View
	return func() {
		h.pointer.eventHover = nil
		h.keyProjection = nil
	}
}
func (h *services) currentHover() *GroundHover {
	if h.pointer.eventHover != nil {
		return h.pointer.eventHover
	}
	if h.input == nil {
		return nil
	}
	return h.input.hover.Load()
}

type ModeMission struct {
	Mode, Mission int32
	X, Y          int
	Accepted      bool
}

func (h *services) pickHover(p gamecore.Provider, s *GroundHover) (unsafe.Pointer, error) {
	if s == nil || !s.Active {
		return nil, nil
	}
	previous := h.keyProjection
	h.keyProjection = &s.View
	defer func() { h.keyProjection = previous }()
	var plot unsafe.Pointer
	var f C.x5_failure
	rc := C.x5_mode_pick(C.uintptr_t(activeClient.Load().token), p.Handle, p.Base, C.int(s.X), C.int(s.Y), &plot, &f)
	return plot, nativePointerResult(p, rc, &f)
}
func (h *services) refreshModeGoto(p gamecore.Provider) error {
	var sample *GroundHover
	if h.pointer.tracksMouse && h.input != nil {
		sample = h.currentHover()
	}
	plot, err := h.pickHover(p, sample)
	if err != nil {
		return err
	}
	h.pointer.appliedHover = sample
	return h.changeGoto(p, plot)
}

func (h *services) setMode(p gamecore.Provider, requested int32) error {
	return setInterfaceModeSource(&h.pointer.mode, requested, interfaceModeCalls{
		finishLayer: func() error { return h.finishGlobeLayer(p) },
		modeInfo: func(mode int32) (bool, error) {
			var track, mission C.int
			var failure C.x5_failure
			if err := nativePointerResult(p, C.x5_mode_info(p.Handle, p.Base, C.int(mode), &track, &mission, &failure), &failure); err != nil {
				return false, err
			}
			h.pointer.modeMission, h.pointer.tracksMouse = int32(mission), track != 0
			return track != 0, nil
		},
		gotoPlot: func(tracking bool) error {

			var plot unsafe.Pointer
			if tracking {
				plot = h.pointer.mousePlot
			}
			return h.changeGoto(p, plot)
		},
		dirty: func(bit int32) error {
			h.setDirty(bit, true)
			return nil
		},
	})
}

func (h *services) targetMode(p gamecore.Provider, plot unsafe.Pointer, x, y int, shift bool) (*ModeMission, error) {
	v := &ModeMission{Mode: h.pointer.mode, Mission: h.pointer.modeMission, X: x, Y: y}
	var ok C.int
	var f C.x5_failure
	rc := C.x5_mode_allows(p.Handle, p.Base, h.group, C.int(v.Mode), plot, &ok, &f)
	if err := nativePointerResult(p, rc, &f); err != nil {
		return nil, err
	}
	if err := h.setMode(p, 0); err != nil {
		return nil, err
	}
	if ok == 0 {
		return v, nil
	}
	rc = C.x5_mode_send(p.Handle, p.Base, C.int(v.Mission), C.int(x), C.int(y), truth(shift), &f)
	if err := nativePointerResult(p, rc, &f); err != nil {
		return nil, err
	}
	err := h.finishInput(p)
	v.Accepted = err == nil
	return v, err
}
func (h *services) plotCoordinates(p gamecore.Provider, mouse bool) (int32, int32, error) {
	plot := h.pointer.gotoPlot
	if mouse {
		if e := h.applyMousePlot(p, h.currentHover()); e != nil {
			return -1, -1, e
		}
		plot = h.pointer.mousePlot
	}
	var x, y C.int32_t
	var f C.x5_failure
	rc := C.x5_plot_xy(p.Handle, p.Base, plot, &x, &y, &f)
	return int32(x), int32(y), nativePointerResult(p, rc, &f)
}

//export x5_hover_plot
func x5_hover_plot(token C.uintptr_t) unsafe.Pointer {
	h := mapOwner(token)
	if h == nil || h.input == nil {
		return nil
	}
	if e := h.applyMousePlot(activeClient.Load().provider, h.currentHover()); e != nil {
		h.fail(e)
		return nil
	}
	return h.pointer.mousePlot
}
