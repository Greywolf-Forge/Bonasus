//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "selection.h"
#include "plot_scene.h"
*/
import "C"
import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
	"cmp"
	"errors"
	"image"
	"slices"
)

func (h *services) toggleYieldVisibility(p gamecore.Provider) error {
	next := !h.showYields
	if profile := h.mapProfile; profile != nil {
		if err := displayPublication(profile.SetDisplayFlag(&profile.Yields, next)); err != nil {
			return err
		}
	}
	h.showYields = next
	if err := h.updateYieldSymbols(p); err != nil {
		return err
	}
	h.setDirty(3, true)
	return nil
}

func (h *services) updateYieldSymbols(p gamecore.Provider) error {
	if !h.plots.live {
		return nil
	}
	_, err := nativeSelection(p, h.group, C.X5_N_UPDATE_SYMBOLS, nil, 0)
	if err != nil {
		return err
	}
	return Check(p)
}

func MapYieldLayer(p gamecore.Provider) (*terrain.YieldLayer, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	return activeClient.Load().host.visibleYieldLayer(p)
}

func (h *services) visibleYieldLayer(p gamecore.Provider) (*terrain.YieldLayer, error) {
	if !h.plots.yieldDirty {
		return h.plots.yieldLayer, nil
	}
	var rows []terrain.YieldSymbol
	for _, v := range h.plots.handles {
		if v.Kind != C.X5_P_YIELD || v.Hidden || v.Positioned == 0 {
			continue
		}
		rows = append(rows, terrain.YieldSymbol{Serial: v.Serial, At: image.Pt(v.X, v.Y), Point: v.Point,
			Scale: v.Scale, Alpha: v.Alpha, Offset: v.Offset, Yields: v.Yields})
	}
	if len(rows) != 0 {
		relief, ok := h.landscape.(*terrain.Relief)
		if !ok {
			return nil, errors.New("yield symbols require the active landscape scale")
		}
		maximum, err := getDefineInt(p, "MAX_YIELD_STACK")
		if err != nil {
			return nil, err
		}
		if maximum <= 0 {
			return nil, errors.New("invalid SDK MAX_YIELD_STACK")
		}
		for i := range rows {
			rows[i].PlotSize = relief.PlotSize()
			rows[i].Maximum = int(maximum)
		}
		slices.SortFunc(rows, func(a, b terrain.YieldSymbol) int { return cmp.Compare(a.Serial, b.Serial) })
	}
	h.plots.yieldLayer = terrain.NewYieldLayer(rows)
	h.plots.yieldDirty = false
	return h.plots.yieldLayer, nil
}
