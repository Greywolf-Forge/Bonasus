//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

type currentEnvironmentGlow struct {
	source      *nap.CurrentSourceTextureObservation
	texture     cachedTexture
	tail        sourceDisplayEnvironmentEmission
	material    nodeRef
	baseMapping spatialUV
}

func currentSkinGlowReader(sh *nap.RestShape) bool {
	return sh != nil && sh.Bones > 0 && hasSpatialMap(sh, 3) && hasSpatialGlow(sh)
}

func currentEnvironmentGlowMap(sh *nap.RestShape) (nap.NIFTextureDescriptorRaw, error) {
	if !currentSkinGlowReader(sh) {
		return nap.NIFTextureDescriptorRaw{}, unboundCurrentEnvironment("GLOW requires active GLOSS and Map4")
	}
	d := sh.Texturing.Textures[4]
	if d.UVSet != 0 || d.HasTransform || !currentEnvironmentMapSampler(d) {
		return d, unboundCurrentEnvironment("GLOW requires a static UV0 sampler")
	}
	return d, nil
}

func (p *currentEnvironmentPass) prepareGlow(pool *GeometryResidency, sh *nap.RestShape) error {
	if p == nil || p.sourceOmitted || p.uvStreams != currentEnvironmentSkinUV0 || p.glossTexture.ref == nil || p.sourceDisplay.code == "" || p.sourceDisplay.code != p.code || p.sourceDisplay.clipped || p.sourceDisplay.target != p.sourceDisplayTarget {
		return unboundCurrentEnvironment("GLOW requires the active physical CPU Skin ENV/GLOSS pass")
	}
	desc, err := currentEnvironmentGlowMap(sh)
	if err != nil {
		return err
	}
	source, known, err := desc.ObserveCurrentSourceTexture()
	if err != nil {
		return err
	}
	if !known || source == nil {
		return unboundCurrentEnvironment("GLOW lost its physical Map4")
	}
	texture, err := currentOrdinaryEnvironmentTexture(pool, source)
	if err != nil {
		return err
	}
	g := &currentEnvironmentGlow{source: source, texture: texture}
	main, tail, err := currentEnvironmentGlowPrograms(p.code, sh, p.base, p.baseTexture, desc, texture)
	if err != nil {
		return err
	}
	p.code, p.sourceDisplay.code = main, main
	if tail != "" {
		g.tail = p.sourceDisplay
		g.tail.glowOnly = true
		g.tail.code = tail
	}
	p.glow = g
	return nil
}

func currentEnvironmentGlowPrograms(code string, sh *nap.RestShape, base nap.NIFTextureDescriptorRaw, baseTexture cachedTexture, desc nap.NIFTextureDescriptorRaw, texture cachedTexture) (string, string, error) {
	if sh == nil || sh.Alpha == nil {
		return "", "", unboundCurrentEnvironment("GLOW lacks the reached Alpha state")
	}
	filter, err := spatialFilter(desc.Filter)
	if err != nil {
		return "", "", err
	}
	wrap := spatialSamplerWrap(desc.Clamp)
	reader := fmt.Sprintf("uniform sampler2D glow_tex:%s,%s;\n", filter, wrap)
	apply := func(s string) string { return spatialMips(s, texture, int(desc.Filter), "glow_tex", "glow", wrap) }
	if currentOpaqueAlpha(sh.Alpha) {

		const end = ";ALBEDO=display_rgb(ALBEDO);ALPHA=0.;"
		const header = "uniform sampler2D gloss_tex:"
		if strings.Count(code, header) != 1 || strings.Count(code, end) != 1 || strings.Contains(code, "glow_tex") {
			return "", "", unboundCurrentEnvironment("GLOW lost the opaque ENV/GLOSS stage")
		}
		code = strings.Replace(code, header, reader+header, 1)
		code = apply(strings.Replace(code, end, "+texture(glow_tex,UV).rgb"+end, 1))
		return code, "", checkEnvironmentOutput(code, *sh.Alpha, true)
	}
	alpha, err := sourceDisplayEnvironmentAlpha(sh.Alpha)
	if err != nil {
		return "", "", err
	}
	if currentTestOnlyAlpha(&alpha) {
		return "", "", unboundCurrentEnvironment("GLOW with a test-only ENV needs the active alpha stage order")
	}
	alpha.Flags &^= 15 << 5
	mode, output, err := spatialBlend(&alpha)
	if err != nil {
		return "", "", err
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", "", err
	}
	filter, err = spatialFilter(base.Filter)
	if err != nil {
		return "", "", err
	}
	uv, program, err := spatialReaderUV(currentUVDescriptor(base), "albedo_tex", "environment_base", "UV")
	if err != nil {
		return "", "", err
	}
	tail := "shader_type spatial;render_mode unshaded," + raster + "," + mode + ";uniform float opacity=1.0;\n" + reader
	tail += "uniform sampler2D albedo_tex:" + filter + "," + spatialSamplerWrap(base.Clamp) + ";\n"
	tail += program + blendProgram(mode) + currentVertexLighting + "void vertex(){current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);}\n"
	tail += "void fragment(){float alpha=texture(albedo_tex," + uv + ").a*current_primary0.a;" + spatialAlphaCut(sh.Alpha) + "ALBEDO=texture(glow_tex,UV).rgb;" + output + "}"
	tail = apply(spatialMips(tail, baseTexture, int(base.Filter), "albedo_tex", "albedo", spatialSamplerWrap(base.Clamp)))
	return code, tail, checkEnvironmentPassOutput(tail, *sh.Alpha, false, true)
}

func (p *currentEnvironmentPass) sameGlowProgram(other *currentEnvironmentPass) bool {
	if p.glow == nil || other.glow == nil {
		return p.glow == other.glow
	}
	return p.glow.tail == other.glow.tail
}

func (p *currentEnvironmentPass) sameGlowSource(other *currentEnvironmentPass) bool {
	if p.glow == nil || other.glow == nil {
		return p.glow == other.glow
	}
	return p.glow.source.SameSource(other.glow.source) && p.glow.texture.ref == other.glow.texture.ref
}

func (p *currentEnvironmentPass) bindGlow(part *spatialPart, material nodeRef) error {
	g := p.glow
	if g == nil {
		return nil
	}
	if g.tail.code != "" {
		material = part.currentEnvironment.glow.material
		if material == nil {
			return unboundCurrentEnvironment("GLOW lost its additive material")
		}
		if err := bindSpatialMaterialTexture(part, material, "albedo_tex", "albedo", p.baseTexture); err != nil {
			return err
		}
	}
	return bindSpatialMaterialTexture(part, material, "glow_tex", "glow", g.texture)
}
