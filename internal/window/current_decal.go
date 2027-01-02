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

type currentDecalPass struct {
	source        *nap.CurrentSourceTextureObservation
	slot          int
	descriptor    nap.NIFTextureDescriptorRaw
	name          string
	texture       cachedTexture
	material      nodeRef
	code          string
	mapping       spatialUV
	enabled       bool
	sourceDisplay sourceDisplayType1MultiplyEmission
	multiply      bool
}

type currentDecalChain struct {
	secondary   bool
	diffuseBase bool
	links       currentDecalLinks
	skin        *currentOrdinarySkinSlot
	baseSource  *nap.CurrentSourceTextureObservation
	baseTexture cachedTexture
	base        nap.NIFTextureDescriptorRaw
	baseName    string
	passes      []currentDecalPass
	fog         currentDecalPass
	published   bool
	issue       string
}

func (c *currentDecalChain) typed() bool {
	return c != nil && (c.diffuseBase || c.baseSource != nil)
}

func (c *currentDecalChain) baseSlot() int {
	if c.diffuseBase {
		return -1
	}
	return 0
}

func unboundCurrentDecal(reason string) error {
	return &refusedMaterial{nap.UnsupportedCurrent{Operation: "CURRENT ordinary DECAL: " + reason}}
}

func currentDecalBase(sh *nap.RestShape, part *spatialPart) (*nap.RestShape, error) {
	if sh.Texturing == nil || len(sh.TextureFiles) <= 6 {
		return sh, nil
	}
	baseName := strings.ReplaceAll(sh.TextureFiles[0], "\\", "/")
	if strings.EqualFold(path.Base(baseName), "teamcolor.bmp") {
		return sh, nil
	}
	chain := part.currentDecals
	var slots []int
	if chain == nil {

		for i := 6; i < len(sh.TextureFiles); i++ {
			if sh.TextureFiles[i] == "" {
				continue
			}
			if i >= len(sh.Texturing.Textures) {
				return nil, errors.New("ordinary DECAL texture has no descriptor")
			}
			if sh.Texturing.Textures[i].Enabled {
				slots = append(slots, i)
			}
		}
		if len(slots) == 0 {
			return sh, nil
		}
	}
	if sh.Texturing.ApplyMode != 2 || baseName == "" || len(sh.Texturing.Textures) == 0 || !sh.Texturing.Textures[0].Enabled {
		return nil, unboundCurrentDecal("requires the authored MODULATE BASE reader")
	}
	for i := 1; i < min(6, len(sh.TextureFiles)); i++ {

		if i == 3 {
			continue
		}
		if sh.TextureFiles[i] != "" {
			return nil, unboundCurrentDecal(fmt.Sprintf("additional stage %d needs its physical program", i))
		}
	}
	if chain == nil {
		chain = &currentDecalChain{base: sh.Texturing.Textures[0], baseName: sh.TextureFiles[0]}
		for _, slot := range slots {
			chain.passes = append(chain.passes, currentDecalPass{slot: slot, descriptor: sh.Texturing.Textures[slot], name: sh.TextureFiles[slot]})
		}
	}
	base := *sh
	base.TextureFiles = slices.Clone(sh.TextureFiles)
	for i := 6; i < len(base.TextureFiles); i++ {
		base.TextureFiles[i] = ""
	}
	part.currentDecals = chain
	return &base, nil
}

func currentDecalShader(sh *nap.RestShape, pass *currentDecalPass, coordinate string) (string, error) {
	code, err := currentDecalShaderProgram(sh, pass, coordinate)
	if err != nil {
		return "", err
	}
	return mipShader(code, pass.texture, int(pass.descriptor.Filter)), nil
}

func currentDecalShaderProgram(sh *nap.RestShape, pass *currentDecalPass, coordinate string) (string, error) {
	return (*shaderTextCache)(nil).currentDecalShaderProgram(sh, pass, coordinate)
}

func (cache *shaderTextCache) currentDecalShaderProgram(sh *nap.RestShape, pass *currentDecalPass, coordinate string) (string, error) {
	return cache.decalSamplerProgram(sh, pass, coordinate, nil)
}

func (cache *shaderTextCache) decalSamplerProgram(sh *nap.RestShape, pass *currentDecalPass, coordinate string, sampler *CurrentOrdinarySampler) (string, error) {
	view := *sh
	texturing := *sh.Texturing
	texturing.Textures = []nap.NIFTextureDescriptorRaw{pass.descriptor}
	view.Texturing, view.TextureFiles = &texturing, []string{pass.name}
	var alpha nap.NIFAlphaPropertyRaw
	if sh.Alpha != nil {
		alpha = *sh.Alpha
	}
	alpha.Flags = (alpha.Flags &^ (uint16(15<<1) | uint16(15<<5))) | 1 | 6<<1 | 7<<5
	view.Alpha = &alpha
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}
	var code string
	if pass.source != nil {

		code, _, err = spatialSurfaceShaderReaderSamplerInputs(&view, [3]float32{}, raster, spatialCurrentPrimary, false, 0, false, len(view.Data.UVSets), false, sampler)
	} else {
		if sampler != nil {
			return "", unboundCurrentDecal("DECAL sampler has no physical texture")
		}
		code, _, err = spatialShader(&view, [3]float32{}, raster, spatialCurrentPrimary)
	}
	if err != nil {
		return "", err
	}
	key := shaderTextKey{stage: decalText, source: code, coordinate: coordinate}
	return cache.emit(key, func() (string, error) {
		code := strings.ReplaceAll(code, "source_uv(UV)", "source_uv("+coordinate+")")
		code = strings.Replace(code, "void fragment()", currentVertexLighting+"void vertex(){current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);}\nvoid fragment()", 1)
		return code, nil
	})
}

func currentDecalFogShader(sh *nap.RestShape, base cachedTexture, fw, fh int) (string, error) {
	code, err := currentDecalFogShaderProgram(sh, fw, fh)
	if err != nil {
		return "", err
	}
	if !sh.Texturing.Textures[0].Enabled {
		return code, nil
	}
	return mipShader(code, base, int(sh.Texturing.Textures[0].Filter)), nil
}

func currentPlotDecalFog(sh *nap.RestShape, base cachedTexture, fw, fh int, multiply bool) (string, error) {
	if !multiply {
		return currentDecalFogShader(sh, base, fw, fh)
	}
	code, err := currentDecalFogShaderProgram(sh, fw, fh)
	if err != nil {
		return "", err
	}
	const reader = "uniform sampler2D albedo_tex:source_color,"
	if strings.Count(code, reader) != 1 {
		return "", unboundCurrentDecal("multiply tail changed its single BASE alpha reader")
	}
	code = mipShader(strings.Replace(code, reader, "uniform sampler2D albedo_tex:", 1), base, int(sh.Texturing.Textures[0].Filter))
	return code, checkMultiplyCoverage(code, sh.Alpha)
}

func checkMultiplyCoverage(code string, alpha *nap.NIFAlphaPropertyRaw) error {
	var state nap.NIFAlphaPropertyRaw
	if alpha != nil {
		state.Flags, state.Threshold = alpha.Flags, alpha.Threshold
	}
	return sourceDisplayType1CodePostcondition(code, state)
}

func currentDecalFogShaderProgram(sh *nap.RestShape, fw, fh int) (string, error) {
	return (*shaderTextCache)(nil).decalFogProgram(sh, fw, fh)
}

func (cache *shaderTextCache) decalFogProgram(sh *nap.RestShape, fw, fh int) (string, error) {
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}
	cut := ""
	if sh.Alpha != nil {
		cut = spatialAlphaCut(sh.Alpha)
	}

	prefix := "shader_type spatial;render_mode unshaded," + raster + ",blend_mul;uniform float opacity=1.0;"
	transform, alpha := "", "current_primary0.a"
	if sh.Texturing.Textures[0].Enabled {
		descriptor := currentUVDescriptor(sh.Texturing.Textures[0])
		uv, rows, err := spatialTextureUV(descriptor)
		if err != nil {
			return "", err
		}
		filter, err := spatialFilter(descriptor.Filter)
		if err != nil {
			return "", err
		}
		prefix += "uniform sampler2D albedo_tex:source_color," + filter + "," + spatialSamplerWrap(descriptor.Clamp) + ";"
		transform, alpha = rows, "texture(albedo_tex,"+uv+").a*current_primary0.a"
	}
	key := shaderTextKey{fog: true, source: prefix + "\x00" + transform + "\x00" + alpha + "\x00" + cut, fw: fw, fh: fh}
	return cache.emit(key, func() (string, error) {
		return prefix + spatialDisplayRGB + transform + currentVertexLighting + mapSpatialFogDeclaration +
			"void vertex(){current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);fog_uv=projected_map_fog((MODEL_MATRIX*vec4(VERTEX,1.0)).xyz);}" +
			"void fragment(){float alpha=" + alpha + ";" + cut +
			"vec3 fog=" + mapSpatialFogSample(fw, fh) + ";ALBEDO=display_rgb(fog);ALPHA=1.0;}", nil
	})
}

func (l *Land) prepareCurrentDecals(m *plotModelFigure, sh *nap.RestShape, part *spatialPart, base cachedTexture) error {
	chain := part.currentDecals
	if chain == nil {
		return nil
	}
	if part.currentLight == nil {
		return unboundCurrentDecal("requires the qualified rigid primary receiver")
	}
	auxSet := -1
	for i := range chain.passes {
		pass := &chain.passes[i]
		uvSet := int(pass.descriptor.UVSet)
		if uvSet >= len(sh.Data.UVSets) || len(sh.Data.UVSets[uvSet]) != len(sh.Positions) {
			return unboundCurrentDecal("UV selector requires its native clamping operator")
		}
		coordinate := "UV"
		if pass.descriptor.UVSet != chain.base.UVSet {
			if auxSet >= 0 && auxSet != uvSet || part.auxLighting {
				return unboundCurrentDecal("selected UV has no retained native attribute")
			}
			if auxSet < 0 {
				auxSet = uvSet
				part.auxUV = make([][2]float32, len(sh.Positions))
				set := pass.descriptor.UVSet
				part.auxUVSet = &set
				for i, uv := range sh.Data.UVSets[uvSet] {
					part.auxUV[i] = [2]float32{uv.X, uv.Y}
				}
			}
			coordinate = "UV2"
		}
		var err error
		pass.texture, err = l.window.loadModelTexture(m.details.Path, pass.name)
		if err != nil {
			return err
		}
		pass.code, err = currentDecalShader(sh, pass, coordinate)
		if err != nil {
			return err
		}
	}

	if l.units.fogState != nil {
		multiply := l.units.sourceDisplayProfile == sourceDisplayMIXTypedADD
		code, err := currentPlotDecalFog(sh, base, l.units.fogWidth, l.units.fogHeight, multiply)
		if err != nil {
			return err
		}
		chain.fog = currentDecalPass{descriptor: chain.base, name: chain.baseName, texture: base, code: code, multiply: multiply}
	}
	return nil
}

func (l *Land) createCurrentDecals(sh *nap.RestShape, part *spatialPart, includeDecals bool) error {
	return l.window.createCurrentDecals(sh, part, includeDecals, func(p *spatialPart) error { return l.bindUnitMapFog(p, [3]float32{}) })
}

func (w *Window) createCurrentDecals(sh *nap.RestShape, part *spatialPart, includeDecals bool, bindLegacyMapFog func(*spatialPart) error) error {

	part.rigidUniforms = nil
	chain := part.currentDecals
	if chain == nil {
		return nil
	}
	s := scene{w: w}
	create := func(pass *currentDecalPass) error {
		if chain.typed() && pass.code == "" {
			return nil
		}

		part.currentLight.initialized = false
		var err error
		if !chain.typed() || pass.material == nil {
			if pass.sourceDisplay.code != "" {
				pass.material, _, err = w.newSourceDisplayType1MultiplyMaterial(part, sh, pass.sourceDisplay)
			} else if pass.multiply {
				pass.material, err = w.newPlotMultiplyMaterial(part, sh, pass.code)
			} else {
				pass.material, err = w.newShapeMaterial(part, sh, pass.code)
			}
			if err != nil {
				return err
			}
		}
		if !chain.diffuseBase || pass != &chain.fog {
			if err = bindSpatialMaterialTexture(part, pass.material, "albedo_tex", "albedo", pass.texture); err != nil {
				return err
			}
		}
		priority := 0
		if part.bodyClass != 0 {
			priority = worldBodyPriorityMode(sh, part.bodyClass, part.deferAlpha)
		}
		s.set(pass.material, "set_render_priority", priority)
		s.set(pass.material, "set_shader_parameter", "opacity", float64(part.alpha))
		return s.err
	}
	if includeDecals {
		for i := range chain.passes {
			if err := create(&chain.passes[i]); err != nil {
				return err
			}
		}
	}
	if chain.fog.code != "" {
		if err := create(&chain.fog); err != nil {
			return err
		}
		if !chain.typed() {
			if bindLegacyMapFog == nil {
				return errors.New("legacy DECAL has no actual map texture owner")
			}
			if err := bindLegacyMapFog(part); err != nil {
				return err
			}
		}
	}
	part.currentLight.initialized = false
	return s.err
}

func sameCurrentSampler(a, b nap.NIFTextureDescriptorRaw) bool {
	a.Transform, b.Transform = nap.NIFTextureTransformRaw{}, nap.NIFTextureTransformRaw{}
	a.HasTransform, b.HasTransform, a.Enabled, b.Enabled = false, false, false, false
	return a == b
}

func (l *Land) publishCurrentDecals(sh *nap.RestShape, part *spatialPart) (bool, error) {
	chain := part.currentDecals
	if chain == nil {
		return true, nil
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) == 0 || len(sh.TextureFiles) == 0 || !sh.Texturing.Textures[0].Enabled || sh.TextureFiles[0] != chain.baseName || !sameCurrentSampler(sh.Texturing.Textures[0], chain.base) {
		chain.issue = "CURRENT DECAL lost its qualified BASE binding"
		return false, nil
	}
	for slot, name := range sh.TextureFiles {
		if slot == 0 || name == "" {
			continue
		}
		if slot >= len(sh.Texturing.Textures) {
			return false, errors.New("CURRENT texture has no descriptor")
		}
		if !sh.Texturing.Textures[slot].Enabled {
			continue
		}
		if slot == 3 {

			if err := currentDecalEnvironmentLayout(sh, part); err != nil {
				chain.issue = err.Error()
				return false, nil
			}
			continue
		}
		found := false
		for i := range chain.passes {
			if chain.passes[i].slot == slot {
				found = true
				break
			}
		}
		if !found {
			chain.issue = fmt.Sprintf("CURRENT stage %d has no qualified retained reader", slot)
			return false, nil
		}
	}
	s := scene{w: l.window}
	linksChanged := !chain.published
	for i := range chain.passes {
		pass := &chain.passes[i]
		if pass.slot >= len(sh.Texturing.Textures) || pass.slot >= len(sh.TextureFiles) || sh.TextureFiles[pass.slot] != pass.name || !sameCurrentSampler(sh.Texturing.Textures[pass.slot], pass.descriptor) {
			chain.issue = "CURRENT DECAL sampler changed beyond its retained binding"
			return false, nil
		}
		descriptor := sh.Texturing.Textures[pass.slot]
		if pass.enabled != descriptor.Enabled {
			linksChanged = true
		}
		if descriptor.Enabled {
			if err := updateSpatialMaterialUV(&s, pass.material, &pass.mapping, descriptor); err != nil {
				return false, err
			}
		}
	}
	if chain.fog.material != nil {
		if err := updateSpatialMaterialUV(&s, chain.fog.material, &chain.fog.mapping, sh.Texturing.Textures[0]); err != nil {
			return false, err
		}
	}
	if linksChanged {
		for i := range chain.passes {
			pass := &chain.passes[i]
			pass.enabled = sh.Texturing.Textures[pass.slot].Enabled
		}
		environment := part.currentEnvironment != nil && part.currentEnvironment.linked
		if err := linkCurrentMaterialPasses(&s, part, environment); err != nil {
			return false, err
		}
	}
	if s.err != nil {
		return false, s.err
	}
	chain.published, chain.issue = true, ""
	return true, nil
}
