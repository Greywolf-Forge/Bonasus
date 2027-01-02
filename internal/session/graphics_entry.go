//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "turn_entry.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"errors"
)

type graphicsEntry struct{ value C.x5_turn_entry }

func PrepareWorldGraphics(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if h.mapScript == nil || !h.mapScript.readyForEntry() || !h.plots.requested {
		return errors.New("initial scene requires a finalized map bound to the graphical client")
	}
	_, e = prepareWorldGraphics(p, h)
	return e
}
func prepareWorldGraphics(p gamecore.Provider, h *services) (C.x5_turn_entry, error) {
	if h.plots.initialEntry != nil {
		return h.plots.initialEntry.value, nil
	}
	var v C.x5_turn_entry
	var f C.x5_failure

	if h.plots.requested && h.beginWorldScreens != nil {
		if err := h.beginWorldScreens(); err != nil {
			return v, err
		}
	}
	if e := h.startGraphics(p); e != nil {
		return v, e
	}
	if h.render.live {
		if err := h.prepareInitialUnitCamera(p); err != nil {
			return v, err
		}
	}
	if C.x5_turn_entry_v1(p.Handle, p.Base, C.X5_T_GRAPHICS, &v, &f) == 0 {
		e := errors.New(C.GoString(&f.text[0]))
		h.fail(e)
		return v, e
	}
	if e := Check(p); e != nil {
		return v, e
	}

	if e := h.resetWorldInterface(p); e != nil {
		return v, e
	}
	for bit := int32(0); bit < int32(v.dirty); bit++ {
		h.setDirty(bit, true)
	}
	if h.plots.live {
		if h.mapProfile != nil {
			if h.bareMap != h.mapProfile.Map {
				if err := h.toggleBareMap(); err != nil {
					return v, err
				}
			}
			if err := h.setGridMode(h.mapProfile.Grid, false); err != nil {
				return v, err
			}
		}
		if err := h.restoreMapLayer(p); err != nil {
			return v, err
		}
	}
	h.plots.initialEntry = &graphicsEntry{v}
	return v, nil
}
