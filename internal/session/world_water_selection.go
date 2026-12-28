//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (h *services) selectWaterViews(p gamecore.Provider, pub *presentation.UnitFramePublication) error {
	w := h.plots.water
	if w == nil || w.binding == nil || w.binding.plan.Capability != fxcontract.WaterColonization {
		return nil
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok || relief == nil || pub == nil || pub.Water == nil || pub.WaterSunDiffuse == nil || pub.Frame.Incarnation != h.render.epoch {
		return errors.New("water selection lost the producing WORLD")
	}
	owner, err := h.currentEntitySpatial()
	if err != nil {
		return err
	}
	player, team, err := ActivePerspective(p)
	if err != nil {
		return err
	}
	calls := unitSpatialPoseCalls{host: h, provider: p}
	return selectWaterPair(pub, relief.WaterElevation(), int32(player), int32(team), owner,
		func(camera presentation.WorldFrame) ([]terrain.CameraImage, error) {
			return h.currentEntitySpatialImages(p, camera)
		}, func(role string, m presentation.EntitySpatialModel) (bool, error) {
			return calls.waterCaster(role, m, &w.binding.bonus)
		}, calls.captureWaterImage)
}

func selectWaterPair(pub *presentation.UnitFramePublication, height float32, player, team int32,
	owner *presentation.EntitySpatialOwner, images func(presentation.WorldFrame) ([]terrain.CameraImage, error),
	caster func(string, presentation.EntitySpatialModel) (bool, error), capture waterImageCapture) error {
	if pub == nil || pub.Frame.Ordinal == 0 || pub.Frame.Incarnation == 0 || pub.Reflection != nil || pub.Refraction != nil ||
		player < 0 || team < 0 || owner == nil || images == nil || caster == nil || capture == nil {
		return errors.New("invalid or already selected water publication")
	}
	frame := pub.Frame
	mirror, below, err := frame.Camera.WaterViews(height)
	if err != nil {
		return err
	}
	selectView := func(role string, view presentation.WaterView) (*presentation.WaterSelection, error) {
		copies, err := images(view.Camera)
		if err != nil {
			return nil, err
		}
		if len(copies) == 0 {
			return nil, errors.New("water selection has no landscape image")
		}
		pass := &presentation.WaterSelection{Role: role, Incarnation: frame.Incarnation, Ordinal: frame.Ordinal, Viewer: player, Team: team, View: view, Images: make([]presentation.WaterSelectionImage, len(copies))}
		for i, image := range copies {
			planes, err := image.Frame.EntitySpatialPlanes()
			if err != nil {
				return nil, err
			}
			entries, err := owner.SelectFiltered(planes, func(m presentation.EntitySpatialModel) (bool, error) { return caster(role, m) })
			if err != nil {
				return nil, err
			}
			row := &pass.Images[i]
			row.Slot, row.Camera = image.Slot, image.Frame
			for _, e := range entries {
				item, err := waterCasterIdentity(e.Model(), frame.Incarnation)
				if err != nil {
					return nil, err
				}
				row.Casters = append(row.Casters, item)
			}
			if err := capture(pass, i, entries); err != nil {
				return nil, fmt.Errorf("image %d slot %v: %w", i, row.Slot, err)
			}
		}
		return pass, nil
	}
	first, err := selectView(fxcontract.CaptureReflection, mirror)
	if err != nil {
		return fmt.Errorf("reflection selection: %w", err)
	}
	second, err := selectView(fxcontract.CaptureRefraction, below)
	if err != nil {
		return fmt.Errorf("refraction selection: %w", err)
	}
	pub.Reflection, pub.Refraction = first, second
	return nil
}

func waterCasterIdentity(m presentation.EntitySpatialModel, incarnation uint32) (presentation.WaterCaster, error) {
	switch v := m.(type) {
	case *unitSubRuntime:
		if v != nil && v.owner != nil && v.owner.incarnation == incarnation && !v.owner.retired && !v.owner.retiring &&
			v.ordinal >= 0 && v.ordinal < len(v.owner.subs) && v.owner.subs[v.ordinal] == v {
			return presentation.WaterCaster{Kind: presentation.WaterUnitSub, Serial: v.owner.serial, Generation: v.owner.generation, MemberOrdinal: v.ordinal}, nil
		}
	case *entityBinding:
		if v != nil && v.Kind == PlotParentEntity && !v.Removed && v.PlotBody != nil && v.PlotBody.Serial == v.Serial {
			return presentation.WaterCaster{Kind: presentation.WaterPlotParent, Serial: v.Serial, Generation: v.PlotBody.Generation}, nil
		}
	}
	return presentation.WaterCaster{}, fmt.Errorf("water candidate %T lost its physical identity", m)
}
