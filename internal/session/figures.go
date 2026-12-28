//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "figures.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"errors"
	"unsafe"
)

type FigureArt struct {
	Required                 int
	Tag, NIF, ShaderNIF, KFM string
	Scale                    float32
}
type VisibleUnit struct {
	PrimaryColor                                                      nap.UnitPrimaryColor
	TeamColor                                                         [3]float32
	ShowBody                                                          bool
	Center, PlotFighting, UnitFighting, RenderAlways                  bool
	SelectionIndex, SelectionLimit                                    int
	Body                                                              *UnitBody `json:",omitempty"`
	Unit                                                              UnitRef
	X, Y, Facing                                                      int
	Selected, Ground, SelectionHead, SelectionBusy, CanMove, HasMoved bool
	SelectionXY                                                       [2]float32 `json:",omitempty"`
	BelowWaterCursor, CitySelection                                   bool       `json:",omitempty"`
	Type, Button                                                      string
	Figures                                                           []FigureArt
}

func CaptureVisibleUnits(p gamecore.Provider, view *presentation.Visibility) ([]VisibleUnit, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if view == nil {
		return nil, errors.New("unit art requires an active view")
	}
	size := view.Size()
	_, team := view.Perspective()
	var plots []int32
	for y := 0; y < size.Y; y++ {
		for x := 0; x < size.X; x++ {
			if state, _ := view.AtPlot(x, y); state == 2 {
				plots = append(plots, int32(y*size.X+x))
			}
		}
	}
	var data C.x5_visible_figures
	var f C.x5_failure
	if C.x5_observe_figures(p.Handle, p.Base, h.group, C.int(team), (*C.int32_t)(unsafe.Pointer(unsafe.SliceData(plots))), C.size_t(len(plots)), &data, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_drop_figures(data.storage)
	if err := Check(p); err != nil {
		return nil, err
	}
	selected := make(map[UnitRef]bool, len(h.selected))
	for _, u := range h.selected {
		selected[UnitRef{int(u.owner), int(u.id)}] = true
	}
	city, e := (citySelection{p, h}).head()
	if e != nil {
		return nil, e
	}
	all := unsafe.Slice(data.figures, int(data.figure_count))

	decoded := make(map[*C.char]string)
	get := func(from *C.char, to *string) {
		if err != nil || from == nil {
			return
		}
		if value, ok := decoded[from]; ok {
			*to = value
			return
		}
		*to, err = h.codePage.Decode([]byte(C.GoString(from)))
		if err == nil {
			decoded[from] = *to
		}
	}
	out := make([]VisibleUnit, 0, int(data.unit_count))
	for _, v := range unsafe.Slice(data.units, int(data.unit_count)) {
		if uint64(v.first) > uint64(len(all)) || uint64(v.count) > uint64(len(all))-uint64(v.first) {
			return nil, errors.New("invalid source figure range")
		}
		key := UnitRef{int(v.owner), int(v.id)}
		item := VisibleUnit{Unit: key, X: int(v.plot) % size.X, Y: int(v.plot) / size.X, Facing: int(v.facing), Selected: selected[key], Ground: v.ground != 0}
		if holder := h.entities.bySDK[uintptr(v.sdk)]; holder != nil {
			item.Body = snapshotUnitBody(h.entities.byHolder[holder].UnitBody)
		}

		item.ShowBody = v.unit_fight != 0 || v.render_always != 0 || v.plot_fight == 0 && (v.center != 0 || v.selection_index >= 0 && v.selection_index < v.selection_limit)

		item.Center, item.PlotFighting = v.center != 0, v.plot_fight != 0
		item.UnitFighting, item.RenderAlways = v.unit_fight != 0, v.render_always != 0
		item.SelectionIndex, item.SelectionLimit = int(v.selection_index), int(v.selection_limit)
		item.TeamColor = [3]float32{float32(v.color[0]), float32(v.color[1]), float32(v.color[2])}
		item.PrimaryColor, err = nap.ObserveUnitPrimaryColor(int(v.visual_owner), int(v.player_color), int(v.primary_color),
			[4]float32{float32(v.color[0]), float32(v.color[1]), float32(v.color[2]), float32(v.color[3])})
		if err != nil {
			return nil, err
		}
		item.SelectionBusy = data.selection_busy != 0
		item.CanMove, item.HasMoved = v.can_move != 0, v.has_moved != 0
		item.SelectionHead = v.selection_head != 0
		if item.SelectionHead {
			item.SelectionXY = [2]float32{float32(v.cursor_xy[0]), float32(v.cursor_xy[1])}
			item.BelowWaterCursor = v.below_water_cursor != 0
			item.CitySelection = city.ptr != nil
		}
		get(v._type, &item.Type)
		get(v.button, &item.Button)
		if v.count != 0 {
			item.Figures = make([]FigureArt, 0, int(v.count))
		}
		for _, a := range all[int(v.first):int(v.first+v.count)] {
			f := FigureArt{Required: int(a.required), Scale: float32(a.scale)}
			get(a.tag, &f.Tag)
			get(a.nif, &f.NIF)
			get(a.shader, &f.ShaderNIF)
			get(a.kfm, &f.KFM)
			item.Figures = append(item.Figures, f)
		}
		if err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	return out, nil
}
