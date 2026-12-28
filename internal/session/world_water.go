//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "terrain_view.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type waterPlaneSample struct{ scale, u, v, alpha float32 }

type worldWater struct {
	seconds, pending float32
	first            waterPlaneSample
	value            presentation.WaterUVObservation
	normal           *waterPlaneSample
	binding          *worldWaterBinding
}

func readWaterPlane(p gamecore.Provider, index int, alpha bool) (waterPlaneSample, error) {
	var out C.x5_water_plane_sample_v1
	var failure C.x5_failure
	var withAlpha C.int32_t
	if alpha {
		withAlpha = 1
	}
	if C.x5_water_plane_read_v1(p.Handle, p.Base, C.size_t(index), withAlpha, &out, &failure) == 0 {
		return waterPlaneSample{}, fmt.Errorf("Water plane %d: %s", index, C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return waterPlaneSample{}, err
	}
	return waterPlaneSample{float32(out.scale), float32(out.u), float32(out.v), float32(out.alpha)}, nil
}

func (s *plotScene) initWater(p gamecore.Provider) error {
	if s.water != nil {
		return errors.New("Water already created for this landscape")
	}
	render, err := getDefineInt(p, "RENDER_WATER")
	if err != nil {
		return err
	}
	if render == 0 {
		if s.waterOption.OnlyIfRendered {

			s.waterOption = WorldWaterOption{}
		}
		if s.waterOption.Assets != nil {
			return errors.New("water material requested with RENDER_WATER disabled")
		}
		return nil
	}
	first, err := readWaterPlane(p, 0, false)
	if err != nil {
		return err
	}

	s.water = &worldWater{first: first}
	return s.water.rebuild(func() (waterPlaneSample, error) { return readWaterPlane(p, 1, true) })
}

func waterRows(plane waterPlaneSample, seconds float32, second bool) ([2][4]uint32, error) {
	var rows [2][4]uint32
	x := plane.scale
	u := float32(pc24.Mul(float64(plane.u), float64(seconds)))
	v := float32(pc24.Mul(float64(plane.v), float64(seconds)))
	if !unitSubFinite(x) || !unitSubFinite(u) || !unitSubFinite(v) {
		return rows, errors.New("nonfinite Water UV coefficient")
	}
	if second {
		x, v = -x, -v
	}
	rows[0][0], rows[1][1] = math.Float32bits(x), math.Float32bits(plane.scale)
	rows[0][2], rows[1][2] = math.Float32bits(u), math.Float32bits(v)
	return rows, nil
}

func (w *worldWater) rebuild(readSecond func() (waterPlaneSample, error)) error {
	first, err := waterRows(w.first, w.seconds, false)
	if err != nil {
		return err
	}
	plane, err := readSecond()
	if err != nil {
		return err
	}

	w.first = plane
	second, err := waterRows(plane, w.seconds, true)
	if err != nil {
		return err
	}
	if !unitSubFinite(plane.alpha) {
		return errors.New("nonfinite Water material alpha")
	}
	w.value = presentation.WaterUVObservation{UV: [2][2][4]uint32{first, second}, Alpha: math.Float32bits(plane.alpha)}
	return nil
}

func (w *worldWater) advance(delta float32, frozen func() (bool, error), readSecond func() (waterPlaneSample, error)) error {

	step := float32(pc24.Add(float64(w.pending), float64(delta)))
	if !unitSubFinite(step) {
		return errors.New("nonfinite Water step")
	}
	if step > -.005 && step < .005 {
		w.pending = step
		return nil
	}
	stop, err := frozen()
	if err != nil {
		return err
	}
	w.pending = 0
	if !stop {
		next := float32(pc24.Add(float64(w.seconds), float64(step)))
		if !unitSubFinite(next) {
			return errors.New("nonfinite Water time")
		}
		w.seconds = next
	}

	return w.rebuild(readSecond)
}

func (s *plotScene) publishWater(p gamecore.Provider, publication *presentation.UnitFramePublication) error {
	if s.waterOption.Assets != nil && (s.water == nil || s.water.binding == nil) {
		return errors.New("WORLD water publication before required material selection")
	}
	if s.water == nil {
		return nil
	}
	if err := s.water.advance(publication.Frame.Delta,
		func() (bool, error) { return ClientOption(p, true, 5) },
		func() (waterPlaneSample, error) { return readWaterPlane(p, 1, true) }); err != nil {
		return err
	}

	value, err := s.water.materialUV()
	if err != nil {
		return err
	}
	publication.Water = &value
	return nil
}
