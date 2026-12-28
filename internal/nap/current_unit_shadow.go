// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type UnitShadowUpdate struct {
	Root, Shadow, Attach                                   int
	ArtScale, ArtShadowScale, GlobalShadowScale, CullValue float32
	Sea                                                    bool
	FrozenAnimations                                       func() (bool, error)
	GlobalUnitScale                                        func() (float32, error)
	WaterHeight                                            func() (float32, error)
	TerrainHeight                                          func([3]float32, bool) (float32, error)
	Terrain                                                CurrentTerrainSample

	ModelUpdate func(root int, at float32, controllers bool) error
}

func (s *CurrentTree) UpdateUnitShadow(op UnitShadowUpdate) (bool, error) {
	if op.Shadow == -1 {
		return false, nil
	}
	if s == nil || !s.valid(op.Root) || !s.valid(op.Shadow) {
		return false, errors.New("Unit shadow update requires its actual loaded roots")
	}
	anchor := s.nodes[op.Root].local.Translation
	if op.Attach != -1 {
		if op.FrozenAnimations == nil {
			return false, errors.New("Unit shadow lacks its reached frozen-animation query")
		}
		frozen, err := op.FrozenAnimations()
		if err != nil {
			return false, err
		}
		if !frozen {
			if !s.valid(op.Attach) {
				return false, errors.New("Unit shadow attach node is absent")
			}
			anchor = s.nodes[op.Attach].world.Translation
		}
	}
	for _, value := range anchor {
		if !finite32(value) {
			return false, errors.New("Unit shadow anchor is nonfinite")
		}
	}
	local := s.nodes[op.Shadow].local
	if op.GlobalUnitScale == nil {
		return false, errors.New("Unit shadow lacks its current global-scale query")
	}
	global, err := op.GlobalUnitScale()
	if err != nil {
		return false, err
	}
	for _, value := range []float32{global, op.ArtScale, op.GlobalShadowScale, op.ArtShadowScale} {
		if !finite32(value) {
			return false, errors.New("Unit shadow scale operand is nonfinite")
		}
	}

	virtual := pc24.Mul(float64(op.ArtScale), float64(global))
	multiplied := float32(pc24.Mul(virtual, float64(op.GlobalShadowScale)))
	scale := float32(pc24.Mul(float64(op.ArtShadowScale), float64(multiplied)))
	if !finite32(scale) {
		return false, unsupportedCurrent("Unit shadow scale overflow")
	}
	epsilon := float64(math.Float32frombits(0x3ba3d70a))
	changed := func(next, old float32) bool {
		return float64(next) <= pc24.Sub(float64(old), epsilon) ||
			pc24.Add(float64(old), epsilon) <= float64(next)
	}

	if !changed(anchor[0], local.Translation[0]) && !changed(anchor[1], local.Translation[1]) &&
		!changed(scale, local.Scale) {
		return false, nil
	}
	if op.WaterHeight == nil {
		return false, errors.New("Unit shadow lacks its water-height query")
	}
	water, err := op.WaterHeight()
	if err != nil {
		return false, err
	}
	if op.TerrainHeight == nil {
		return false, errors.New("Unit shadow lacks its raw terrain-height query")
	}
	height, err := op.TerrainHeight(anchor, false)
	if err != nil {
		return false, err
	}
	if !finite32(water) || !finite32(height) {
		return false, errors.New("Unit shadow ground height is nonfinite")
	}
	if height < water {
		height = water
	}
	local.Translation = [3]float32{anchor[0], anchor[1], height}
	local.Scale = math.Float32frombits(math.Float32bits(scale) & 0x7fffffff)
	if err := s.SetLocal(op.Shadow, local); err != nil {
		return false, err
	}
	if op.ModelUpdate == nil {
		return true, errors.New("Unit shadow lacks its actual model-update receiver")
	}
	if err := op.ModelUpdate(op.Shadow, 0, true); err != nil {
		return true, err
	}
	if err := s.AlignToTerrain(op.Shadow, !op.Sea, true, op.CullValue, op.Terrain); err != nil {
		return true, err
	}
	return true, op.ModelUpdate(op.Shadow, 0, true)
}
