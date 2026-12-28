//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/nap"
)

type currentEnvironmentPass struct {
	glow *currentEnvironmentGlow

	effect                                        *nap.CurrentEffectObservation
	physical                                      [3]*nap.CurrentSourceTextureObservation
	material                                      nodeRef
	source                                        nap.CurrentEnvironment
	base, gloss                                   nap.NIFTextureDescriptorRaw
	baseName, glossName                           string
	baseTexture, glossTexture, environmentTexture cachedTexture
	code                                          string
	sourceDisplayTarget                           spatialTargetBorrow
	sourceDisplay                                 sourceDisplayEnvironmentEmission
	linked, published                             bool
	specularProgram                               bool
	opaque                                        bool
	baseMapping, glossMapping                     spatialUV
	uvStreams                                     currentEnvironmentUVStreams
	sourceOmitted                                 bool
}

func unboundCurrentEnvironment(reason string) error {
	return &refusedMaterial{nap.UnsupportedCurrent{Operation: "CURRENT environment: " + reason}}
}

const currentEnvironmentVertexDeclarations = `
uniform vec3 environment_u;
uniform vec3 environment_v;
varying vec2 environment_uv;
`

const currentEnvironmentReflectionVertex = `    vec3 n=current_normal(CUSTOM0.xyz);
    vec3 delta=CAMERA_POSITION_WORLD-(MODEL_MATRIX*vec4(VERTEX,1.0)).xyz;
    vec3 eye=normalize(vec3(delta.x,-delta.z,delta.y));
    vec3 reflection=2.0*dot(eye,n)*n-eye;
    environment_uv=0.5*vec2(dot(reflection,environment_u),dot(reflection,environment_v))+vec2(0.5);
`

const currentEnvironmentVertex = currentEnvironmentVertexDeclarations + `void vertex(){
    current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);
` + currentEnvironmentReflectionVertex + `}
`

func (l *Land) prepareCurrentEnvironment(n *plotNodes, m *plotModelFigure, sh *nap.RestShape, part *spatialPart, base cachedTexture) error {
	if err := currentDecalEnvironmentLayout(sh, part); err != nil {
		return err
	}

	if part.mesh == nil && sh.Texturing != nil && len(sh.Texturing.Textures) > 3 &&
		len(sh.TextureFiles) > 3 && sh.TextureFiles[3] != "" {
		gloss := sh.Texturing.Textures[3]
		if gloss.Enabled && int(gloss.UVSet) < len(sh.Data.UVSets) && len(sh.Data.UVSets[gloss.UVSet]) == len(sh.Positions) {
			part.auxUV = make([][2]float32, len(sh.Positions))
			set := gloss.UVSet
			part.auxUVSet = &set
			for i, uv := range sh.Data.UVSets[gloss.UVSet] {
				part.auxUV[i] = [2]float32{uv.X, uv.Y}
			}
		}
	}
	env, err := n.current.parent.Environment(int(sh.Object))
	if err != nil {
		return err
	}
	if env == nil || !env.Sampler.Enabled {
		return nil
	}
	if part.currentLight == nil {
		return unboundCurrentEnvironment("requires its qualified rigid primary-color receiver")
	}
	if env.SourcePath == "" {
		return unboundCurrentEnvironment("texture has no source NIF path")
	}
	if sh.Texturing == nil || sh.Texturing.ApplyMode != 2 || len(sh.Texturing.Textures) <= 3 || len(sh.TextureFiles) <= 3 || sh.TextureFiles[0] == "" || sh.TextureFiles[3] == "" {
		return unboundCurrentEnvironment("requires the authored BASE/GLOSS stages")
	}
	baseDesc, glossDesc := sh.Texturing.Textures[0], sh.Texturing.Textures[3]
	if !baseDesc.Enabled || !glossDesc.Enabled {
		return unboundCurrentEnvironment("absent BASE/GLOSS descriptor")
	}
	mode, _, err := spatialBlend(sh.Alpha)
	if err != nil {
		return err
	}
	if sh.Alpha == nil || sh.Alpha.Flags&1 == 0 || mode != "blend_mix" {
		return unboundCurrentEnvironment("source blend requires a different pass program")
	}
	for _, clamp := range []uint32{baseDesc.Clamp, glossDesc.Clamp, env.Sampler.Clamp} {
		if clamp != 0 && clamp != 3 {
			return unboundCurrentEnvironment("mixed-axis sampler requires its UV operator")
		}
	}
	if int(glossDesc.UVSet) >= len(sh.Data.UVSets) || len(sh.Data.UVSets[glossDesc.UVSet]) != len(sh.Positions) {
		return errors.New("CURRENT environment has invalid GLOSS UV topology")
	}
	if len(part.auxUV) != len(sh.Positions) || part.auxLighting {
		return unboundCurrentEnvironment("receiver has no retained GLOSS stream")
	}
	for i, uv := range sh.Data.UVSets[glossDesc.UVSet] {
		if !sameMeshUV(part.auxUV[i], [2]float32{uv.X, uv.Y}) {
			return unboundCurrentEnvironment("GLOSS UV changed after mesh creation")
		}
	}
	environmentTexture, err := l.window.loadModelTexture(env.SourcePath, env.Texture)
	if err != nil {
		return err
	}
	glossTexture, err := l.window.loadModelTexture(m.details.Path, sh.TextureFiles[3])
	if err != nil {
		return err
	}
	if sh.Bones != 0 && l.units.sourceDisplayProfile.admitsEnvironmentADD() {
		target, err := l.currentSourceDisplayEnvironmentTarget()
		if err != nil {
			return err
		}
		emission, err := l.window.emitSourceDisplayEnvironmentUV(target, sh, baseDesc, glossDesc, env.Sampler, base, glossTexture, environmentTexture, currentEnvironmentPlotSkinUV2)
		if err != nil {
			return err
		}
		part.currentEnvironment = &currentEnvironmentPass{source: *env, base: baseDesc, gloss: glossDesc, baseName: sh.TextureFiles[0], glossName: sh.TextureFiles[3], baseTexture: base, glossTexture: glossTexture, environmentTexture: environmentTexture, code: emission.code, sourceDisplay: emission, sourceDisplayTarget: target, uvStreams: currentEnvironmentPlotSkinUV2}
		return nil
	}
	code, err := currentEnvironmentShader(sh, baseDesc, glossDesc, env.Sampler, base, glossTexture, environmentTexture, false)
	if err != nil {
		return err
	}
	part.currentEnvironment = &currentEnvironmentPass{source: *env, base: baseDesc, gloss: glossDesc, baseName: sh.TextureFiles[0], glossName: sh.TextureFiles[3], baseTexture: base, glossTexture: glossTexture, environmentTexture: environmentTexture, code: code}
	return nil
}

func currentEnvironmentShader(sh *nap.RestShape, baseDesc, glossDesc nap.NIFTextureDescriptorRaw,
	sampler nap.NIFTextureEffect, base, glossTexture, environmentTexture cachedTexture, rawSamples bool) (string, error) {
	return currentEnvironmentShaderProgram(sh, baseDesc, glossDesc, sampler, base, glossTexture, environmentTexture, rawSamples, false)
}

func currentOpaqueAlpha(alpha *nap.NIFAlphaPropertyRaw) bool {
	return alpha != nil && alpha.Flags&0x201 == 0
}

func environmentOmitsBaseAlpha(alpha *nap.NIFAlphaPropertyRaw) bool {
	return currentOpaqueAlpha(alpha) || alpha != nil && alpha.Flags&^uint16(1<<13|7<<10) == 1
}

func currentTestOnlyAlpha(alpha *nap.NIFAlphaPropertyRaw) bool {
	return alpha != nil && alpha.Flags&0xc201 == 0x200
}

func currentEnvironmentShaderProgram(sh *nap.RestShape, baseDesc, glossDesc nap.NIFTextureDescriptorRaw,
	sampler nap.NIFTextureEffect, base, glossTexture, environmentTexture cachedTexture, rawSamples, specular bool) (string, error) {
	return currentEnvironmentShaderProgramUV(sh, baseDesc, glossDesc, sampler, base, glossTexture, environmentTexture, rawSamples, specular, currentEnvironmentRigidUV2)
}

func currentEnvironmentShaderProgramUV(sh *nap.RestShape, baseDesc, glossDesc nap.NIFTextureDescriptorRaw,
	sampler nap.NIFTextureEffect, base, glossTexture, environmentTexture cachedTexture, rawSamples, specular bool, streams currentEnvironmentUVStreams) (string, error) {
	baseInput, glossInput, err := streams.readers()
	if err != nil {
		return "", err
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}

	opaque := specular || environmentOmitsBaseAlpha(sh.Alpha)
	alpha := nap.NIFAlphaPropertyRaw{Flags: 1}
	if !opaque {
		alpha = *sh.Alpha
		if currentTestOnlyAlpha(&alpha) {
			alpha.Flags = (alpha.Flags &^ 0x1fe) | 1
		} else {
			alpha.Flags &^= 15 << 5
		}
	}
	mode, output, err := spatialBlend(&alpha)
	if err != nil {
		return "", err
	}
	code := "shader_type spatial;render_mode unshaded," + raster + "," + mode + ";uniform float opacity=1.0;\n"
	samplers := []struct {
		name, prefix  string
		texture       cachedTexture
		filter, clamp uint32
	}{
		{"albedo_tex", "albedo", base, baseDesc.Filter, baseDesc.Clamp},
		{"gloss_tex", "gloss", glossTexture, glossDesc.Filter, glossDesc.Clamp},
		{"environment_tex", "environment", environmentTexture, sampler.Filter, sampler.Clamp},
	}
	if streams == currentEnvironmentDecalUV0 && opaque {
		return "", unboundCurrentEnvironment("separate DECAL ENV requires the BASE alpha reader")
	}
	if opaque {
		samplers = samplers[1:]
	} else if glossInput == "" {
		samplers = append(samplers[:1], samplers[2])
	}
	for _, sampler := range samplers {
		filter, err := spatialFilter(sampler.filter)
		if err != nil {
			return "", err
		}
		hint := "source_color,"
		if rawSamples || specular {
			hint = ""
		}
		code += fmt.Sprintf("uniform sampler2D %s:%s%s,%s;\n", sampler.name, hint, filter, spatialSamplerWrap(sampler.clamp))
	}

	var baseUV, baseProgram string
	if !opaque {
		baseUV, baseProgram, err = spatialReaderUV(currentUVDescriptor(baseDesc), "albedo_tex", "environment_base", baseInput)
		if err != nil {
			return "", err
		}
	}
	var glossProgram, glossFactor string
	if glossInput != "" {
		uv, program, err := spatialReaderUV(currentUVDescriptor(glossDesc), "gloss_tex", "environment_gloss", glossInput)
		if err != nil {
			return "", err
		}
		glossProgram, glossFactor = program, "*texture(gloss_tex,"+uv+").rgb"
	}
	vertex, lighting := currentEnvironmentVertex, currentVertexLighting
	alphaOperation, secondary := "", ""
	if specular {

		const primaryVertex = "current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);"
		if strings.Count(vertex, primaryVertex) != 1 {
			return "", unboundCurrentSpecular("separate ENV vertex differs from the reached reflection program")
		}
		lighting += currentSpecularLighting
		vertex = strings.Replace(vertex, primaryVertex,
			"current_secondary0=current_secondary(CUSTOM0.xyz,CUSTOM3,current_local_viewer ? CAMERA_POSITION_WORLD-(MODEL_MATRIX*vec4(VERTEX,1.0)).xyz : INV_VIEW_MATRIX[2].xyz);", 1)
		secondary = "if(current_specular_enabled){ALBEDO=clamp(ALBEDO+current_secondary0,vec3(0.0),vec3(1.0));}"
	} else if !opaque {
		alphaOperation = "float alpha=texture(albedo_tex," + baseUV + ").a*current_primary0.a;" + spatialAlphaCut(sh.Alpha)
	}
	code += baseProgram + glossProgram + blendProgram(mode) + lighting + vertex
	code += "void fragment(){" + alphaOperation + "ALBEDO=texture(environment_tex,environment_uv).rgb" + glossFactor + ";" + secondary + output + "}"
	for _, sampler := range samplers {
		code = spatialMips(code, sampler.texture, int(sampler.filter), sampler.name, sampler.prefix, spatialSamplerWrap(sampler.clamp))
	}
	return code, nil
}

func (l *Land) createCurrentEnvironment(sh *nap.RestShape, part *spatialPart) error {
	return l.window.createCurrentEnvironment(sh, part)
}

func (w *Window) createCurrentEnvironment(sh *nap.RestShape, part *spatialPart) error {
	pass := part.currentEnvironment
	if pass == nil {
		return nil
	}
	priority := 0
	var material nodeRef
	var err error
	if pass.sourceDisplay.code != "" {
		if pass.sourceDisplay.code != pass.code || pass.sourceDisplay.target != pass.sourceDisplayTarget {
			return unboundCurrentEnvironment("ENV material emission changed its retained code or target borrow")
		}
		material, priority, err = w.newSourceDisplayEnvironmentMaterial(part, sh, pass.sourceDisplay)
	} else {
		code := pass.code
		if part.bodyClass != 0 {
			code, priority = worldMaterialOrderMode(code, sh, part.bodyClass, part.deferAlpha)
		}
		material, err = w.newShapeMaterial(part, sh, code)
	}
	if err != nil {
		return err
	}
	if g := pass.glow; g != nil && g.tail.code != "" {
		if !g.tail.glowOnly || g.tail.target != pass.sourceDisplayTarget {
			return unboundCurrentEnvironment("GLOW changed its additive target")
		}
		tail, order, e := w.newSourceDisplayEnvironmentMaterial(part, sh, g.tail)
		if e != nil {
			return e
		}
		s := scene{w: w}
		s.set(tail, "set_render_priority", order)
		s.set(tail, "set_shader_parameter", "opacity", float64(part.alpha))
		if s.err != nil {
			return s.err
		}
		g.material = tail
	}
	part.rigidUniforms = nil
	pass.material = material
	if err := pass.bindTextures(part, material); err != nil {
		return err
	}
	s := scene{w: w}
	s.set(material, "set_render_priority", priority)
	s.set(material, "set_shader_parameter", "opacity", float64(part.alpha))
	part.currentLight.initialized = false
	return s.err
}

func (pass *currentEnvironmentPass) bindTextures(part *spatialPart, material nodeRef) error {
	for _, sampler := range []struct {
		name, prefix string
		texture      cachedTexture
	}{
		{"albedo_tex", "albedo", pass.baseTexture}, {"gloss_tex", "gloss", pass.glossTexture}, {"environment_tex", "environment", pass.environmentTexture},
	} {
		if pass.opaque && sampler.name == "albedo_tex" ||
			pass.uvStreams == currentEnvironmentDecalUV0 && sampler.name == "gloss_tex" {
			continue
		}
		if err := bindSpatialMaterialTexture(part, material, sampler.name, sampler.prefix, sampler.texture); err != nil {
			return err
		}
	}
	return pass.bindGlow(part, material)
}

func (l *Land) publishCurrentEnvironment(n *plotNodes, m *plotModelFigure, sh *nap.RestShape, part *spatialPart) (bool, error) {
	env, err := n.current.parent.Environment(int(sh.Object))
	if err != nil {
		var pending *nap.UnsupportedCurrent
		if errors.As(err, &pending) {
			part.currentEnvironmentIssue = err.Error()
			return false, nil
		}
		return false, err
	}
	pass := part.currentEnvironment
	if env == nil || !env.Sampler.Enabled {
		if pass != nil && pass.linked {
			s := scene{w: l.window}
			if err := linkCurrentMaterialPasses(&s, part, false); err != nil {
				return false, err
			}
		}
		part.currentEnvironmentIssue = ""
		return true, nil
	}
	if err := currentDecalEnvironmentLayout(sh, part); err != nil {
		part.currentEnvironmentIssue = err.Error()
		return false, nil
	}
	if pass == nil {
		if part.auxUV == nil || part.auxLighting || part.currentLight == nil || len(sh.TextureFiles) == 0 {
			part.currentEnvironmentIssue = "CURRENT environment has no qualified material chain"
			return false, nil
		}
		base, err := l.window.loadModelTexture(m.details.Path, sh.TextureFiles[0])
		if err != nil {
			return false, err
		}
		if err := l.prepareCurrentEnvironment(n, m, sh, part, base); err != nil {
			var pending *nap.UnsupportedCurrent
			if errors.As(err, &pending) {
				part.currentEnvironmentIssue = err.Error()
				return false, nil
			}
			return false, err
		}
		if err := l.createCurrentEnvironment(sh, part); err != nil {
			return false, err
		}
		pass = part.currentEnvironment
	}
	if pass.material == nil {
		return false, errors.New("CURRENT environment material has no native owner")
	}
	sampler, previous := env.Sampler, pass.source.Sampler
	sampler.Enabled, previous.Enabled = false, false
	if env.SourcePath != pass.source.SourcePath || env.TextureRecord != pass.source.TextureRecord || env.Texture != pass.source.Texture || sampler != previous ||
		sh.Texturing == nil || len(sh.Texturing.Textures) <= 3 || len(sh.TextureFiles) <= 3 || sh.Texturing.ApplyMode != 2 ||
		!sh.Texturing.Textures[0].Enabled || !sh.Texturing.Textures[3].Enabled ||
		!sameCurrentSampler(sh.Texturing.Textures[0], pass.base) || !sameCurrentSampler(sh.Texturing.Textures[3], pass.gloss) ||
		sh.TextureFiles[0] != pass.baseName || sh.TextureFiles[3] != pass.glossName {
		part.currentEnvironmentIssue = "CURRENT environment program changed beyond its retained sampler/UV binding"
		return false, nil
	}
	s := scene{w: l.window}
	if err := updateSpatialReaderUV(&s, pass.material, &pass.baseMapping, sh.Texturing.Textures[0], "environment_base"); err != nil {
		return false, err
	}
	if err := updateSpatialReaderUV(&s, pass.material, &pass.glossMapping, sh.Texturing.Textures[3], "environment_gloss"); err != nil {
		return false, err
	}
	if !pass.published || env.U != pass.source.U {
		s.set(pass.material, "set_shader_parameter", "environment_u", vec3{env.U.X, env.U.Y, env.U.Z})
	}
	if !pass.published || env.V != pass.source.V {
		s.set(pass.material, "set_shader_parameter", "environment_v", vec3{env.V.X, env.V.Y, env.V.Z})
	}
	if !pass.linked {
		if err := linkCurrentMaterialPasses(&s, part, true); err != nil {
			return false, err
		}
	}
	if s.err != nil {
		return false, s.err
	}
	pass.source, pass.linked, pass.published = *env, true, true
	part.currentEnvironmentIssue = ""
	return true, nil
}

func plotSkinEnvironmentCandidate(sh *nap.RestShape) bool {
	if sh == nil || sh.Bones == 0 || !currentDefaultMaterial(sh) || sh.SkinIssue != "" ||
		sh.Specular == nil || sh.Specular.Flags&1 != 0 || len(sh.TextureFiles) <= 3 || sh.TextureFiles[0] == "" ||
		len(sh.Data.Normals) == 0 || len(sh.Data.Normals) != len(sh.Data.Vertices) {
		return false
	}
	if _, err := sourceDisplayEnvironmentAlpha(sh.Alpha); err != nil {
		return false
	}
	_, _, err := currentEnvironmentUV2Shape(sh, nil, true)
	return err == nil
}

func setPlotSkinNormals(part *spatialPart, sh *nap.RestShape) bool {
	changed := false
	for i, n := range sh.Normals {
		v := [3]float32{n.X, n.Y, n.Z}
		if part.normalSource[i] != v {
			part.normalSource[i] = v
			changed = true
		}
	}
	return changed
}

type environmentSamplerKey struct {
	filter, clamp, mips uint32
	extra               int
}

type environmentTextKey struct {
	raster    string
	streams   currentEnvironmentUVStreams
	specular  bool
	flags     uint16
	threshold uint8
	samplers  [3]environmentSamplerKey
}

func (c *shaderTextCache) environmentProgram(sh *nap.RestShape, base, gloss nap.NIFTextureDescriptorRaw,
	env nap.NIFTextureEffect, b, g, e cachedTexture, specular bool, streams currentEnvironmentUVStreams) (string, error) {
	build := func() (string, error) {
		return currentEnvironmentShaderProgramUV(sh, base, gloss, env, b, g, e, true, specular, streams)
	}
	if c == nil {
		return build()
	}
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", err
	}
	key := environmentTextKey{raster: raster, streams: streams, specular: specular,
		samplers: [3]environmentSamplerKey{
			{base.Filter, base.Clamp, b.mipCount, len(b.levels)},
			{gloss.Filter, gloss.Clamp, g.mipCount, len(g.levels)},
			{env.Filter, env.Clamp, e.mipCount, len(e.levels)},
		}}
	if !specular {
		key.flags, key.threshold = sh.Alpha.Flags, sh.Alpha.Threshold
	}
	code, hit := c.environment[key]
	current := hit
	if !hit {
		code, hit = c.previousEnvironment[key]
	}
	if hit {

		if !specular && !environmentOmitsBaseAlpha(sh.Alpha) {
			if _, _, err := uvRows(currentUVDescriptor(base).Transform); err != nil {
				return "", err
			}
		}
		if streams != currentEnvironmentDecalUV0 {
			if _, _, err := uvRows(currentUVDescriptor(gloss).Transform); err != nil {
				return "", err
			}
		}
	} else {
		code, err = build()
		if err != nil {
			return "", err
		}
	}
	if current {
		return code, nil
	}
	if c.environment == nil {
		c.environment = make(map[environmentTextKey]string)
	}
	c.environment[key] = code
	return code, nil
}
