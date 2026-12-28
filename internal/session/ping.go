//go:build bts319 && linux && amd64 && cgo

package session

/*
#include <stdlib.h>
#include "ground_input.h"
#include "ping.h"
#include "graph_sources.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/gamecore"
)

const pingMode = 1

func (h *services) sendPlotPing(p gamecore.Provider, plot unsafe.Pointer, x, y int) error {
	if visible, err := activePlotRevealed(p, plot); err != nil || !visible {
		return err
	}
	var f C.x5_failure
	if C.x5_send_ping_v1(p.Handle, p.Base, C.int(x), C.int(y), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	return h.finishInput(p)
}

//export x5_receive_ping_v1
func x5_receive_ping_v1(token C.uintptr_t, x, y, sender C.int) {
	h := mapOwner(token)
	if h == nil {
		return
	}
	client := activeClient.Load()
	if client == nil || client.host != h {
		h.fail(errors.New("ping lost the active SDK owner"))
		return
	}
	if err := h.receivePlotPing(client.provider, token, x, y, sender); err != nil {
		h.fail(err)
	}
}

func (h *services) receivePlotPing(p gamecore.Provider, token C.uintptr_t, x, y, sender C.int) error {
	var f C.x5_failure
	var plot unsafe.Pointer
	var allowed C.int
	if C.x5_ping_target_v1(p.Handle, p.Base, x, y, sender, &plot, &allowed, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil || allowed == 0 {
		return err
	}
	var point [3]C.float
	if C.x5_ping_point_v1(p.Handle, p.Base, plot, &point[0], &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	pos := [3]float32{float32(point[0]), float32(point[1]), float32(point[2])}
	if h.landscape == nil {
		return errors.New("ping requires the active world height surface")
	}
	z, err := h.landscape.HeightAt(pos, true)
	if err != nil {
		return err
	}
	pos[2] = z
	if err = h.plotPingEffect(p, pos); err != nil {
		return err
	}

	tag := C.CString("INTERFACE_MINIMAP_PING")
	defer C.free(unsafe.Pointer(tag))
	var icon *C.char
	if C.x5_interface_graphic(p.Handle, p.Base, tag, &icon, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	sound := C.CString("AS2D_PING")
	defer C.free(unsafe.Pointer(sound))

	const displayOnly = 1
	if C.x5_ping_notice_v1(token, p.Handle, p.Base, x, y, sender, icon, sound, truth(true), displayOnly, truth(true), truth(true), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}

	return h.setMode(p, 0)
}

func (h *services) plotPingEffect(p gamecore.Provider, point [3]float32) error {
	selected, err := h.readAnimationEffectSelection(p, "EFFECT_PING")
	if err != nil || selected.ID < 0 {
		return err
	}
	disabled, err := ClientOption(p, true, 6)
	if err != nil || disabled {
		return err
	}
	effect, err := h.readOrdinaryEffectDefinition(p, selected.ID)
	if err != nil {
		return err
	}
	if effect.ID != selected.ID {
		return errors.New("ping effect definition changed its selected ID")
	}
	calls := h.ordinaryEffectCalls(p)
	limit := float32(8)
	calls.limit = &limit
	calls.resolve = func(id int) (TriggeredEffect, error) { return effect, nil }
	_, err = h.ordinaryEffects.construct(TriggeredEffect{ID: selected.ID, Point: point}, calls)
	return err
}
