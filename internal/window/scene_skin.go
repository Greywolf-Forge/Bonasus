//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (w *Window) sceneSkinTechnique(name string, request uint32) (*nap.CurrentShaderTechnique, error) {
	library, err := w.textures.catalog.EffectLibrary()
	if err != nil {
		return nil, err
	}
	pool, err := w.SharedGeometryResidency()
	if err != nil {
		return nil, err
	}
	return w.rendererIssuer.SceneSkinTechnique(library, name, request, pool.ValidateShaderTechnique)
}

func (p *currentUnitRawSkinProgram) sceneSkinVertex() (declarations, body string) {

	body = `
    vec3 unit_world = (MODEL_MATRIX * vec4(VERTEX,1.)).xyz;
    vec3 unit_model_normal = mat3(MODEL_MATRIX) * vec3(CUSTOM0.x,CUSTOM0.z,-CUSTOM0.y);
    vec3 unit_skin_normal = normalize(vec3(unit_model_normal.x,-unit_model_normal.z,unit_model_normal.y));
`
	if p.gloss {
		declarations = "varying vec2 unit_gloss_uv;\n"
		body += `
    vec3 source_world = vec3(unit_world.x,-unit_world.z,unit_world.y);
    vec3 unit_eye = INV_VIEW_MATRIX[3].xyz;
    vec3 unit_inverse_eye = vec3(unit_eye.x,-unit_eye.z,unit_eye.y);
` + unitSkinReflection
	}
	return declarations, body
}

var skinGlossMaps = [...]struct {
	slot    int
	uniform string
}{{3, "unit_gloss"}, {4, "unit_environment"}}

type sceneSkinSamplers [len(skinGlossMaps)]cachedTexture

func (w *Window) sceneSkinShader(model string, sh *nap.RestShape, part *spatialPart, t *nap.CurrentShaderTechnique) (string, sceneSkinSamplers, error) {
	var maps sceneSkinSamplers
	profile, err := currentUnitRawSkinTechnique(t)
	if err != nil {
		return "", maps, err
	}
	if !profile.ordinaryMapSkin() || profile.mech {
		return "", maps, errors.New("scene pose requires a qualified map Skin program")
	}
	if sh.Material == nil || !hasSpatialMap(sh, 0) || len(sh.TextureFiles) == 0 || sh.TextureFiles[0] == "" || len(sh.Normals) != len(sh.Positions) || len(sh.Data.UVSets) == 0 || len(sh.Data.UVSets[0]) != len(sh.Positions) {
		return "", maps, errors.New("named scene pose lacks material, BASE, NORMAL or TEXCOORD0")
	}
	base := sh.Texturing.Textures[0]
	if base.HasTransform && !profile.directBaseUV || base.UVSet != 0 {
		return "", maps, errors.New("named scene BASE requires the selected direct UV0 binding")
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", maps, err
	}
	mode, blend, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", maps, err
	}
	code := skinMaterialShader(profile.team, profile, raster, mode, blend, true)
	if profile.gloss {
		for i, input := range skinGlossMaps {
			if len(sh.Texturing.Textures) <= input.slot {
				return "", maps, fmt.Errorf("scene Skin lost descriptor %d", input.slot)
			}
			desc := sh.Texturing.Textures[input.slot]
			if !desc.Enabled {
				continue
			}
			if desc.HasTransform || desc.UVSet != 0 || len(sh.TextureFiles) <= input.slot || sh.TextureFiles[input.slot] == "" {
				return "", maps, fmt.Errorf("unbound scene Skin map %d", input.slot)
			}
			tex, err := w.loadModelTexture(model, sh.TextureFiles[input.slot])
			if err != nil {
				return "", maps, err
			}
			maps[i] = tex
			code = spatialMips(code, tex, 2, input.uniform, input.uniform, "repeat_enable")
		}
	}
	part.sceneStage = profile.family
	part.currentLight = &currentRigidLight{}
	part.normalSource = make([][3]float32, len(sh.Normals))
	for i, n := range sh.Normals {
		part.normalSource[i] = [3]float32{n.X, n.Y, n.Z}
	}
	return code, maps, nil
}

func (maps *sceneSkinSamplers) bind(w *Window, part *spatialPart) error {
	if maps[0].ref == nil && maps[1].ref == nil {
		return nil
	}
	active := true
	for i, input := range skinGlossMaps {
		if maps[i].ref == nil {
			active = false
			continue
		}
		if err := w.bindMainSampler(part, input.uniform, maps[i]); err != nil {
			return err
		}
	}
	s := scene{w: w}
	s.set(part.material, "set_shader_parameter", "unit_gloss_active", active)
	return s.err
}

func sceneStageTeam(f nap.CurrentSkinStageFamily) bool {
	return f == nap.CurrentSkinStageStandardTeam || f == nap.CurrentSkinStageGloss
}

func (c *textureCache) requireSkinGlossSamplers() error {
	for i := uint32(0); i < 3; i++ {
		if err := c.requireCurrentSamplerSRGB(i, 0); err != nil {
			return err
		}
	}
	return nil
}

func (c *textureCache) requireSceneSkinSamplers(f nap.CurrentSkinStageFamily) error {
	switch f {
	case nap.CurrentSkinStageGloss:
		return c.requireSkinGlossSamplers()
	case nap.CurrentSkinStageFOW:
		if err := c.requireCurrentSamplerSRGB(1, 0); err != nil {
			return err
		}
	case nap.CurrentSkinStageStandard, nap.CurrentSkinStageStandardTeam:
	default:
		return errors.New("scene pose has no qualified sampler profile")
	}
	return c.requireCurrentSamplerSRGB(0, 0)
}

func (w *Window) bindSceneSkinLight(f *spatialFigure, i int, light *nap.CurrentLightCapture) error {
	t := f.mesh.SceneSkin(i)
	if t == nil {
		return nil
	}
	family := f.parts[i].sceneStage
	if err := w.textures.requireSceneSkinSamplers(family); err != nil {
		return err
	}
	team := sceneStageTeam(family)
	var color [4]float32
	if team {
		var err error
		color, err = ordinaryTeamColor(t)
		if err != nil {
			return err
		}
	}
	return w.publishSkinMaterial(&f.parts[i], &f.mesh.Shapes[i], light, color, team, family)
}
