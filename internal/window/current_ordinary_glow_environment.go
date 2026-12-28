//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"strings"

	"bonasusx5/internal/nap"
)

type currentOrdinaryGlowEnvironment struct {
	effect  *nap.CurrentEffectObservation
	source  *nap.CurrentSourceTextureObservation
	texture cachedTexture
	sampler nap.NIFTextureEffect
	u, v    nap.NIFVec3
}

func currentOrdinaryGlowMIXSource(sh *nap.RestShape) error {
	return currentGlowMIXSource(sh, false)
}

func currentGlowMIXSource(sh *nap.RestShape, withoutEnvironment bool) error {
	return checkCurrentGlowPass(sh, withoutEnvironment, false, nil)
}

func checkCurrentGlowPass(sh *nap.RestShape, withoutEnvironment, allowAlphaAdd bool, prepared *spatialPart) error {
	if _, err := currentGlowSource(sh, withoutEnvironment); err != nil {
		return err
	}
	if sh.Specular == nil || !withoutEnvironment && sh.Specular.Flags&1 != 0 {
		return unboundCurrentOrdinaryGlow("rigid pass requires its observed source/default specular program")
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return err
	}
	if mode != "blend_mix" && !(allowAlphaAdd && spatialWeightedOutput(sh)) {
		return unboundCurrentOrdinaryGlow("rigid folded ENV/GLOW requires its first opaque/MIX pass")
	}
	if sh.Texturing.Textures[0].HasTransform && (prepared == nil || prepared.observedBaseSampler() == nil) {
		return unboundCurrentOrdinaryGlow("folded/Forward GLOW BASE transform requires its owning getter")
	}
	return nil
}

func prepareCurrentOrdinaryGlowEnvironment(pool *GeometryResidency, effect *nap.CurrentEffectObservation) (*currentOrdinaryGlowEnvironment, error) {
	if effect == nil {
		return nil, nil
	}
	if effect.Kind() != nap.DynamicTextureEffect {
		return nil, unboundCurrentOrdinaryGlow("ENV has no actual TextureEffect observation")
	}
	if err := effect.Provenance().Admit(); err != nil {
		return nil, err
	}
	state, err := effect.TextureEffect()
	if err != nil {
		return nil, err
	}
	source, err := currentReachedTextureSource(state)
	if err != nil || source == nil {
		return nil, err
	}
	if pool == nil {
		return nil, errors.New("folded ENV has no existing physical texture pool")
	}
	format, err := pool.CurrentSourceTextureFormat(source)
	if err != nil {
		return nil, err
	}
	if format == 0x16 {
		return nil, nil
	}
	sampler := state.Value
	if sampler.Type != 2 || sampler.Generation != 2 || sampler.Clip ||
		sampler.Projection != ([9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}) ||
		sampler.Translation != (nap.NIFVec3{}) || sampler.Filter != 2 ||
		(sampler.Clamp != 0 && sampler.Clamp != 3) {
		return nil, unboundCurrentOrdinaryGlow("folded ENV requires its actual Type2/Generation2 Filter2 Clamp0-or-3 reflection")
	}
	u, v, err := currentEnvironmentReflectionAxes(effect)
	if err != nil {
		return nil, err
	}
	texture, err := currentOrdinaryEnvironmentTexture(pool, source)
	if err != nil {
		return nil, err
	}
	return &currentOrdinaryGlowEnvironment{effect: effect, source: source, texture: texture, sampler: sampler, u: u, v: v}, nil
}

func currentOrdinaryGlowEnvironmentCode(code string, environment *currentOrdinaryGlowEnvironment) (string, error) {
	return currentFoldedEnvironmentCode(code, environment, true)
}

func currentFoldedEnvironmentCode(code string, environment *currentOrdinaryGlowEnvironment, withGlow bool) (string, error) {
	if environment == nil || environment.effect == nil || environment.source == nil || environment.texture.ref == nil {
		return "", errors.New("folded ENV code lacks its admitted physical operands")
	}
	const vertex = "void vertex(){current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);"
	const glow = "vec3 glow_rgb=texture(glow_tex,UV).rgb;ALBEDO=clamp(ALBEDO+glow_rgb,vec3(0.),vec3(1.));"
	const add = "ALBEDO=clamp(ALBEDO+texture(environment_tex,environment_uv).rgb,vec3(0.),vec3(1.));"
	before, stages := "ALBEDO=display_rgb(ALBEDO);", 0
	if withGlow {
		before, stages = glow, 1
	}
	if strings.Count(code, vertex) != 1 || strings.Count(code, glow) != stages ||
		strings.Count(code, "ALBEDO=fog*v.rgb*current_primary0.rgb;") != 1 ||
		!strings.Contains(code, ",blend_mix;") || strings.Contains(code, "environment_tex") ||
		strings.Contains(code, "environment_uv") || strings.Count(code, "ALBEDO=display_rgb(ALBEDO);") != 1 ||
		(strings.Contains(code, "ALPHA=") && (strings.Count(code, "ALPHA=") != 1 || !strings.Contains(code, "ALPHA=alpha;"))) ||
		strings.Count(code, "ALBEDO=") != 2+stages {
		return "", unboundCurrentOrdinaryGlow("folded ENV changed the first-pass MIX output")
	}
	filter, err := spatialFilter(environment.sampler.Filter)
	if err != nil {
		return "", err
	}
	declaration := "uniform sampler2D environment_tex:" + filter + "," + spatialSamplerWrap(environment.sampler.Clamp) + ";\n"
	code = strings.Replace(code, vertex,
		currentEnvironmentVertexDeclarations+declaration+vertex+"\n"+currentEnvironmentReflectionVertex, 1)
	code = strings.Replace(code, before, add+before, 1)
	return spatialMips(code, environment.texture, int(environment.sampler.Filter),
		"environment_tex", "environment", spatialSamplerWrap(environment.sampler.Clamp)), nil
}

func (w *Window) publishCurrentOrdinaryGlowEnvironment(part *spatialPart, environment *currentOrdinaryGlowEnvironment) error {
	if part == nil || part.material == nil || environment == nil || environment.effect == nil {
		return errors.New("folded ENV publication has no live material/observation")
	}
	if err := environment.effect.Provenance().Admit(); err != nil {
		return err
	}
	if err := bindSpatialMaterialTexture(part, part.material, "environment_tex", "environment", environment.texture); err != nil {
		return err
	}
	s := scene{w: w}
	s.set(part.material, "set_shader_parameter", "environment_u", vec3{environment.u.X, environment.u.Y, environment.u.Z})
	s.set(part.material, "set_shader_parameter", "environment_v", vec3{environment.v.X, environment.v.Y, environment.v.Z})
	return s.err
}
