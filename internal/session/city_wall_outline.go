//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_layout.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
)

func (h *services) wallOutline(p gamecore.Provider) (*lsystem.CityWallOutline, error) {
	if h.cityWallOutline != nil {
		return h.cityWallOutline, nil
	}
	raw, present := h.engineSettings.Text("WallOutline")
	if !present {
		return nil, nil
	}
	val, err := strconv.ParseFloat(raw, 64)
	if err != nil || math.IsNaN(val) || math.IsInf(val, 0) {
		return nil, fmt.Errorf("invalid wall outline tolerance %q", raw)
	}
	var q C.x5_wall_outline
	var failure C.x5_failure
	if C.x5_wall_outline_v1(p.Handle, p.Base, &q, &failure) == 0 {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return nil, err
	}
	v := &lsystem.CityWallOutline{
		LargeLeafMinSize: int(q.leaf_size), LargeLeafMargin: int(q.leaf_margin),
		Cell: float32(q.cell), Tolerance: float32(q.tolerance), MinAngle: float32(q.angle), MinEdge: float32(q.edge),
		MinIndentAngle: float32(q.indent_angle), MaxIndentDepth: float32(q.indent_depth),
		MaxDip: float32(q.dip), MinCornerAngle: float32(q.corner), GateWidth: float32(q.width),
		Outset: float32(q.outset), MaxOutset: float32(q.max_outset), RiverClearance: float32(q.clearance),
		MaxSkew: float32(q.skew), OffsetComp: float32(q.compensate), Wonder: int32(q.wonder), WonderRotation: float32(q.turn),
	}
	for _, x := range [...]float32{v.Cell, v.Tolerance, v.MinAngle, v.MinEdge, v.MinIndentAngle, v.MaxIndentDepth, v.MaxDip,
		v.MinCornerAngle, v.GateWidth, v.Outset, v.MaxOutset, v.RiverClearance, v.MaxSkew, v.OffsetComp, v.WonderRotation} {
		if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
			return nil, errors.New("nonfinite SDK wall outline parameter")
		}
	}
	if strconv.FormatFloat(float64(v.Tolerance), 'g', 6, 64) != raw {
		return nil, fmt.Errorf("wall outline setting %q differs from active SDK tolerance %g", raw, v.Tolerance)
	}
	if v.Cell <= 0 {
		v.Cell = 22.5
	}
	if v.GateWidth > 0 {
		if q.route_count == 0 || q.routes == nil || q.coordinate_count == 0 || q.coordinates == nil ||
			q.route_count > math.MaxInt32 || q.coordinate_count > math.MaxInt32 {
			return nil, errors.New("missing or oversized SDK wall route table")
		}
		if v.GateArt, err = h.codePage.Decode([]byte(C.GoString(q.gate_art))); err != nil {
			return nil, err
		}
		if v.EmptyArt, err = h.codePage.Decode([]byte(C.GoString(q.empty_art))); err != nil {
			return nil, err
		}
		coordinates := unsafe.Slice((*float32)(unsafe.Pointer(q.coordinates)), int(q.coordinate_count))
		v.Routes = make(map[string][][4]float32, int(q.route_count))
		for _, r := range unsafe.Slice(q.routes, int(q.route_count)) {
			key := C.GoString(r.path)
			lines, err := wallRouteLines(coordinates, int(r.first), int(r.count))
			if err != nil {
				return nil, fmt.Errorf("wall route %q: %w", key, err)
			}
			if key == "" {
				return nil, errors.New("empty wall route path")
			}
			if _, seen := v.Routes[key]; !seen {
				v.Routes[key] = lines
			}
		}
	}
	h.cityWallOutline = v
	return v, nil
}

func wallRouteLines(src []float32, first, count int) ([][4]float32, error) {
	if first < 0 || first > len(src) || count < 0 || count > (len(src)-first)/4 {
		return nil, errors.New("segment range outside SDK coordinates")
	}
	out := make([][4]float32, count)
	for i := range out {
		for j := range out[i] {
			x := src[first+i*4+j]
			if !(x >= -math.MaxFloat32 && x <= math.MaxFloat32) {
				return nil, errors.New("nonfinite route coordinate")
			}
			out[i][j] = x
		}
	}
	return out, nil
}

func (h *services) wallRoads(p gamecore.Provider, city uintptr, wall *lsystem.CityWallSources) error {
	var packet C.x5_wall_nearby
	var failure C.x5_failure
	if C.x5_wall_nearby_v1(p.Handle, p.Base, C.uintptr_t(city), C.int32_t(wall.Outline.Wonder), &packet, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	defer C.x5_wall_nearby_drop(packet.owner)
	if err := Check(p); err != nil {
		return err
	}
	wall.HasGateWonder = packet.has_wonder != 0
	for _, q := range unsafe.Slice(packet.roads, int(packet.count)) {
		v := lsystem.CityWallRoad{Home: q.home != 0, Point: [2]float32{float32(q.px), float32(q.py)}}
		if q.symbol != nil {
			plot := h.plots.handles[q.symbol]
			if plot == nil || plot.X != int(q.x) || plot.Y != int(q.y) {
				return errors.New("wall route outside its plot owner")
			}
			if r := plot.route; r != nil {
				if r.Choice.Quarter < 0 || r.Choice.Quarter >= 4 {
					return errors.New("wall route has invalid quarter turn")
				}
				v.File, v.Quarter = r.Choice.File, r.Choice.Quarter
			}
		}
		wall.Roads = append(wall.Roads, v)
	}
	return nil
}
