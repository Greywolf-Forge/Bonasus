//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_scene.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func UpdateMapFlagSymbols(p gamecore.Provider) error {
	if e := Check(p); e != nil {
		return e
	}
	if !activeClient.Load().host.plots.live {
		return nil
	}
	var f C.x5_failure
	if C.x5_map_update_flags(p.Handle, p.Base, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(p)
}

func UpdateMapCenterUnit(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if !h.plots.live || !h.interfaceBits[21] || h.plots.centerUnitCurrent {
		return nil
	}
	h.plots.centerUnitCurrent = true
	var f C.x5_failure
	if C.x5_map_update_center_unit(p.Handle, p.Base, &f) == 0 {
		h.plots.centerUnitCurrent = false
		return errors.New(C.GoString(&f.text[0]))
	}
	return Check(p)
}
