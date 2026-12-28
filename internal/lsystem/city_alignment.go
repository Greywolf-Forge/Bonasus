// SPDX-License-Identifier: MIT
package lsystem

import (
	"fmt"
	"math"
	"strings"

	"bonasusx5/internal/pc24"
)

type CityRiverBank byte

const (
	NoCityRiver CityRiverBank = iota + 1
	riverSouth
	riverWest
	riverNorth
	riverEast
)

func FirstCityRiverBank(crossing func(int) (bool, error)) (CityRiverBank, error) {
	for i, direction := range [...]int{4, 6, 0, 2} {
		ok, err := crossing(direction)
		if err != nil {
			return 0, err
		}
		if ok {
			return riverSouth + CityRiverBank(i), nil
		}
	}
	return NoCityRiver, nil
}

type CityAlignment struct {
	PlotSize     float32
	River        CityRiverBank
	PushAxis     [3]float32
	Water        func() float32
	Height       func([3]float32, bool) (float32, error)
	InvalidLists func()
	DebugPoint   func([2]float32)
}

func (a CityAlignment) Adjust(art ArtRefDefinition, xy [2]float32, frame DefinitionTransform, anchor *[3]float32, local *DefinitionTransform, p DefinitionPrecision) error {
	name, _ := cityScalar(art.Attributes, "szSpecialLayout")
	if !p.valid() {
		return fmt.Errorf("invalid City model alignment precision")
	}
	var angle float32
	var offset [3]float32
	switch {
	case strings.EqualFold(name, "Coast"):
		origin := cityModelFramePoint(xy, frame, p)
		var err error
		angle, err = a.coastAngle(art.Attributes, origin, p)
		if err != nil {
			return err
		}
	case strings.EqualFold(name, "CityRiver"):
		if !finiteRegion(a.PlotSize) || a.PlotSize <= 0 || a.River < NoCityRiver || a.River > riverEast {
			return fmt.Errorf("CityRiver requires SDK plot size and crossing observation")
		}
		if a.River == NoCityRiver {
			return nil
		}
		half := a.PlotSize * 0.5
		i := a.River - riverSouth
		offset = [...][3]float32{{0, -half, 0}, {-half, 0, 0}, {0, half, 0}, {half, 0, 0}}[i]
		degrees := [...]float64{0, 270, 180, 90}[i]
		angle = -float32(p.mul(degrees, math.Float64frombits(0x3f91df46a2529d39)))
	default:
		return nil
	}
	if !finiteRegion(angle) || math.Abs(float64(angle)) >= 1<<63 {
		return fmt.Errorf("invalid City model angle %g", angle)
	}
	r := nativeRadiansZRotation(angle)
	local.Rotation = nativeMultiplyRotation(r, local.Rotation, p)
	if strings.EqualFold(name, "Coast") {
		push, err := CityScalarNumber(art.Attributes, "fPushX", 0)
		if err != nil {
			return err
		}
		for j := range offset {
			offset[j] = a.PushAxis[j] * push
		}
		offset = nativeRotateVector(r, offset, p)
	}
	for i, delta := range offset {
		anchor[i] += delta
		if !finiteRegion(anchor[i]) {
			return fmt.Errorf("invalid City model anchor after %s", name)
		}
	}
	return nil
}

type coastSample struct {
	x, y, weight float32
	wet          bool
}

func (s coastSample) point(origin [3]float32, angle float32, p DefinitionPrecision) ([2]float32, error) {
	x, y := pc24.RotateAddXY(s.x, s.y, origin[0], origin[1], angle, p == DefinitionPrecision53)
	if !finiteRegion(x) || !finiteRegion(y) {
		return [2]float32{}, fmt.Errorf("nonfinite City coast sample")
	}
	return [2]float32{x, y}, nil
}

func cityScalarList(attrs []AttributePayload, key string) ([]string, bool) {
	for _, a := range attrs {
		if a.Class == "ScalarList" && strings.EqualFold(a.Key, key) {
			return a.Values, true
		}
	}
	return nil, false
}

func (a CityAlignment) coastAngle(attrs []AttributePayload, origin [3]float32, p DefinitionPrecision) (float32, error) {
	use, err := cityFlag(attrs, "bUseCostAligner")
	if err != nil || !use {
		return 0, err
	}
	box, err := CityScalarNumber(attrs, "fAlignerBoxSize", 20)
	if err != nil {
		return 0, err
	}
	xs, xok := cityScalarList(attrs, "lAlignerPointsX")
	ys, yok := cityScalarList(attrs, "lAlignerPointsY")
	wet, wok := cityScalarList(attrs, "lAlignerPointsWet")
	weights, kok := cityScalarList(attrs, "lAlignerPointsWeight")
	if !xok || !yok || !wok || !kok || len(xs) != len(ys) || len(xs) != len(wet) || len(xs) != len(weights) {

		if a.InvalidLists == nil {
			return 0, fmt.Errorf("invalid City coast aligner lists")
		}
		a.InvalidLists()
		return 0, nil
	}
	samples := make([]coastSample, len(xs))
	for i := range samples {
		x, err := definitionNumber(xs[i])
		if err != nil {
			return 0, err
		}
		y, err := definitionNumber(ys[i])
		if err != nil {
			return 0, err
		}
		w, err := scalarInteger(wet[i])
		if err != nil {
			return 0, err
		}
		weight, err := definitionNumber(weights[i])
		if err != nil {
			return 0, err
		}
		samples[i] = coastSample{x * box, y * box, weight, w != 0}
	}
	if len(samples) > 0 && (a.Water == nil || a.Height == nil) {
		return 0, fmt.Errorf("City coast alignment requires water and raw terrain")
	}
	best, winner := float32(-math.MaxFloat32), float32(0)
	step := float64(math.Float32frombits(0x3ea0d97c))
	stop := float64(math.Float32frombits(0x40c90fdb))
	for angle := float32(0); ; {
		score := float32(0)
		for _, s := range samples {
			at, err := s.point(origin, angle, p)
			if err != nil {
				return 0, err
			}
			water := a.Water()
			height, err := a.Height([3]float32{at[0], at[1], 0}, false)
			if err != nil {
				return 0, err
			}
			if !finiteRegion(height) || !finiteRegion(water) {
				return 0, fmt.Errorf("nonfinite City coast terrain")
			}
			if (height < water) == s.wet {
				score += s.weight
				if !finiteRegion(score) {
					return 0, fmt.Errorf("nonfinite City coast score")
				}
			}
		}
		if score > best {
			best, winner = score, angle
		}

		next := p.add(float64(angle), step)
		if next >= stop {
			break
		}
		angle = float32(next)
	}
	override, err := CityScalarNumber(attrs, "fAlignerOverride", -1)
	if err != nil {
		return 0, err
	}
	if override != -1 {
		winner = override
	}
	if a.DebugPoint != nil {
		for _, s := range samples {
			at, err := s.point(origin, winner, p)
			if err != nil {
				return 0, err
			}
			a.DebugPoint(at)
		}
	}
	return winner, nil
}
