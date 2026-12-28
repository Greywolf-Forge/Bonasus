//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "city_layout.h"
*/
import "C"

import (
	"errors"
	"math"
	"unsafe"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
)

func (h *services) cityAqueductSources(p gamecore.Provider, city uintptr, plot [2]int32) (*lsystem.CityAqueductSources, error) {
	v := new(lsystem.CityAqueductSources)
	if err := readCityDetailValues(p, h, map[string]*float32{
		"AQUEDUCT_PLOT_SEARCH_DIST":   &v.SearchDistance,
		"AQUEDUCT_MIN_SEGMENT_LENGTH": &v.MinLength,
		"AQUEDUCT_HEIGHT_CUTOFF":      &v.HeightCutoff,
		"AQUEDUCT_CUT_RADIUS":         &v.CutRadius,
		"AQUEDUCT_CUT_DENSITY":        &v.CutDensity,
		"AQUEDUCT_SOURCE_MIN_DIST":    &v.SourceMin,
		"AQUEDUCT_SOURCE_MAX_DIST":    &v.SourceMax,
		"AQUEDUCT_SINK_MIN_DIST":      &v.SinkMin,
		"AQUEDUCT_SINK_MAX_DIST":      &v.SinkMax,
		"AQUEDUCT_SINK_TWIST":         &v.Twist,
		"AQUEDUCT_MAIN_SCALE":         &v.MainScale,
		"AQUEDUCT_HEIGHT_SCALE":       &v.HeightScale,
	}); err != nil {
		return nil, err
	}
	if !(v.SearchDistance >= 0 && float64(v.SearchDistance) <= math.MaxInt32) {
		return nil, errors.New("invalid aqueduct search distance")
	}
	var same C.int
	enabled, err := h.engineSettings.Toggle("AqueductSource")
	if err != nil {
		return nil, err
	}
	if enabled {
		same = 1
	}
	var packet C.x5_aqueduct_sources
	var f C.x5_failure
	if C.x5_city_aqueduct_v1(p.Handle, p.Base, C.uintptr_t(city), C.int32_t(v.SearchDistance), same, &packet, &f) == 0 {
		return nil, errors.New(C.GoString(&f.text[0]))
	}
	defer C.x5_city_aqueduct_drop(packet.owner)
	if err = Check(p); err != nil {
		return nil, err
	}
	if [2]int32{int32(packet.x), int32(packet.y)} != plot {
		return nil, errors.New("aqueduct plot changed during capture")
	}
	for _, c := range unsafe.Slice(packet.plots, int(packet.count)) {
		v.Candidates = append(v.Candidates, lsystem.AqueductPlot{
			Tile: [2]int32{int32(c.x), int32(c.y)}, Point: [2]float32{float32(c.px), float32(c.py)}, Weight: float32(c.weight)})
	}
	const tangent, normal = "AQUEDUCT_SPLIT_NOISE_TANGENT", "AQUEDUCT_SPLIT_NOISE_NORMAL"
	curves, err := h.detailCurves(p, []string{tangent, normal})
	if err != nil {
		return nil, err
	}
	for name, keys := range map[string]*[][2]float32{tangent: &v.Tangent, normal: &v.Normal} {
		for _, k := range curves[name] {
			*keys = append(*keys, [2]float32{k.At, k.Value})
		}
	}
	for _, art := range []struct {
		tag    string
		target *string
	}{{"ART_AQUEDUCT_SEGMENT", &v.Segment}, {"ART_AQUEDUCT_ENDPIECE", &v.Endpiece}, {"ART_AQUEDUCT_WELL", &v.Well}} {
		path, err := MiscPath(p, art.tag)
		if err != nil {
			return nil, err
		}
		*art.target = path
	}
	return v, nil
}
