//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "plot_layers.h"
#include "world_builder.h"
#include <stdlib.h>
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
	"errors"
	"unsafe"
)

func LandscapeMarks(p gamecore.Provider) (presentation.LandscapeMarks, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return presentation.LandscapeMarks{}, e
	}
	if h.plots.layers == nil {
		return presentation.LandscapeMarks{}, nil
	}
	return h.plots.layers.Snapshot(), nil
}

//export x5_plot_manager_live
func x5_plot_manager_live(module, base unsafe.Pointer) C.int {
	v := activeClient.Load()
	if v == nil || v.provider.Handle != module || v.provider.Base != base || Check(v.provider) != nil {
		return -1
	}
	return truth(v.host.plots.layers != nil)
}

//export x5_plot_mark
func x5_plot_mark(token C.uintptr_t, op, x, y, style, layer C.int, r, g, b, a C.float) C.int {
	h := mapOwner(token)
	if h == nil {
		return 0
	}
	l := h.plots.layers
	if l == nil {
		return 1
	}
	rgba := [4]float32{float32(r), float32(g), float32(b), float32(a)}
	switch op {
	case C.X5_MARK_ADD:
		l.Add(presentation.ColoredPlot{X: int32(x), Y: int32(y), Layer: int32(layer), Style: int32(style), RGBA: rgba})
	case C.X5_MARK_CLEAR:
		l.ClearPlots(int32(layer))
	case C.X5_BORDER_FILL:
		if e := l.Fill(int32(x), int32(y), int32(layer), rgba); e != nil {
			h.fail(e)
			return 0
		}
	case C.X5_BORDER_CLEAR:
		l.ClearBorders(int32(layer))
	default:
		h.fail(errors.New("unknown landscape mark operation"))
		return 0
	}
	return 1
}

func MiscPath(p gamecore.Provider, tag string) (string, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return "", e
	}
	name := C.CString(tag)
	defer C.free(unsafe.Pointer(name))
	var path *C.char
	var f C.x5_failure
	if C.x5_misc_path_v1(p.Handle, p.Base, name, &path, &f) == 0 {
		return "", errors.New(C.GoString(&f.text[0]))
	}
	file, e := h.codePage.Decode([]byte(C.GoString(path)))
	return file, errors.Join(e, Check(p))
}

func MapPlotMarks(p gamecore.Provider) (*terrain.PlotMarks, error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return nil, e
	}
	return h.currentPlotMarks(p)
}
func (h *services) currentPlotMarks(p gamecore.Provider) (*terrain.PlotMarks, error) {
	if h.plots.layers == nil {
		return nil, nil
	}
	view, changed := h.plots.layers.SnapshotSince(h.plots.markRevision)
	if !changed {
		return h.plots.markView, nil
	}
	var plots, borders string
	var underFeatures bool
	var e error
	if len(view.Plots) > 0 {
		plots, e = MiscPath(p, "PLOT_TEXTURE")
		if e != nil {
			return nil, e
		}
	}
	if len(view.Borders) > 0 {
		under, e := getDefineInt(p, "RENDER_AREABORDER_UNDER_FEATURES")
		if e != nil {
			return nil, e
		}
		underFeatures = under != 0
		borders, e = MiscPath(p, "AREA_BORDER_TEXTURE")
		if e != nil {
			return nil, e
		}
	}
	var snapshot *terrain.PlotMarks
	if len(view.Plots) != 0 || len(view.Borders) != 0 {
		snapshot = terrain.NewPlotMarks(view, plots, borders, underFeatures)
	}
	if !h.plots.markView.Equal(snapshot) {
		h.plots.markView = snapshot
	}
	h.plots.markRevision = view.Revision
	return h.plots.markView, nil
}

const highlightPlotLayer = 5

func (h *services) updateHighlightPlot(p gamecore.Provider) error {
	var next unsafe.Pointer
	var at [2]C.int
	var rgba [4]C.float
	var f C.x5_failure
	if C.x5_highlight_plot_v1(p.Handle, p.Base, &next, &at[0], &rgba[0], &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	if e := Check(p); e != nil {
		return e
	}
	l := h.plots.layers
	if l == nil || next == h.plots.highlight {
		return nil
	}
	if h.plots.highlight != nil {
		l.ClearBorders(highlightPlotLayer)
	}
	h.plots.highlight = next
	if next == nil {
		return nil
	}
	return l.Fill(int32(at[0]), int32(at[1]), highlightPlotLayer,
		[4]float32{float32(rgba[0]), float32(rgba[1]), float32(rgba[2]), float32(rgba[3])})
}

func UpdatePlotLayers(p gamecore.Provider) error {
	h, e := postMenuOwner(p)
	if e != nil {
		return e
	}
	if h.interfaceBits[26] {
		if e := h.updateHighlightPlot(p); e != nil {
			return e
		}
		h.setDirty(26, false)
	}
	for _, step := range [...]struct {
		bit int32
		op  C.int
	}{{27, C.X5_WB_COLOR_PLOTS}, {28, C.X5_WB_BLOCKADED_PLOTS}} {
		if !h.interfaceBits[step.bit] {
			continue
		}
		if _, e := builderSDK(p, step.op); e != nil {
			return e
		}
		h.setDirty(step.bit, false)
	}
	return nil
}
