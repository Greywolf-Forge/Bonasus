//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"image"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func (h *services) currentFogEffect() (*FogEffect, error) {
	if h.plots.fogEffect == nil {
		return nil, errors.New("reached missing physical FoW manager")
	}
	return h.plots.fogEffect, nil
}

func (h *services) currentFogSourceTexture() (nap.CurrentSourceTextureReference, error) {
	fog, err := h.currentFogEffect()
	if err != nil {
		return nap.CurrentSourceTextureReference{}, err
	}
	return fog.SourceTexture()
}

func (h *services) initCurrentFog(p gamecore.Provider) error {
	owner, err := postMenuOwner(p)
	if err != nil {
		return err
	}
	if owner != h || !h.render.live || h.graphicsAssets == nil || h.plots.fog == nil {
		return errors.New("FoW bootstrap requires its live graphics, assets and actual map geometry")
	}
	if h.plots.fogEffect != nil {
		return errors.Join(errors.New("FoW construction already attempted in this landscape lifetime"), h.plots.fogEffect.failure)
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return &nap.UnsupportedCurrent{Operation: "FoW bootstrap has no retained actual Landscape grid"}
	}
	geometry, err := currentFogGeometry(relief, h.plots.fog.Size())
	if err != nil {
		return err
	}
	process, err := h.graphicsAssets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	h.plots.fogEffect, err = NewFogEffect(h.graphicsAssets, process, geometry)
	return err
}

func currentFogGeometry(relief *terrain.Relief, mapSize image.Point) (FogEffectGeometry, error) {
	if relief == nil || mapSize.X <= 0 || mapSize.Y <= 0 || relief.PlotGrid() != mapSize {
		return FogEffectGeometry{}, errors.New("FoW geometry requires the same actual map and Landscape")
	}
	width, height := relief.Dimensions()
	return FogGeometry(mapSize, width, height, relief.PlotSize())
}

func (h *services) publishCurrentFog(view *presentation.Visibility) (*nap.CurrentEffectObservation, error) {
	fog, err := h.currentFogEffect()
	if err != nil {
		return nil, err
	}
	live := h.unitFrame.initialized && h.unitFrame.incarnation == h.render.epoch && h.unitFrame.ordinal != 0
	if err := fog.targetVisibility(view, live && !h.worldBuilder); err != nil {
		return nil, err
	}
	return fog.Prepare(h.graphicsAssets)
}

func (h *services) advanceFrameFog(publication *presentation.UnitFramePublication) error {
	effect, err := h.advanceCurrentFog(publication.Frame.Delta)
	if err != nil {
		return &unitFrameTimeFailure{cause: err}
	}
	publication.FogEffect = effect
	return nil
}

func (h *services) advanceCurrentFog(delta float32) (*nap.CurrentEffectObservation, error) {
	fog := h.plots.fogEffect
	if fog == nil {
		return nil, nil
	}
	raster, err := fog.transition.Advance(delta)
	if err != nil || raster == nil {
		return nil, err
	}
	if err = fog.writeVisibility(raster); err != nil {
		return nil, err
	}
	return fog.Prepare(h.graphicsAssets)
}

func (h *services) retireCurrentFog(p gamecore.Provider) error {
	if h == nil || h.plots.fogEffect == nil {
		return nil
	}
	if err := h.plots.fogEffect.Release(); err != nil {
		return err
	}
	h.plots.fogEffect = nil
	return nil
}
