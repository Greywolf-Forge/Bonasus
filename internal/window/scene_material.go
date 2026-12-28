//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
)

func (w *Window) sceneShaderView(sh *nap.RestShape) (*nap.RestShape, error) {
	if sh.Shader == "" {
		return sh, nil
	}
	library, err := w.textures.catalog.EffectLibrary()
	if err != nil {
		return nil, err
	}
	registered, err := w.rendererIssuer.HasShaderGroup(library, sh.Shader)
	if err != nil || registered {
		return sh, err
	}
	view := *sh
	view.Shader = ""
	return &view, nil
}

type sceneStage struct {
	slot            int
	sampler, reader string
}

const (
	sceneDetailIndex = iota
	sceneGlowIndex
	sceneDecalIndex
	sceneLayerCount
)

var sceneStages = [sceneLayerCount]sceneStage{
	{2, "detail_tex", "scene_detail"},
	{4, "glow_tex", "scene_glow"},
	{6, "decal_tex", "scene_decal"},
}

func (stage sceneStage) present(sh *nap.RestShape) bool {
	if stage.slot == 6 && len(sh.TextureFiles) > 0 && strings.EqualFold(path.Base(strings.ReplaceAll(sh.TextureFiles[0], "\\", "/")), "teamcolor.bmp") {
		return false
	}
	return hasSpatialMap(sh, stage.slot) || len(sh.TextureFiles) > stage.slot && sh.TextureFiles[stage.slot] != ""
}

func sceneBaseView(sh *nap.RestShape) (*nap.RestShape, error) {
	var view *nap.RestShape
	for _, stage := range sceneStages {
		if !stage.present(sh) {
			continue
		}
		if !hasSpatialMap(sh, 0) || !hasSpatialMap(sh, stage.slot) || len(sh.TextureFiles) <= stage.slot || sh.TextureFiles[stage.slot] == "" || sh.Texturing.ApplyMode != 2 {
			return nil, fmt.Errorf("scene stage %d needs its source and MODULATE base", stage.slot)
		}
		if view == nil {
			clone := *sh
			clone.TextureFiles = slices.Clone(sh.TextureFiles)
			view = &clone
		}
		view.TextureFiles[stage.slot] = ""
	}
	if view != nil {
		return view, nil
	}
	return sh, nil
}

func sceneDecal(sh *nap.RestShape) bool { return sceneStages[sceneDecalIndex].present(sh) }

func sceneLayerCoordinate(sh *nap.RestShape, base, slot int) (string, error) {
	if !hasSpatialMap(sh, base) || !hasSpatialMap(sh, slot) {
		return "", fmt.Errorf("scene stage %d lacks a coordinate descriptor", slot)
	}
	set := sh.Texturing.Textures[slot].UVSet
	if set == sh.Texturing.Textures[base].UVSet {
		return "UV", nil
	}
	n := len(sh.Positions)
	if n == 0 {
		n = len(sh.Data.Vertices)
	}
	if int(set) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[set]) != n {
		return "", fmt.Errorf("scene stage %d has no complete UV set %d for %d vertices", slot, set, n)
	}
	return "UV2", nil
}

func (p *spatialPart) bindSceneLayerUV(sh *nap.RestShape, base, slot int) (string, error) {
	coordinate, err := sceneLayerCoordinate(sh, base, slot)
	if err != nil || coordinate == "UV" {
		return coordinate, err
	}
	set := sh.Texturing.Textures[slot].UVSet
	if p.auxLighting || p.auxUV != nil && p.auxUVSet == nil || p.auxUVSet != nil && *p.auxUVSet != set {
		return "", fmt.Errorf("scene stage %d needs an additional vertex stream for UV set %d", slot, set)
	}
	if p.auxUVSet == nil {
		p.auxUVSet = &set
		p.auxUV = make([][2]float32, len(sh.Data.UVSets[set]))
	}
	return coordinate, p.publishSceneUV(sh)
}

func (p *spatialPart) publishSceneUV(sh *nap.RestShape) error {
	if p.auxUVSet == nil {
		return nil
	}
	set := *p.auxUVSet
	if int(set) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[set]) != len(p.auxUV) {
		return fmt.Errorf("scene UV set %d changed size", set)
	}
	for i, uv := range sh.Data.UVSets[set] {
		if !currentTextureFinite(float64(uv.X)) || !currentTextureFinite(float64(uv.Y)) {
			return fmt.Errorf("scene UV set %d has nonfinite coordinates at %d", set, i)
		}
		p.auxUV[i] = [2]float32{uv.X, uv.Y}
	}
	return nil
}

func (stage sceneStage) sample(sh *nap.RestShape) (sample, declaration string, err error) {
	coordinate, err := sceneLayerCoordinate(sh, 0, stage.slot)
	if err != nil {
		return "", "", err
	}
	d := sh.Texturing.Textures[stage.slot]
	filter, err := spatialFilter(d.Filter)
	if err != nil {
		return "", "", err
	}
	uv, decl, err := spatialReaderUV(d, stage.sampler, stage.reader, coordinate)
	if err != nil {
		return "", "", err
	}
	decl = "uniform sampler2D " + stage.sampler + ":source_color," + filter + "," + spatialSamplerWrap(d.Clamp) + ";" + decl
	return "texture(" + stage.sampler + "," + uv + ")", decl, nil
}

func sceneGlowShader(code string, sh *nap.RestShape) (string, string, error) {
	if !hasSpatialGlow(sh) {
		return code, "", nil
	}
	sample, decl, err := sceneStages[sceneGlowIndex].sample(sh)
	if err != nil {
		return "", "", err
	}
	_, out, err := spatialBlend(sh.Alpha)
	if err != nil {
		return "", "", err
	}
	body, ok := strings.CutSuffix(code, out+"}")
	if !ok || !strings.Contains(body, "ALBEDO=") {
		return "", "", errors.New("scene GLOW missing its material output")
	}
	addition := "vec3 glow_rgb=" + sample + ".rgb;ALBEDO=clamp(ALBEDO+glow_rgb,vec3(0.),vec3(1.));"
	return strings.Replace(body, "void fragment()", decl+"void fragment()", 1) + addition + out + "}", addition, nil
}

func sceneDecalShader(code string, sh *nap.RestShape, opacity string) (string, error) {
	sample, decl, err := sceneStages[sceneDecalIndex].sample(sh)
	if err != nil {
		return "", err
	}
	start := "float alpha=v.a*" + opacity + ";"
	if !strings.Contains(code, start) {
		return "", errors.New("missing scene primary coverage")
	}
	code = strings.Replace(code, "void fragment()", decl+"void fragment()", 1)
	top, err := composeSceneDecal(sh.Alpha, sample, opacity)
	if err != nil {
		return "", err
	}
	return strings.Replace(code, start, start+top, 1), nil
}

func composeSceneDecal(a *nap.NIFAlphaPropertyRaw, sample, opacity string) (string, error) {
	top := "{vec4 top=" + sample + ";float upper=top.a*" + opacity + ";"
	switch {
	case a == nil || a.Flags&0x201 == 0:
		return top + "v.rgb=mix(v.rgb,top.rgb,upper);}", nil
	case a.Flags&0x3ff == 0xed || a.Flags&0x1fff == 0x12ed:
		top += "float lower=alpha;"
		if a.Flags&0x200 != 0 {
			threshold := shaderFloat(float32(a.Threshold) / 255)
			top += "if(lower<=" + threshold + "){lower=0.;} if(upper<=" + threshold + "){upper=0.;} "
		}
		return top + "lower*=1.-upper;alpha=lower+upper;v.rgb=(v.rgb*lower+top.rgb*upper)/max(alpha,1e-8);}", nil
	default:
		return "", fmt.Errorf("unbound scene DECAL blend %04x", a.Flags)
	}
}

func sceneDetailShader(code string, sh *nap.RestShape) (string, error) {
	stage := sceneStages[sceneDetailIndex]
	if !stage.present(sh) {
		return code, nil
	}
	sample, decl, err := stage.sample(sh)
	if err != nil {
		return "", err
	}
	begin, tail, ok := strings.Cut(code, "ALBEDO=")
	if !ok {
		return "", errors.New("scene DETAIL missing primary output")
	}
	expr, rest, ok := strings.Cut(tail, ";")
	prefix, factor, found := strings.Cut(expr, "v.rgb*")
	if !ok || !found || factor == "" || prefix != "" && prefix != "fog*" {
		return "", errors.New("scene DETAIL requires a modulated BASE")
	}
	if !strings.Contains(code, "uniform sampler2D albedo_tex:source_color,") {
		decl = strings.Replace(decl, ":source_color,", ":", 1)
	}
	before := "float alpha=v.a*"
	if sceneDecal(sh) {
		before = "vec4 top="
		const upper = ";float upper=top.a*"
		if strings.Count(begin, upper) != 1 {
			return "", errors.New("scene DETAIL missing DECAL coverage")
		}
		begin = strings.Replace(begin, upper, ";top.rgb*=scene_primary"+upper, 1)
	}
	if strings.Count(begin, before) != 1 {
		return "", errors.New("scene DETAIL missing lower pass")
	}
	effect := "vec3 scene_primary=" + factor + ";v.rgb=clamp(2.*v.rgb*scene_primary*" + sample + ".rgb,vec3(0.),vec3(1.));"
	begin = strings.Replace(begin, "void fragment()", decl+"void fragment()", 1)
	return strings.Replace(begin, before, effect+before, 1) + "ALBEDO=" + prefix + "v.rgb;" + rest, nil
}

func sceneMaterialLayers(code string, sh *nap.RestShape, opacity string) (string, error) {
	code, _, err := sceneGlowShader(code, sh)
	if err == nil && sceneDecal(sh) {
		code, err = sceneDecalShader(code, sh, opacity)
	}
	if err != nil {
		return "", err
	}
	return sceneDetailShader(code, sh)
}

func sceneMaterialShader(sh *nap.RestShape, cull string) (string, int, error) {
	if sh.Texturing == nil && len(sh.TextureFiles) == 0 && sh.Shader == "" {
		return spatialSurfaceShaderReader(sh, [3]float32{}, cull, spatialMaterial, false, -1, false)
	}
	view, err := sceneBaseView(sh)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := spatialSurfaceShader(view, [3]float32{}, cull, spatialMaterial, false)
	if err == nil {
		code, err = sceneMaterialLayers(code, sh, "opacity")
	}
	return code, slot, err
}

type sceneLayers [sceneLayerCount]cachedTexture

type sceneLayerUV struct {
	part, index int
	rows        spatialUV
}

func (layers *sceneLayers) addReaders(dst []sceneLayerUV, part int) []sceneLayerUV {
	for i := range layers {
		if layers[i].ref != nil {
			dst = append(dst, sceneLayerUV{part: part, index: i})
		}
	}
	return dst
}

func (r *sceneLayerUV) update(s *scene, part *spatialPart, sh *nap.RestShape) error {
	stage := sceneStages[r.index]
	if !hasSpatialMap(sh, stage.slot) {
		return fmt.Errorf("animated scene lost map %d", stage.slot)
	}
	d := sh.Texturing.Textures[stage.slot]
	if !d.HasTransform && !r.rows.initialized {
		return nil
	}
	return updateSpatialReaderUV(s, part.material, &r.rows, d, stage.reader)
}

func (layers *sceneLayers) appendTextures(dst []SceneTexture) []SceneTexture {
	for i := range layers {
		if layers[i].ref != nil {
			dst = append(dst, layers[i].info)
		}
	}
	return dst
}

func (w *Window) loadSceneLayers(model string, sh *nap.RestShape, part *spatialPart, code string) (string, sceneLayers, error) {
	var layers sceneLayers
	for i, stage := range sceneStages {
		if !stage.present(sh) {
			continue
		}
		if !hasSpatialMap(sh, stage.slot) || len(sh.TextureFiles) <= stage.slot || sh.TextureFiles[stage.slot] == "" || !strings.Contains(code, "uniform sampler2D "+stage.sampler+":") {
			return "", layers, fmt.Errorf("scene stage %d has no matching sampler or source", stage.slot)
		}
		if _, err := part.bindSceneLayerUV(sh, 0, stage.slot); err != nil {
			return "", layers, err
		}
		tex, err := w.loadModelTexture(model, sh.TextureFiles[stage.slot])
		if err != nil {
			return "", layers, err
		}
		layers[i] = tex
		desc := sh.Texturing.Textures[stage.slot]
		code = spatialMips(code, tex, int(desc.Filter), stage.sampler, stage.sampler, spatialSamplerWrap(desc.Clamp))
	}
	return code, layers, nil
}

func (layers *sceneLayers) bind(w *Window, part *spatialPart, sh *nap.RestShape) error {
	s := scene{w: w}
	for i, stage := range sceneStages {
		if layers[i].ref == nil {
			continue
		}
		if err := bindSpatialTexture(part, stage.sampler, layers[i]); err != nil {
			return err
		}
		if t := sh.Texturing.Textures[stage.slot]; t.HasTransform {
			var state spatialUV
			if err := updateSpatialReaderUV(&s, part.material, &state, t, stage.reader); err != nil {
				return err
			}
		}
	}
	return s.err
}
