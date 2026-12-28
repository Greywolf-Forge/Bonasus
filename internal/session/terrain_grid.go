//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "globe.h"
*/
import "C"
import "bonasusx5/internal/gamecore"

func (h *services) setGridMode(on, write bool) error {
	if !h.plots.live || h.plots.gridMode == on {
		return nil
	}
	if write && h.mapProfile != nil {
		profile := h.mapProfile
		if err := displayPublication(profile.SetDisplayFlag(&profile.Grid, on)); err != nil {
			return err
		}
	}
	h.plots.gridMode = on
	if h.dirtyEngine == nil {
		h.dirtyEngine = make(map[int32]bool)
	}
	h.dirtyEngine[0] = true
	h.plots.globeTexture.Full = true
	h.plots.globeTexture.Plots = nil
	h.setDirty(3, true)
	return nil
}
func MapGrid(p gamecore.Provider) (bool, error) {
	if err := Check(p); err != nil {
		return false, err
	}
	h := activeClient.Load().host
	return h.plots.live && h.plots.gridMode, nil
}

//export x5_map_grid
func x5_map_grid(token C.uintptr_t, mode C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return -1
	}
	if mode >= 0 {
		if err := h.setGridMode(mode != 0, true); err != nil {
			h.fail(err)
			return -1
		}
	}
	if h.plots.live && h.plots.gridMode {
		return 1
	}
	return 0
}
