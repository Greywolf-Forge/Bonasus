//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func currentLitParticleGlowSource(sh *nap.RestShape) error {
	if sh == nil || sh.Raster.Vertex == nil || sh.Raster.Vertex.Vertex != 2 || sh.Raster.Vertex.Light != 1 ||
		sh.Alpha == nil || sh.Alpha.Flags&1 == 0 || sh.Alpha.Flags&(1<<9) != 0 ||
		(sh.Alpha.Flags>>1)&15 != 6 || (sh.Alpha.Flags>>5)&15 != 7 ||
		sh.Texturing == nil || len(sh.Texturing.Textures) <= 4 || len(sh.TextureFiles) <= 4 || sh.TextureFiles[4] == "" {
		return &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle GLOW requires MCS2/LIGHT1 MIX with disabled alpha test and its actual GLOW reader"}}
	}
	for _, slot := range []int{0, 4} {
		d := sh.Texturing.Textures[slot]
		if !d.Enabled || d.SourceTexture < 0 || d.UVSet != 0 || d.Filter != 2 ||
			(d.Clamp != 0 && d.Clamp != 3) || d.HasTransform {
			return &refusedMaterial{nap.UnsupportedCurrent{Operation: "ordinary lit particle GLOW requires stationary physical BASE/GLOW UV0, Filter2 and Clamp0/3"}}
		}
	}
	return nil
}

func currentLitParticleGlowDeviceProfile(caps presentation.SourceDeviceCapabilities, lighting OrdinaryLightingState, samplers [4]CurrentSamplerSRGBState) error {
	if err := caps.Validate(); err != nil {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("ordinary lit particle GLOW source capabilities: %v", err)}
	}
	if !lighting.DeviceFogObserved || lighting.DeviceFogEnabled {
		return &nap.UnsupportedCurrent{Operation: "ordinary lit particle GLOW requires observed device fog off"}
	}
	for slot, state := range samplers {
		if !state.Observed || state.Value != 0 {
			return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("ordinary lit particle GLOW requires observed SRGBTEXTURE11=0 at source sampler%d", slot)}
		}
	}
	return nil
}

func (w *Window) admitCurrentLitParticleGlowDevice() error {
	caps, err := w.ObserveSourceDeviceCapabilities()
	if err != nil {
		return err
	}
	var samplers [4]CurrentSamplerSRGBState
	for slot := range samplers {
		samplers[slot], err = w.CurrentSamplerSRGB(uint32(slot))
		if err != nil {
			return err
		}
	}
	return currentLitParticleGlowDeviceProfile(caps, w.OrdinaryLightingState(), samplers)
}

func currentLitParticleGlowOutput(code string) (string, error) {
	const base = "uniform sampler2D albedo_tex:source_color,"
	const glow = "uniform sampler2D glow_tex:source_color,"
	const cascade = "ALBEDO=fog*v.rgb*current_primary0.rgb;"
	const add = "vec3 glow_rgb=texture(glow_tex,UV).rgb;ALBEDO=clamp(ALBEDO+glow_rgb,vec3(0.),vec3(1.));"
	if strings.Count(code, base) != 1 || strings.Count(code, "uniform sampler2D albedo_tex:") != 1 ||
		strings.Count(code, glow) != 1 || strings.Count(code, "uniform sampler2D glow_tex:") != 1 ||
		strings.Count(code, "source_color") != 2 || strings.Count(code, "texture(albedo_tex,") != 1 ||
		strings.Count(code, "texture(glow_tex,") != 1 || strings.Count(code, cascade+" "+add) != 1 ||
		strings.Count(code, "float alpha=v.a*current_primary0.a;") != 1 ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "ALPHA=alpha;") != 1 ||
		strings.Count(code, "ALPHA=") != 1 || strings.Count(code, "void fragment()") != 1 ||
		!strings.Contains(code, ",blend_mix;") || strings.Contains(code, "display_rgb(") ||
		strings.Contains(code, "discard") || strings.Contains(code, "current_split_fog") {
		return "", &nap.UnsupportedCurrent{Operation: "ordinary lit particle GLOW differs from its literal BASE/Type1/GLOW MIX chain"}
	}
	code = strings.Replace(code, base, "uniform sampler2D albedo_tex:", 1)
	code = strings.Replace(code, glow, "uniform sampler2D glow_tex:", 1)
	code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
	return strings.Replace(code, add, add+"ALBEDO=display_rgb(ALBEDO);", 1), nil
}
