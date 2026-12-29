//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"
	"strings"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type unitMaterialUniforms struct {
	material                          nodeRef
	program                           *currentUnitProgram
	direction, ambient, diffuse, team vec3
	opacity                           float32
	glossKnown, glossActive           bool
	function                          int
	reference                         float64
}

type currentRigidLight struct {
	unit                       unitMaterialUniforms
	owner, pending             nap.CurrentEffectProvenance
	initialized                bool
	world                      lsystem.DefinitionTransform
	sun                        nap.FixedFunctionSun
	emissive, ambient, diffuse nap.NIFVec3
	vertexDiffuse              bool
	specularProgram            bool
	specular                   nap.NIFVec3
	power                      float32
	specularEnabled            bool
	issue                      string
}

func (current *currentRigidLight) beginLight(bound nap.CurrentBoundLight) (bool, error) {
	if err := bound.Admit(); err != nil {
		return false, err
	}
	next := bound.Provenance()
	if !current.pending.IsNull() && current.pending != next {
		return false, &nap.UnsupportedCurrent{Operation: "CURRENT material has an unfinished different physical light bind"}
	}
	reuse := current.initialized && current.owner == next && current.pending.IsNull()
	current.initialized = false
	current.pending = next
	return reuse, nil
}

func (current *currentRigidLight) completeLight() {
	current.owner, current.pending = current.pending, nap.CurrentEffectProvenance{}
	current.initialized = true
}

func currentRigidSpecularQualified(sh *nap.RestShape) bool {
	if sh.Specular == nil || sh.Specular.Flags&1 == 0 {
		return true
	}
	if sh.Material == nil || sh.Raster.Vertex == nil || sh.Raster.Vertex.Vertex != 0 {
		return false
	}
	for _, word := range []float32{sh.Material.Specular.X, sh.Material.Specular.Y, sh.Material.Specular.Z} {
		if math.Float32bits(word) != 0 {
			return false
		}
	}
	return math.Float32bits(sh.Material.Glossiness) < 0x7f800000
}

const currentPrimaryLight = `    float ndl=max(0.0,dot(n,current_light_direction));
    vec3 light=current_vertex_diffuse ? vertex_rgba.rgb*(current_light_ambient+current_light_diffuse*ndl) : current_ambient*current_light_ambient+current_diffuse*current_light_diffuse*ndl;
`

const currentNormalUniforms = `
uniform vec3 current_normal_x;
uniform vec3 current_normal_y;
uniform vec3 current_normal_z;
uniform bool current_normalize;
`

const currentVertexLighting = currentNormalUniforms + `uniform vec3 current_emissive;
uniform vec3 current_ambient;
uniform vec3 current_diffuse;
uniform bool current_vertex_diffuse;
uniform vec3 current_light_direction;
uniform vec3 current_light_ambient;
uniform vec3 current_light_diffuse;
varying vec4 current_primary0;
vec3 current_normal(vec3 source_normal) {
    vec3 n=vec3(dot(current_normal_x,source_normal),dot(current_normal_y,source_normal),dot(current_normal_z,source_normal));
    if(current_normalize && dot(n,n)>0.0){n=normalize(n);}
    return n;
}
vec4 current_primary(vec3 source_normal, vec4 vertex_rgba) {
    vec3 n=current_normal(source_normal);
` + currentPrimaryLight + `    vec3 primary=clamp(current_emissive+light,vec3(0.0),vec3(1.0));
    return vec4(primary,clamp(current_vertex_diffuse ? vertex_rgba.a : opacity,0.0,1.0));
}
`

func (part *spatialPart) currentParameter(s *scene, name string, value any) {
	part.eachCurrentMaterial(func(material nodeRef) {
		s.set(material, "set_shader_parameter", name, value)
	})
}

func (part *spatialPart) eachCurrentMaterial(visit func(nodeRef)) {
	visit(part.material)
	if f := part.fixed; f != nil && len(f.materials) > 1 {
		for _, material := range f.materials[1:] {
			visit(material)
		}
	}
	if pass := part.currentEnvironment; pass != nil && pass.material != nil {
		visit(pass.material)
		if g := pass.glow; g != nil && g.material != nil {
			visit(g.material)
		}
	}
	if chain := part.currentDecals; chain != nil {
		for i := range chain.passes {
			if material := chain.passes[i].material; material != nil {
				visit(material)
			}
		}
		if chain.fog.material != nil {
			visit(chain.fog.material)
		}
	}
}

type currentRigidSurfaceReader struct {
	compiler    *shaderTextCache
	slot        int
	retainedUV  bool
	sampler     *CurrentOrdinarySampler
	emission    currentOrdinaryEmission
	light0Color currentLight0ColorPolicy
}

func currentRigidShader(sh *nap.RestShape, part *spatialPart, fw, fh int) (string, int, error) {
	return currentRigidShaderWithReader(sh, part, fw, fh, nil)
}

func currentRigidSurfaceShader(sh *nap.RestShape, raster string, colors spatialColorSource, reader *currentRigidSurfaceReader) (string, int, error) {
	if reader == nil {
		return spatialShader(sh, [3]float32{}, raster, colors)
	}
	return spatialSurfaceShaderReaderSamplerInputs(sh, [3]float32{}, raster, colors, false, reader.slot, false, len(sh.Data.UVSets), reader.retainedUV, reader.sampler)
}

func currentRigidShaderWithReader(sh *nap.RestShape, part *spatialPart, fw, fh int, reader *currentRigidSurfaceReader) (string, int, error) {
	code, slot, err := emitCurrentRigidShaderWithReader(sh, part, fw, fh, reader)
	if err == nil && reader != nil && reader.sampler != nil {
		part.currentSampler = *reader.sampler
	}
	return code, slot, err
}

var errCurrentRigidNormalColor = errors.New("unbound CURRENT rigid NORMAL/COLOR0 material")

func (c currentDrawContext) recordRigidMaterialPartial(sh *nap.RestShape, err error) {
	if err == errCurrentRigidNormalColor && c.rigidPartial != nil && *c.rigidPartial == nil {
		*c.rigidPartial = currentRigidMaterialPartial(sh)
	}
}

func currentRigidMaterialPartial(sh *nap.RestShape) *UnitFigurePartialSource {
	p := &UnitFigurePartialSource{
		Reason: errCurrentRigidNormalColor.Error(), PacketRow: -1,
		Shape: sh.Object, Name: sh.Name, Shader: sh.Shader, Bones: sh.Bones,
		Positions: len(sh.Positions), Normals: len(sh.Data.Normals), Color0: len(sh.Data.VertexColors),
		HasVertex: sh.Raster.Vertex != nil, HasMaterial: sh.Material != nil, HasTexturing: sh.Texturing != nil,
	}
	if p.HasVertex {
		p.VertexFlags = sh.Raster.Vertex.Flags
		p.Light, p.MCS = sh.Raster.Vertex.Light, sh.Raster.Vertex.Vertex
	}
	if p.HasMaterial {
		m := sh.Material
		p.Material = &UnitFigurePartialMaterial{
			LegacyFlags:    m.LegacyFlags,
			AmbientBits:    [3]uint32{math.Float32bits(m.Ambient.X), math.Float32bits(m.Ambient.Y), math.Float32bits(m.Ambient.Z)},
			DiffuseBits:    [3]uint32{math.Float32bits(m.Diffuse.X), math.Float32bits(m.Diffuse.Y), math.Float32bits(m.Diffuse.Z)},
			SpecularBits:   [3]uint32{math.Float32bits(m.Specular.X), math.Float32bits(m.Specular.Y), math.Float32bits(m.Specular.Z)},
			EmissiveBits:   [3]uint32{math.Float32bits(m.Emissive.X), math.Float32bits(m.Emissive.Y), math.Float32bits(m.Emissive.Z)},
			GlossinessBits: math.Float32bits(m.Glossiness), AlphaBits: math.Float32bits(m.Alpha),
		}
	}
	if p.HasTexturing {
		p.ApplyMode = sh.Texturing.ApplyMode
	}
	return p
}

func emitCurrentRigidShaderWithReader(sh *nap.RestShape, part *spatialPart, fw, fh int, reader *currentRigidSurfaceReader) (string, int, error) {

	if currentDefaultMaterial(sh) && sh.Bones == 0 && sh.Texturing != nil && sh.Texturing.ApplyMode == 0 {
		raster, err := spatialBodyRaster(sh, false)
		if err != nil {
			return "", 0, err
		}
		code, slot, err := currentRigidSurfaceShader(sh, raster, spatialTextureOnly, reader)
		if err != nil {
			return "", 0, err
		}
		code, err = currentReplaceOutput(mapSpatialMaterial(code, fw, fh, false, false, false), sh.Alpha)
		return code, slot, err
	}
	mode := sh.Raster.Vertex
	if reader != nil && reader.light0Color.valid {
		return currentOrdinaryLightlessShader(sh, part, fw, fh, reader)
	}
	if currentOrdinaryLightlessProgram(sh) && reader != nil && reader.emission.valid() {
		return currentOrdinaryLightlessShader(sh, part, fw, fh, reader)
	}
	if !currentDefaultMaterial(sh) || sh.Bones != 0 || mode == nil || mode.Light != 1 || (mode.Vertex != 0 && mode.Vertex != 2) || sh.Material == nil || len(sh.Data.Normals) != len(sh.Positions) || (mode.Vertex == 2 && len(sh.Data.VertexColors) != len(sh.Positions)) {
		return "", 0, errCurrentRigidNormalColor
	}
	if !currentRigidSpecularQualified(sh) {
		return "", 0, errors.New("CURRENT rigid Sun specular is unbound")
	}
	if sh.Texturing != nil && sh.Texturing.ApplyMode != 2 {
		return "", 0, errors.New("CURRENT rigid texture apply mode is unbound")
	}
	return currentRigidPrimaryShaderWithReader(sh, part, fw, fh, reader)
}

func currentOrdinaryLightlessProgram(sh *nap.RestShape) bool {
	return sh != nil && currentDefaultMaterial(sh) && sh.Bones == 0 && sh.SkinIssue == "" &&
		sh.Raster.Vertex != nil && sh.Raster.Vertex.Light == 0 && sh.Raster.Vertex.Vertex == 0 &&
		!sh.Data.HasVertexColors && len(sh.Data.VertexColors) == 0 && sh.Data.AdditionalGeometryData == -1 &&
		sh.Texturing != nil && sh.Texturing.ApplyMode == 2
}

func observeCurrentOrdinaryLightless(inputs currentRigidDrawOperands, sh *nap.RestShape) (currentRigidLightlessObservation, error) {
	if !currentOrdinaryLightlessProgram(sh) {
		return currentRigidLightlessObservation{}, nil
	}
	if inputs == nil {
		return currentRigidLightlessObservation{}, &nap.UnsupportedCurrent{Operation: "ordinary lightless material lacks its reached effect/list operands"}
	}
	return observeCurrentRigidLightlessOperands(inputs)
}

func currentOrdinaryLightlessShader(sh *nap.RestShape, part *spatialPart, fw, fh int, reader *currentRigidSurfaceReader) (string, int, error) {
	if reader == nil || !reader.retainedUV || reader.slot != 0 {
		return "", 0, &nap.UnsupportedCurrent{Operation: "ordinary lightless material requires its physical retained BASE reader"}
	}
	if reader.light0Color.valid {
		if sh == nil || sh.Material == nil || !sh.Data.HasVertexColors || len(sh.Positions) == 0 ||
			len(sh.Data.VertexColors) != len(sh.Positions) || sh.Data.AdditionalGeometryData != -1 {
			return "", 0, &nap.UnsupportedCurrent{Operation: "LIGHT0/COLOR0 emitter lost its admitted declaration or Material"}
		}
	} else if reader.emission.primary != nil {
		if _, err := currentRigidEmissionMaterial(nil, sh); err != nil {
			return "", 0, err
		}
	} else if _, err := currentRigidLightlessMaterial(sh, reader.emission.empty); err != nil {
		return "", 0, err
	}
	return emitCurrentOrdinaryEmission(sh, part, fw, fh, reader)
}

func emitCurrentEmissivePrimary(code string, fw, fh int, diffuseColor0 bool) string {
	return emitMapEmissivePrimary(code, fw, fh, diffuseColor0, false)
}

func emitMapEmissivePrimary(code string, fw, fh int, diffuseColor0, clipBlack bool) string {
	const uniforms = "varying vec4 current_primary0;uniform vec3 current_emissive;"
	primary := "current_primary0=vec4(clamp(current_emissive,vec3(0.0),vec3(1.0)),clamp(opacity,0.0,1.0));"
	if diffuseColor0 {
		primary = "current_primary0=vec4(clamp(current_emissive,vec3(0.0),vec3(1.0)),clamp(CUSTOM3.a,0.0,1.0));"
	}
	return emitMapSpatialMaterial(code, fw, fh, false, false, clipBlack, uniforms, primary, false)
}

func emitCurrentOrdinaryEmission(sh *nap.RestShape, part *spatialPart, fw, fh int, reader *currentRigidSurfaceReader) (string, int, error) {
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	code, slot, err := currentRigidSurfaceShader(sh, raster, spatialCurrentPrimary, reader)
	if err != nil {
		return "", 0, err
	}
	if reader.light0Color.valid {

		part.colors = make([][4]byte, len(sh.Data.VertexColors))
		for i, color := range sh.Data.VertexColors {
			part.colors[i] = packedCityColor(color)
		}
	}
	code = emitCurrentEmissivePrimary(code, fw, fh, reader.light0Color.valid && reader.light0Color.diffuseColor0)

	if spatialWeightedOutput(sh) {
		code, err = currentOrdinaryAdditiveBaseOutputAlpha(code, sh.Alpha)
	} else {
		code, err = currentOrdinaryEnvironmentBaseOutput(code, nil)
	}
	return code, slot, err
}

func currentReplaceOutput(code string, alpha *nap.NIFAlphaPropertyRaw) (string, error) {
	mode, tail, err := spatialBlend(alpha)
	if err != nil {
		return "", err
	}
	const declaration = "uniform sampler2D albedo_tex:source_color,"
	if strings.Count(code, declaration) != 1 || strings.Count(code, "uniform sampler2D albedo_tex:") != 1 ||
		strings.Count(code, "texture(albedo_tex,") != 1 || strings.Count(code, "void fragment()") != 1 ||
		strings.Count(code, "ALBEDO=fog*") != 1 || !strings.HasSuffix(code, tail+"}") ||
		!strings.Contains(code, ","+mode+";") {
		return "", errors.New("CURRENT REPLACE output requires its single selected source sampler and complete FoW cascade")
	}
	if mode == "blend_mix" {
		if strings.Contains(code, "display_rgb(") || strings.Count(code, "ALBEDO=") != 1 ||
			(tail == "" && strings.Contains(code, "ALPHA=")) ||
			(tail != "" && strings.Count(code, "ALPHA=") != 1) {
			return "", errors.New("CURRENT REPLACE MIX output differs from its source alpha and RGB cascade")
		}
		code = strings.Replace(code, "void fragment()", spatialDisplayRGB+"void fragment()", 1)
		code = strings.TrimSuffix(code, tail+"}") + "ALBEDO=display_rgb(ALBEDO);" + tail + "}"
	} else if strings.Count(code, spatialDisplayRGB) != 1 || strings.Count(code, "display_rgb(") != 2 ||
		strings.Count(code, "ALBEDO=") != 2 || strings.Count(code, "ALPHA=") != 1 {
		return "", errors.New("CURRENT REPLACE ADD output differs from its existing single transfer")
	}
	return strings.Replace(code, declaration, "uniform sampler2D albedo_tex:", 1), nil
}

func currentRigidPrimaryShader(sh *nap.RestShape, part *spatialPart, fw, fh int, physicalBase bool) (string, int, error) {
	var reader *currentRigidSurfaceReader
	if physicalBase {
		reader = &currentRigidSurfaceReader{slot: 0}
	}
	return currentRigidPrimaryShaderWithReader(sh, part, fw, fh, reader)
}

func currentRigidPrimaryShaderWithReader(sh *nap.RestShape, part *spatialPart, fw, fh int, reader *currentRigidSurfaceReader) (string, int, error) {
	code, slot, err := prepareCurrentRigidPrimary(sh, part, reader)
	if err != nil {
		return "", 0, err
	}
	emit := func() (string, error) {
		return emitCurrentPrimaryShader(code, part, fw, fh), nil
	}
	if reader != nil && reader.compiler != nil {
		key := shaderTextKey{stage: rigidPrimaryText, source: code, fw: fw, fh: fh, split: part.currentDecals != nil}
		primary, err := reader.compiler.emit(key, emit)
		return primary, slot, err
	}
	primary, err := emit()
	return primary, slot, err
}

func prepareCurrentRigidPrimary(sh *nap.RestShape, part *spatialPart, reader *currentRigidSurfaceReader) (string, int, error) {
	raster, err := spatialBodyRaster(sh, false)
	if err != nil {
		return "", 0, err
	}
	var code string
	var slot int
	if reader != nil {
		code, slot, err = currentRigidSurfaceShader(sh, raster, spatialCurrentPrimary, reader)
	} else {
		var base *nap.RestShape
		base, err = currentDecalBase(sh, part)
		if err != nil {
			return "", 0, err
		}
		code, slot, err = spatialShader(base, [3]float32{}, raster, spatialCurrentPrimary)
	}
	if err != nil {
		return "", 0, err
	}
	prepareCurrentPrimaryStreams(sh, part)
	return code, slot, nil
}

func prepareCurrentPrimaryStreams(sh *nap.RestShape, part *spatialPart) {
	part.currentLight = &currentRigidLight{vertexDiffuse: sh.Raster.Vertex.Vertex == 2}
	packCurrentPrimaryStreams(sh, part, nil)
}

func packCurrentPrimaryStreams(sh *nap.RestShape, part *spatialPart, skin *currentOrdinarySkinSlot) {
	if skin != nil {
		part.normalSource = skin.normalInput
	} else {
		part.normalSource = make([][3]float32, len(sh.Positions))
		for i, n := range sh.Data.Normals {
			part.normalSource[i] = [3]float32{n.X, n.Y, n.Z}
		}
	}
	if sh.Raster.Vertex.Vertex == 2 {
		part.colors = make([][4]byte, len(sh.Positions))
		for i, c := range sh.Data.VertexColors {
			part.colors[i] = packedCityColor(c)
		}
	}
}

func emitCurrentPrimaryShader(code string, part *spatialPart, fw, fh int) string {
	return emitCurrentPrimaryAt(code, part, fw, fh, mapModelPosition)
}

func emitCurrentPrimaryAt(code string, part *spatialPart, fw, fh int, position string) string {

	return emitMapSpatialAt(code, fw, fh, false, false, false, currentVertexLighting,
		"current_primary0=current_primary(CUSTOM0.xyz,CUSTOM3);", part.currentDecals != nil, position)
}

func (l *Land) publishCurrentRigidLight(n *plotNodes, m *plotModelFigure, sh *nap.RestShape, part *spatialPart) (bool, error) {
	current := part.currentLight
	if !currentRigidSpecularQualified(sh) {
		current.issue = "rigid CURRENT specular material changed beyond the qualified zero term"
		return false, nil
	}
	scope, err := n.current.parent.LightScope(int(sh.Object))
	if err != nil {
		return false, err
	}
	if scope != nap.CurrentLightsSun {
		current.issue = "rigid CURRENT light scope is not the qualified Sun"
		return false, nil
	}
	current.issue = ""
	light, err := currentSunBinding(n.current.parent, int(sh.Object))
	if err != nil {
		return false, err
	}
	world, err := m.mesh.CurrentDrawWorld(sh.Object)
	if err != nil {
		return false, err
	}
	return l.publishCurrentRigidLightState(sh, part, world, light)
}

func currentSunBinding(tree *nap.CurrentTree, object int) (nap.CurrentBoundLight, error) {
	lights, err := tree.CurrentLightBindings(object)
	if err != nil {
		return nap.CurrentBoundLight{}, err
	}
	return currentSunFromBindings(lights)
}
func currentSunFromBindings(lights []nap.CurrentBoundLight) (nap.CurrentBoundLight, error) {
	if len(lights) != 1 || lights[0].Kind != nap.DynamicDirectionalLight {
		return nap.CurrentBoundLight{}, &nap.UnsupportedCurrent{Operation: "CURRENT canonical Sun lacks one physical directional binding"}
	}
	return lights[0], nil
}

func (current *currentRigidLight) fixedFunctionSun(value nap.CurrentLightState) (nap.FixedFunctionSun, error) {
	var specular nap.NIFVec3
	if current.specularProgram {
		specular = value.Value.Specular
	}
	return (nap.StaticLightRig{Direction: [3]float32{value.Direction.X, value.Direction.Y, value.Direction.Z},
		Ambient:  [3]float32{value.Value.Ambient.X, value.Value.Ambient.Y, value.Value.Ambient.Z},
		Diffuse:  [3]float32{value.Value.Diffuse.X, value.Value.Diffuse.Y, value.Value.Diffuse.Z},
		Specular: [3]float32{specular.X, specular.Y, specular.Z},
		Dimmer:   value.Value.Dimmer, Enabled: value.Value.Enabled, DirectionalExclusionsEmpty: true}).FixedFunctionSun()
}

func (l *Land) publishCurrentRigidLightState(sh *nap.RestShape, part *spatialPart, world lsystem.DefinitionTransform, bound nap.CurrentBoundLight) (bool, error) {
	return l.window.publishCurrentRigidLightState(sh, part, world, bound, nil)
}

func (w *Window) publishCurrentRigidLightState(sh *nap.RestShape, part *spatialPart, world lsystem.DefinitionTransform, bound nap.CurrentBoundLight, pointOwner *nap.CurrentTree) (bool, error) {
	return w.publishCurrentRigidLightBank(sh, part, world, bound, nil, pointOwner)
}

func (w *Window) publishCurrentRigidLightBank(sh *nap.RestShape, part *spatialPart, world lsystem.DefinitionTransform, bound nap.CurrentBoundLight, extra []nap.CurrentBoundLight, pointOwner *nap.CurrentTree) (bool, error) {
	current := part.currentLight
	var ordinary OrdinaryLightingState
	if current.specularProgram {
		if part.currentProgram != nil || part.currentDecals != nil && (part.currentSkin != nil || part.currentEnvironment != nil) {
			return false, unboundCurrentSpecular("secondary publication reached another physical program")
		}
		sourceProfile, stateProfile := currentOrdinarySpecularSource, currentOrdinarySpecularState
		if chain := part.currentDecals; chain != nil {
			if !chain.secondary {
				return false, unboundCurrentSpecular("secondary publication changed its DECAL chain")
			}
			sourceProfile = func(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
				return nil, currentDefaultDecalChainSource(sh, chain, nil)
			}
		} else if sh != nil && hasSpatialGlow(sh) && part.currentSkin == nil && part.currentEnvironment == nil {
			sourceProfile = func(sh *nap.RestShape) (*nap.CurrentSourceTextureObservation, error) {
				return nil, currentGlowMIXSource(sh, true)
			}
		} else if part.currentSkin != nil {
			if part.currentEnvironment != nil || (bound.Kind != nap.DynamicDirectionalLight && bound.Kind != nap.DynamicAmbientLight &&
				(bound.Kind != nap.DynamicPointLight || pointOwner == nil)) {
				return false, unboundCurrentSpecular("CPU Skin secondary lost its lit BASE")
			}
			sourceProfile = currentSkinSpecularSource
		} else if pass := part.currentEnvironment; pass != nil {
			if !pass.specularProgram {
				return false, unboundCurrentSpecular("secondary publication reached a primary-only ENV pass")
			}
			sourceProfile, stateProfile = currentOrdinarySpecularEnvironmentSource, currentOrdinarySpecularEnvironmentState
		}
		if _, err := sourceProfile(sh); err != nil {
			return false, err
		}
		ordinary = w.OrdinaryLightingState()
		if err := stateProfile(ordinary); err != nil {
			return false, err
		}
	}
	light, err := current.fixedFunctionBoundLight(bound)
	if err != nil {
		return false, err
	}
	initialized, err := current.beginLight(bound)
	if err != nil {
		return false, err
	}
	s := scene{w: w}
	secondaryChanged := current.specularProgram && (len(extra) > 0 || bound.Kind == nap.DynamicPointLight || !initialized || current.world != world || current.sun != light ||
		current.specular != sh.Material.Specular || current.power != sh.Material.Glossiness)
	if secondaryChanged {

		part.currentParameter(&s, "current_specular_enabled", false)
		if s.err != nil {
			return false, s.err
		}
		current.specularEnabled = false
	}

	if !initialized || current.world.Scale != world.Scale || current.world.Rotation != world.Rotation {
		rows, normalize, err := nap.FixedFunctionNormalRows(world)
		if err != nil {
			return false, err
		}
		s.setNormalRows(part, rows, normalize)
	}

	if bound.Kind == nap.DynamicPointLight {
		position, err := part.publishPoint(&s, pointOwner, bound, "current_light_attenuation")
		if err != nil {
			return false, err
		}
		part.currentParameter(&s, "current_light_position", vec3{position[0], position[1], position[2]})
	}
	if !initialized || current.sun != light {
		if bound.Kind != nap.DynamicPointLight {
			direction, err := incomingRigidLight(bound.Kind, light)
			if err != nil {
				return false, err
			}
			part.currentParameter(&s, "current_light_direction", vec3{direction[0], direction[1], direction[2]})
		}
		ambient, diffuse := light.Ambient, light.Diffuse
		if !light.Enabled {
			ambient, diffuse = [3]float32{}, [3]float32{}
		}
		part.currentParameter(&s, "current_light_ambient", vec3{ambient[0], ambient[1], ambient[2]})
		part.currentParameter(&s, "current_light_diffuse", vec3{diffuse[0], diffuse[1], diffuse[2]})
		if current.specularProgram {
			submitted := light.Specular
			if !light.Enabled {
				submitted = [3]float32{}
			}
			part.currentParameter(&s, "current_light_specular", vec3{submitted[0], submitted[1], submitted[2]})
		}
	}
	part.publishMaterialColors(&s, sh.Material, initialized)
	if !initialized {
		part.currentParameter(&s, "current_vertex_diffuse", current.vertexDiffuse)
		if current.specularProgram {

			part.currentParameter(&s, "current_has_color0", false)
			part.currentParameter(&s, "current_color_vertex", ordinary.ColorVertex)
			part.currentParameter(&s, "current_local_viewer", ordinary.LocalViewer)
			part.currentParameter(&s, "current_specular_source", int(ordinary.SpecularMaterialSource))
		}
	}
	if s.err != nil {
		return false, s.err
	}

	if len(extra) > 0 {
		if err := part.publishUnitLightBank(w, extra, pointOwner); err != nil {
			return false, err
		}
	}
	enabled := current.specularProgram && (light.Enabled || len(extra) > 0)
	if current.specularProgram && current.specularEnabled != enabled {
		part.currentParameter(&s, "current_specular_enabled", enabled)
		if s.err != nil {
			return false, s.err
		}
	}
	current.world, current.sun = world, light
	if current.specularProgram {
		current.specularEnabled = enabled
	}
	current.issue = ""
	current.completeLight()
	return true, nil
}

func (part *spatialPart) publishMaterialColors(s *scene, mat *nap.NIFMaterialPropertyRaw, initialized bool) {
	current := part.currentLight
	initialized = initialized && current != nil
	if !initialized || current.emissive != mat.Emissive {
		part.currentParameter(s, "current_emissive", vec3(mat.Emissive))
	}
	if !initialized || current.ambient != mat.Ambient {
		part.currentParameter(s, "current_ambient", vec3(mat.Ambient))
	}
	if !initialized || current.diffuse != mat.Diffuse {
		part.currentParameter(s, "current_diffuse", vec3(mat.Diffuse))
	}
	if current != nil && current.specularProgram {
		if !initialized || current.specular != mat.Specular {
			part.currentParameter(s, "current_specular", vec3(mat.Specular))
		}
		if !initialized || current.power != mat.Glossiness {
			part.currentParameter(s, "current_power", float64(mat.Glossiness))
		}
	}
	if s.err == nil && current != nil {
		current.emissive, current.ambient, current.diffuse = mat.Emissive, mat.Ambient, mat.Diffuse
		if current.specularProgram {
			current.specular, current.power = mat.Specular, mat.Glossiness
		}
	}
}
