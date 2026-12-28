//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "tile_art.h"
*/
import "C"

import (
	"errors"
	"image"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (h *services) markPlotTexture(x, y int) error {
	if !h.plots.live || h.plots.fog == nil {
		return errors.New("plot texture change outside the live graphical map")
	}
	plot := image.Pt(x, y)
	if !plot.In(image.Rectangle{Max: h.plots.fog.Size()}) {
		return errors.New("plot texture change outside the SDK map")
	}
	h.plots.globeTexture.Mark(plot)
	return h.noteMinimapPlot(x, y)
}

//export x5_mark_plot_texture
func x5_mark_plot_texture(token C.uintptr_t, x, y C.int) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	if e := h.markPlotTexture(int(x), int(y)); e != nil {
		h.fail(e)
		return 0
	}
	return 1
}

func PendingGlobeTexture(p gamecore.Provider) (presentation.GlobeTextureChanges, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return presentation.GlobeTextureChanges{}, e
	}
	return h.plots.globeTexture.Snapshot(), nil
}
