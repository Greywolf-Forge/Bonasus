//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"io/fs"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/terrain"
)

type WorldWaterOption struct {
	Assets   *assets.Catalog
	Quality  fxcontract.WaterQuality
	Fallback string
	Device   fxcontract.WaterCapabilities

	OnlyIfRendered bool
}

type worldWaterBinding struct {
	sdk        terrain.WaterMaterial
	plan       fxcontract.WaterPlan
	appearance terrain.WaterAppearance
	bonus      waterBonusProfile
}

func (o WorldWaterOption) material(sdk terrain.WaterMaterial, binding *worldWaterBinding) terrain.WaterMaterial {
	if o.Assets != nil {
		sdk.Technique = fxcontract.WaterDeclaration{Capability: fxcontract.WaterColonization, Version: fxcontract.WaterVersion, Fallback: o.Fallback}
		sdk.Quality = o.Quality
		if binding != nil {
			sdk.Plan, sdk.Appearance = binding.plan, binding.appearance
		}
	}
	return sdk
}

func (o WorldWaterOption) plan(s *terrain.Surface, sdk terrain.WaterMaterial) (fxcontract.WaterPlan, error) {
	if o.Assets != nil {
		var err error
		s, err = s.WithWater(o.material(sdk, nil))
		if err != nil {
			return fxcontract.WaterPlan{}, err
		}
	}
	return s.WaterTechnique(o.Device)
}

func (o WorldWaterOption) CanSelect(s *terrain.Surface) bool {
	if !o.OnlyIfRendered || o.Assets == nil || s == nil {
		return false
	}
	m, ok := s.WaterSource()
	if !ok {
		return false
	}
	plan, err := o.plan(s, m)
	return err == nil && plan.Capability == fxcontract.WaterColonization
}

func (h *services) resolveWaterBinding(plan fxcontract.WaterPlan, catalog *assets.Catalog) (*worldWaterBinding, error) {
	b := &worldWaterBinding{plan: plan}
	if plan.Capability == fxcontract.WaterBTS319 {
		return b, nil
	}
	var err error
	b.appearance, err = terrain.LoadWaterAppearance(catalog, "XML/Misc/CIV4WaterPlaneInfos.xml", 0)
	if err != nil {
		return nil, err
	}
	const art = "XML/Art/CIV4ArtDefines_Bonus.xml"
	b.bonus.active, err = loadWaterBonusArt(h.catalog, art, h.codePage)
	if err != nil {
		return nil, err
	}
	b.bonus.overlay, err = loadWaterBonusArt(catalog, art, h.codePage)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return b, nil
}

func (h *services) surfaceWithWater(surface *terrain.Surface, relief *terrain.Relief, minimap bool) (*terrain.Surface, error) {
	s, err := surface.WithRelief(relief)
	if err != nil || minimap {
		return s, err
	}
	return h.bindWater(s, h.plots.water, h.plots.waterOption)
}

func (h *services) bindWater(s *terrain.Surface, w *worldWater, option WorldWaterOption) (*terrain.Surface, error) {
	if w == nil && option.Assets == nil {
		return s, nil
	}
	sdk, ok := s.WaterSource()
	if !ok || w == nil {
		return nil, errors.New("required WORLD water has no material or landscape owner")
	}
	plan, err := option.plan(s, sdk)
	if err != nil {
		return nil, err
	}
	b := w.binding
	if b != nil && b.plan != plan {
		return nil, errors.New("water plan changed during a live landscape")
	}
	if b == nil {
		b, err = h.resolveWaterBinding(plan, option.Assets)
		if err != nil {
			return nil, err
		}
	}
	if option.Assets != nil {
		s, err = s.WithWater(option.material(sdk, b))
		if err != nil {
			return nil, err
		}
	}
	if w.binding == nil {
		if err := w.selectMaterial(plan, &b.appearance); err != nil {
			return nil, err
		}
		w.binding = b
	}
	b.sdk = sdk
	return s, nil
}

func SwitchWorldWater(p gamecore.Provider, surface *terrain.Surface, option WorldWaterOption) (*terrain.Surface, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if !h.plots.live || surface == nil {
		return nil, errors.New("water switch requires a live WORLD")
	}
	if relief, _ := surface.LightingSource(); relief == nil || relief != h.landscape {
		return nil, errors.New("water switch received a different landscape")
	}
	return h.switchWorldWater(surface, option)
}

func (h *services) switchWorldWater(surface *terrain.Surface, option WorldWaterOption) (*terrain.Surface, error) {
	w, current := h.plots.water, h.plots.waterOption
	if w == nil || w.binding == nil || surface == nil {
		return nil, errors.New("water switch requires a bound landscape")
	}
	if current.Assets != nil && !current.OnlyIfRendered {
		return nil, errors.New("profile cannot replace an explicit water selection")
	}
	if option != (WorldWaterOption{}) && (!option.OnlyIfRendered || option.Assets == nil) {
		return nil, errors.New("only profile water can change during play")
	}
	m, ok := surface.WaterSource()
	if !ok || m != current.material(w.binding.sdk, w.binding) {
		return nil, errors.New("water switch received a different WORLD material")
	}
	base, err := surface.WithWater(w.binding.sdk)
	if err != nil {
		return nil, err
	}

	next := *w
	next.binding, next.normal = nil, nil
	result, err := h.bindWater(base, &next, option)
	if err != nil {
		return nil, err
	}
	*w, h.plots.waterOption = next, option
	return result, nil
}
