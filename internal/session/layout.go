//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "layout.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/gamecore"
)

type AreaSummary struct {
	Plots, Areas, Land, Assigned int
	Stale                        int `json:",omitempty"`
}

type Layout struct {
	InitialAreas                                          *AreaSummary `json:",omitempty"`
	WorldWidth, WorldHeight, PlotsPerCellX, PlotsPerCellY int
	Width, Height, TopLatitude, BottomLatitude            int
	WrapX, WrapY                                          bool
}

func mapDimensions(w, h, cx, cy int32) (int32, int32, error) {
	if w < 1 || h < 1 || cx < 1 || cy < 1 {
		return 0, 0, errors.New("SDK map dimensions must be positive")
	}
	x, y := int64(w)*int64(cx), int64(h)*int64(cy)
	if x > math.MaxInt32 || y > math.MaxInt32 || x > math.MaxInt32/y {
		return 0, 0, fmt.Errorf("map %dx%d exceeds the SDK signed plot index", x, y)
	}
	return int32(x), int32(y), nil
}

func allocatedLayout(p gamecore.Provider) (Layout, error) {
	var v C.x5_layout
	var f C.x5_failure
	if C.x5_layout_observe_v1(p.Handle, p.Base, &v, &f) == 0 {
		return Layout{}, errors.New(C.GoString(&f.text[0]))
	}
	w, h, err := mapDimensions(int32(v.grid_width), int32(v.grid_height), 1, 1)
	if err != nil {
		return Layout{}, err
	}
	if w*h != int32(v.plots) || v.assigned != v.plots {
		return Layout{}, fmt.Errorf("SDK map %dx%d has %d plots, %d assigned", w, h, v.plots, v.assigned)
	}
	return Layout{
		Width: int(w), Height: int(h), TopLatitude: int(v.latitude_top), BottomLatitude: int(v.latitude_bottom),
		WrapX: v.wrap_x != 0, WrapY: v.wrap_y != 0,
		InitialAreas: &AreaSummary{int(v.plots), int(v.areas), int(v.land), int(v.assigned), int(v.stale)},
	}, nil
}

func InspectMapLayout(p gamecore.Provider) (Layout, error) { return startMap(p, false) }

func InitializeMap(p gamecore.Provider) (Layout, error) { return startMap(p, true) }

func startMap(p gamecore.Provider, allocate bool) (r Layout, err error) {
	h, e := postMenuOwner(p)
	if e != nil {
		return r, e
	}
	if !h.gameStarted || h.mapScript == nil || h.layoutInspected {
		return r, errors.New("map layout requires a fresh game and its active script")
	}
	var b C.x5_layout
	var f C.x5_failure
	if C.x5_layout_source_v1(p.Handle, p.Base, &b, &f) == 0 {
		return r, errors.New(C.GoString(&f.text[0]))
	}
	h.mapScript.plotsPerCellX, h.mapScript.plotsPerCellY = int32(b.cell_width), int32(b.cell_height)
	if _, _, e = mapDimensions(int32(b.world_width), int32(b.world_height), int32(b.cell_width), int32(b.cell_height)); e != nil {
		return r, e
	}
	h.layoutInspected = true
	var create C.int
	if allocate {
		if e = h.signs.begin(activeClient.Load().token); e != nil {
			return r, e
		}
		create = 1
	}
	if C.x5_layout_start_v1(p.Handle, p.Base, create, &b, &f) == 0 {
		h.fail(errors.New(C.GoString(&f.text[0])))
	}
	if e = Check(p); e != nil {
		return r, e
	}
	r = Layout{WorldWidth: int(b.world_width), WorldHeight: int(b.world_height), PlotsPerCellX: int(b.cell_width), PlotsPerCellY: int(b.cell_height),
		Width: int(b.grid_width), Height: int(b.grid_height), TopLatitude: int(b.latitude_top), BottomLatitude: int(b.latitude_bottom), WrapX: b.wrap_x != 0, WrapY: b.wrap_y != 0}
	if allocate {
		if b.stale != 0 {
			return r, fmt.Errorf("new SDK map has %d plots outside their area", b.stale)
		}
		h.mapAllocated = true
		h.mapScript.grid = r
		r.InitialAreas = &AreaSummary{int(b.plots), int(b.areas), int(b.land), int(b.assigned), 0}
	}
	return r, nil
}
