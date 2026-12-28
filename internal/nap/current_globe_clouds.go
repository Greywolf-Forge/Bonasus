// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type GlobeClouds struct {
	Light                              GlobeLight
	Surface                            *GlobeSurface `json:"-"`
	Sky, Shadow                        *CurrentSourceTextureObservation
	UV, FogUV                          NIFMatrix3Raw
	Width, Height, SkyHeight, LandBias float32
	SkyAlpha, LandAlpha                float32
}

func globeCloudTranslation(seconds float32, wrapX, wrapY bool) (NIFVec2, error) {
	if seconds < 0 || !globeFinite(seconds) {
		return NIFVec2{}, errors.New("invalid globe presentation time")
	}
	phase := float32(math.Mod(float64(seconds), 50)) / 50
	if wrapY && !wrapX {
		return NIFVec2{Y: 1 - phase}, nil
	}
	return NIFVec2{X: 1 - phase}, nil
}

func (g *CurrentGlobe) cloudMaps(part CurrentGlobeDrawPart, slot int) (*NIFTextureDescriptorRaw, *NIFTextureDescriptorRaw, error) {
	member, err := g.BorrowDrawAV(part)
	if err != nil {
		return nil, nil, err
	}
	if member.node == nil {
		return nil, nil, unsupportedCurrent("Globe lost cloud layer node %d", part)
	}
	ref, err := currentEntityAlphaLocalProperty(member.node, 8)
	if err != nil {
		return nil, nil, err
	}
	p, err := ref.Texturing()
	if err != nil {
		return nil, nil, err
	}
	if p == nil || len(p.Textures) <= slot || len(p.Textures) < 2 {
		return nil, nil, unsupportedCurrent("Globe layer %d lacks map %d or its fog", part, slot)
	}
	for _, at := range [...]int{slot, 1} {
		d := &p.Textures[at]
		if !d.Enabled || !d.HasTransform || d.UVSet != 0 || d.Clamp != 3 {
			return nil, nil, unsupportedCurrent("Globe layer %d has invalid texture map %d", part, at)
		}
		if err := d.checkCurrentTextureTransformPointer(); err != nil {
			return nil, nil, err
		}
	}
	return &p.Textures[slot], &p.Textures[1], nil
}

func (g *CurrentGlobe) ObserveClouds(seconds, skyAlpha, landAlpha float32) (*GlobeClouds, error) {
	if err := g.Ready(); err != nil {
		return nil, err
	}
	if err := g.layerMapCallBoundary(); err != nil {
		return nil, err
	}
	if !globeFinite(skyAlpha) || !globeFinite(landAlpha) {
		return nil, errors.New("invalid globe alpha")
	}
	if g.inputs.WrapY == nil || g.inputs.WrapX == nil {
		return nil, unsupportedCurrent("Globe cloud motion requires the active map")
	}
	y, err := g.inputs.WrapY()
	if err != nil {
		return nil, err
	}
	var x bool
	if y {
		x, err = g.inputs.WrapX()
		if err != nil {
			return nil, err
		}
	}
	shift, err := globeCloudTranslation(seconds, x, y)
	if err != nil {
		return nil, err
	}
	base, skyFog, err := g.cloudMaps(CurrentGlobeDrawClouds, 0)
	if err != nil {
		return nil, err
	}
	decal, landFog, err := g.cloudMaps(CurrentGlobeDrawLand, 6)
	if err != nil {
		return nil, err
	}
	base.Transform.setCurrentTextureOffset(shift)
	decal.Transform.setCurrentTextureOffset(shift)
	p := &g.parameters
	out := &GlobeClouds{Width: p.width, Height: p.height, SkyHeight: p.skyHeight, LandBias: p.bias, SkyAlpha: skyAlpha, LandAlpha: landAlpha}
	for _, pair := range [...]struct {
		source, fog *NIFTextureDescriptorRaw
		target      **CurrentSourceTextureObservation
	}{{base, skyFog, &out.Sky}, {decal, landFog, &out.Shadow}} {
		uv, e := pair.source.Transform.GetCurrentTextureMatrix()
		if e != nil {
			return nil, e
		}
		fog, e := pair.fog.Transform.GetCurrentTextureMatrix()
		if e != nil {
			return nil, e
		}
		if out.Sky != nil && (uv != out.UV || fog != out.FogUV) {
			return nil, unsupportedCurrent("Globe BASE and DECAL no longer share their UV transforms")
		}
		out.UV, out.FogUV = uv, fog
		value, ok, e := pair.source.ObserveCurrentSourceTexture()
		if e != nil {
			return nil, e
		}
		if !ok || value == nil {
			return nil, unsupportedCurrent("Globe cloud map needs a source texture")
		}
		*pair.target = value
	}
	return out, nil
}
