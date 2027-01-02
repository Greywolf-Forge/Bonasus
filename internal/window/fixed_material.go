//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unsafe"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

const fixedMaps = 10

type fixedMap struct {
	present       bool
	filter, clamp uint32
	set           uint32
	levels        int
	mips          uint32
}

func fixedTextureMap(d nap.NIFTextureDescriptorRaw, sets int, texture cachedTexture) fixedMap {
	set := d.UVSet
	if sets == 1 {
		set = 0
	}
	if int(set) >= sets {
		return fixedMap{}
	}
	return fixedMap{present: true, filter: d.Filter, clamp: d.Clamp, set: set,
		levels: len(texture.levels), mips: texture.mipCount}
}

type fixedProgram struct {
	maps                           [fixedMaps]fixedMap
	apply                          uint32
	alpha                          uint16
	threshold                      uint8
	raster                         string
	lit                            bool
	flat                           bool
	secondary                      bool
	colors                         bool
	emissive, diffuse, highlight   bool
	lights                         [16]uint8
	lightCount                     int
	shadow, environment            bool
	environmentMap                 fixedMap
	stages                         int
	bumpStage                      fixedOperation
	resident, skin, generated      bool
	particle                       bool
	mapped                         bool
	clipped, deferAlpha, unitLayer bool
	class                          int32
}

type fixedUniform struct {
	pass int
	name string
}

type fixedMaterialPasses struct {
	program   fixedProgram
	plan      []fixedPass
	codes     []string
	materials []nodeRef
	shadow    nodeRef
	values    map[fixedUniform]any
	textures  map[fixedUniform]*C.x5_texture
	detached  bool
}

func (pass *currentUnitDrawPass) zeroPass(part *spatialPart, source string, object uint32) bool {
	if part.fixed == nil || len(part.fixed.plan) != 0 {
		return false
	}
	pass.report.ZeroPass = append(pass.report.ZeroPass, ZeroPassGeometry{Source: source, Object: object, Apply: part.fixed.program.apply})
	part.fixed = nil
	return true
}

type fixedReaderInputs struct {
	descriptor nap.NIFTextureDescriptorRaw
	texture    cachedTexture
}

type fixedDrawInputs struct {
	maps        [fixedMaps]fixedReaderInputs
	lights      []fixedLight
	environment *currentOrdinaryGlowEnvironment
	projected   []*nap.CurrentEffectObservation
}

type fixedLight struct {
	vector, ambient, diffuse, specular, attenuation vec3

	axis, cone vec3
}

const (
	fixedDirectional uint8 = iota + 1
	fixedPoint
	fixedSpot
)

func (p *fixedProgram) material() fixedMaterial {
	m := fixedMaterial{apply: p.apply, alpha: p.alpha, base: p.maps[0].present, dark: p.maps[1].present,
		detail: p.maps[2].present, gloss: p.maps[3].present, glow: p.maps[4].present, bump: p.maps[5].present,
		shadow: p.shadow, envmap: p.environment, stages: p.stages, bumpStage: p.bumpStage}
	for slot := 6; slot < fixedMaps; slot++ {
		if p.maps[slot].present {
			m.decals = append(m.decals, slot)
		}
	}
	return m
}

func (p *fixedProgram) uvStream(set uint32) (string, error) {
	switch {
	case p.resident && set < 2:
		return fmt.Sprintf("retained_uv%d", set), nil
	case (p.skin || p.generated || p.particle) && set == 0:
		return "UV", nil
	case p.skin && set < nap.SkinCPUStreamUVSets:
		return [...]string{"UV", "UV2", "CUSTOM1.xy", "CUSTOM2.xy"}[set], nil
	case p.resident || p.skin || p.generated || p.particle:
	default:
		for i, used := range p.uvSets() {
			if used == set && i < 4 {
				return [...]string{"UV2", "CUSTOM1.xy", "CUSTOM2.xy", "vec2(CUSTOM1.z,CUSTOM2.z)"}[i], nil
			}
		}
	}
	return "", &nap.UnsupportedCurrent{Operation: fmt.Sprintf("material reads UV set %d outside its vertex streams", set)}
}

func (p *fixedProgram) uvSets() []uint32 {
	var sets []uint32
	for set := uint32(0); set < 64; set++ {
		for i := range p.maps {
			if p.maps[i].present && p.maps[i].set == set {
				sets = append(sets, set)
				break
			}
		}
	}
	return sets
}

const fixedVertexLibrary = currentNormalUniforms + `uniform float opacity=1.;
uniform vec3 current_emissive;
uniform vec3 current_ambient;
uniform vec3 current_diffuse;
vec3 current_normal(vec3 source_normal) {
    vec3 n=vec3(dot(current_normal_x,source_normal),dot(current_normal_y,source_normal),dot(current_normal_z,source_normal));
    if(current_normalize && dot(n,n)>0.0){n=normalize(n);}
    return n;
}
`

const fixedSecondaryLibrary = `uniform bool current_local_viewer;
uniform vec3 current_specular;
uniform float current_power;
vec3 fixed_highlight(vec3 n,vec3 view_dir,vec3 incoming,vec3 energy) {
    if(dot(n,incoming)<=0.0){return vec3(0.0);}
    vec3 halfway=view_dir+incoming;
    float half_length=length(halfway);
    if(half_length==0.0){return vec3(0.0);}
    return energy*pow(max(0.0,dot(n,halfway/half_length)),current_power);
}
`

func (p *fixedProgram) vertex(pass *fixedPass) (declarations, body string, err error) {
	var decl, code strings.Builder
	decl.WriteString(fixedVertexLibrary)
	interpolation := "varying "
	if p.flat {
		interpolation = "varying flat "
	}
	decl.WriteString(interpolation + "vec4 current_primary0;\n")
	if !p.lit {
		if p.colors {
			code.WriteString("current_primary0=CUSTOM3;\n")
		} else {
			code.WriteString("current_primary0=vec4(1.0);\n")
		}
	} else {
		pick := func(vertex bool, vertexValue, material string) string {
			if vertex {
				return vertexValue
			}
			return material
		}
		if p.lightCount > 0 {
			code.WriteString("vec3 lit_n=current_normal(CUSTOM0.xyz);vec3 lit_p=(MODEL_MATRIX*vec4(VERTEX,1.0)).xyz;")
			if p.mapped {
				decl.WriteString("uniform vec3 fixed_origin;uniform float fixed_scale;")
				code.WriteString("lit_p=(lit_p-fixed_origin)*fixed_scale;")
			}
			code.WriteString("lit_p=vec3(lit_p.x,-lit_p.z,lit_p.y);\n")
		}
		fmt.Fprintf(&code, "vec3 mat_a=%s;vec3 mat_d=%s;vec3 light=%s;\n", pick(p.diffuse, "CUSTOM3.rgb", "current_ambient"),
			pick(p.diffuse, "CUSTOM3.rgb", "current_diffuse"), pick(p.emissive, "CUSTOM3.rgb", "current_emissive"))
		if p.secondary {
			decl.WriteString(fixedSecondaryLibrary)
			decl.WriteString(interpolation + "vec3 current_secondary0;\n")
			code.WriteString("vec3 highlights=vec3(0.0);vec3 eye_delta=current_local_viewer ? CAMERA_POSITION_WORLD-(MODEL_MATRIX*vec4(VERTEX,1.0)).xyz : INV_VIEW_MATRIX[2].xyz;" +
				"vec3 eye_dir=vec3(eye_delta.x,-eye_delta.z,eye_delta.y);if(dot(eye_dir,eye_dir)>0.0){eye_dir=normalize(eye_dir);}\n")
		}
		for i := range p.lightCount {
			fmt.Fprintf(&decl, "uniform vec3 fixed_dir_%[1]d;uniform vec3 fixed_amb_%[1]d;uniform vec3 fixed_dif_%[1]d;", i)
			if p.secondary {
				fmt.Fprintf(&decl, "uniform vec3 fixed_spc_%d;", i)
			}
			direction, scale := fmt.Sprintf("fixed_dir_%d", i), "1.0"
			if p.lights[i] != fixedDirectional {
				fmt.Fprintf(&decl, "uniform vec3 fixed_att_%d;", i)
				fmt.Fprintf(&code, "{vec3 delta=fixed_dir_%[1]d-lit_p;float d=length(delta);if(d<=1.8446743e19){vec3 incoming=d>0.0?delta/d:vec3(0.0);float reach=1.0/(fixed_att_%[1]d.x+fixed_att_%[1]d.y*d+fixed_att_%[1]d.z*d*d);", i)
				direction, scale = "incoming", "reach"
				if p.lights[i] == fixedSpot {

					fmt.Fprintf(&decl, "uniform vec3 fixed_axis_%[1]d;uniform vec3 fixed_cone_%[1]d;", i)
					fmt.Fprintf(&code, "float rho=dot(-fixed_axis_%[1]d,incoming);reach*=rho<=fixed_cone_%[1]d.x?0.0:pow(clamp((rho-fixed_cone_%[1]d.x)/(1.0-fixed_cone_%[1]d.x),0.0,1.0),fixed_cone_%[1]d.y);", i)
				}
			} else {
				code.WriteString("{{")
			}
			fmt.Fprintf(&code, "light+=(mat_a*fixed_amb_%[1]d+mat_d*fixed_dif_%[1]d*max(0.0,dot(lit_n,%[2]s)))*%[3]s;", i, direction, scale)
			if p.secondary {
				fmt.Fprintf(&code, "highlights+=fixed_highlight(lit_n,eye_dir,%s,fixed_spc_%d)*%s;", direction, i, scale)
			}
			code.WriteString("}}\n")
		}
		fmt.Fprintf(&code, "current_primary0=clamp(vec4(light,%s),vec4(0.0),vec4(1.0));\n", pick(p.diffuse, "CUSTOM3.a", "opacity"))
		if p.secondary {
			fmt.Fprintf(&code, "current_secondary0=clamp(%s*highlights,vec3(0.0),vec3(1.0));\n", pick(p.highlight, "CUSTOM3.rgb", "current_specular"))
		}
	}
	sets := map[uint32]bool{}
	for _, stage := range pass.stages {
		switch stage.reader {
		case fixedEnvironment:
			if strings.Contains(decl.String(), "environment_uv") {
				continue
			}
			decl.WriteString(currentEnvironmentVertexDeclarations)
			code.WriteString("{" + currentEnvironmentReflectionVertex + "}\n")
		case fixedShadow:
			decl.WriteString(mapSpatialFogDeclaration)
			code.WriteString("fog_uv=projected_map_fog((MODEL_MATRIX*vec4(VERTEX,1.)).xyz);\n")
		case fixedNoReader:
		default:
			set := p.maps[stage.reader].set
			if sets[set] {
				continue
			}
			sets[set] = true
			stream, err := p.uvStream(set)
			if err != nil {
				return "", "", err
			}
			fmt.Fprintf(&decl, "varying vec2 fixed_uv%d;\n", set)
			fmt.Fprintf(&code, "fixed_uv%d=%s;\n", set, stream)
		}
	}
	body = code.String()
	if p.particle {

		body = strings.ReplaceAll(body, "CUSTOM0.xyz", "vec3(CUSTOM0.x,-CUSTOM0.z,CUSTOM0.y)")
	}
	return decl.String(), body, nil
}

func fixedSampler(name string, m *fixedMap) (string, error) {
	filter, err := spatialFilter(m.filter)
	return fmt.Sprintf("uniform sampler2D %s:%s,%s;\n", name, filter, spatialSamplerWrap(m.clamp)), err
}

func (a fixedArgument) rgb(texel string) string {
	switch a {
	case fixedDiffuse:
		return "current_primary0.rgb"
	case fixedCurrent:
		return "cur.rgb"
	case fixedTexelAlphaRGB:
		return "vec3(" + texel + ".a)"
	}
	return texel + ".rgb"
}

func (a fixedArgument) a(texel string) string {
	switch a {
	case fixedDiffuse:
		return "current_primary0.a"
	case fixedCurrent:
		return "cur.a"
	}
	return texel + ".a"
}

func (op fixedOperation) apply(first, second, texel, one string) string {
	zero := strings.ReplaceAll(one, "1.0", "0.0")
	switch op {
	case fixedSelect2:
		return second
	case fixedModulate:
		return first + "*" + second
	case fixedModulate2X:
		return "min(2.0*" + first + "*" + second + "," + one + ")"
	case fixedAdd:
		return "clamp(" + first + "+" + second + "," + zero + "," + one + ")"
	case fixedBlendTexture:
		return "mix(" + second + "," + first + "," + texel + ".a)"
	case fixedBumpEnvironment, fixedBumpEnvLuminance:
		return "cur.rgb"
	}
	return first
}

func (p *fixedProgram) alphaState(pass *fixedPass) *nap.NIFAlphaPropertyRaw {
	flags := p.alpha
	if !pass.authored {
		flags = flags&^0x1ff | 1 | pass.src<<1 | pass.dst<<5
	}
	return &nap.NIFAlphaPropertyRaw{Flags: flags, Threshold: p.threshold}
}

func (p *fixedProgram) emit(pass *fixedPass) (string, error) {
	declarations, vertex, err := p.vertex(pass)
	if err != nil {
		return "", err
	}
	alpha := p.alphaState(pass)
	mode, tail, err := spatialBlend(alpha)
	if err != nil {
		return "", err
	}
	var decl, body strings.Builder
	declared := map[fixedReader]bool{}
	luminance := ""
	for i, stage := range pass.stages {
		texel := fmt.Sprintf("t%d", i)
		first := !declared[stage.reader]
		declared[stage.reader] = true
		switch stage.reader {
		case fixedNoReader:
			fmt.Fprintf(&body, "vec4 %s=vec4(1.0);", texel)
		case fixedShadow:
			fmt.Fprintf(&body, "vec4 %s=vec4((%s),1.0);", texel, projectedFogSample)
		case fixedEnvironment:
			if first {
				sampler, err := fixedSampler("environment_tex", &p.environmentMap)
				if err != nil {
					return "", err
				}
				decl.WriteString(sampler)
			}
			coordinate := "environment_uv"
			if luminance != "" {
				coordinate = "environment_uv+bump_uv"
			}
			fmt.Fprintf(&body, "vec4 %s=texture(environment_tex,%s);", texel, coordinate)
			if luminance != "" && luminance != "1.0" {
				fmt.Fprintf(&body, "%[1]s.rgb*=%[2]s;", texel, luminance)
			}
		default:
			slot := int(stage.reader)
			m := &p.maps[slot]
			name, reader := fmt.Sprintf("fixed_tex%d", slot), fmt.Sprintf("fixed_map%d", slot)
			uv, transform, err := spatialReaderUVLayout(m.clamp, true, name, reader, fmt.Sprintf("fixed_uv%d", m.set))
			if err != nil {
				return "", err
			}
			if first {
				sampler, err := fixedSampler(name, m)
				if err != nil {
					return "", err
				}
				decl.WriteString(sampler + transform + "\n")
			}
			fmt.Fprintf(&body, "vec4 %s=texture(%s,%s);", texel, name, uv)
		}
		if stage.color == fixedBumpEnvironment || stage.color == fixedBumpEnvLuminance {

			decl.WriteString("uniform vec3 fixed_bump_u;uniform vec3 fixed_bump_v;\n")
			fmt.Fprintf(&body, "vec2 bump_d=(%[1]s.rg*255.0-128.0)/127.0;vec2 bump_uv=vec2(dot(fixed_bump_u.xy,bump_d),dot(fixed_bump_v.xy,bump_d));", texel)
			luminance = "1.0"
			if stage.color == fixedBumpEnvLuminance {
				fmt.Fprintf(&body, "float bump_l=clamp(%s.b*fixed_bump_u.z+fixed_bump_v.z,0.0,1.0);", texel)
				luminance = "bump_l"
			}
		}
		fmt.Fprintf(&body, "cur=vec4(%s,%s);\n",
			stage.color.apply(stage.color1.rgb(texel), stage.color2.rgb(texel), texel, "vec3(1.0)"),
			stage.alpha.apply(stage.alpha1.a(texel), stage.al2.a(texel), texel, "1.0"))
	}
	if p.secondary {
		body.WriteString("cur.rgb=clamp(cur.rgb+current_secondary0,vec3(0.0),vec3(1.0));\n")
	}
	output := "ALBEDO=cur.rgb;" + tail
	if mode == "blend_mix" {
		output = "ALBEDO=display_rgb(cur.rgb);" + tail
	}
	code := fmt.Sprintf("shader_type spatial; render_mode unshaded,%s,%s;\n%s%s%svoid vertex(){\n%s}\nvoid fragment(){vec4 cur=current_primary0;\n%sfloat alpha=cur.a;%s%s}",
		p.raster, mode, spatialDisplayRGB, declarations, decl.String(), vertex, body.String(), spatialAlphaCut(alpha), output)
	for slot := range p.maps {
		if m := &p.maps[slot]; declared[fixedReader(slot)] {
			name := fmt.Sprintf("fixed_tex%d", slot)
			code = spatialMipLevels(code, m.levels, m.mips, int(m.filter), name, name, spatialSamplerWrap(m.clamp))
		}
	}
	if m := &p.environmentMap; declared[fixedEnvironment] {
		code = spatialMipLevels(code, m.levels, m.mips, int(m.filter), "environment_tex", "environment_tex", spatialSamplerWrap(m.clamp))
	}
	return code, nil
}

func fixedSpotCone(state nap.CurrentLightState) (axis, cone vec3, err error) {
	spot, d := state.Value.Spot, state.Direction
	length := math.Sqrt(float64(d.X)*float64(d.X) + float64(d.Y)*float64(d.Y) + float64(d.Z)*float64(d.Z))
	if spot == nil || !(length > 0) || math.IsInf(length, 0) {
		return axis, cone, &nap.UnsupportedCurrent{Operation: "spot light has no cone or direction"}
	}
	phi := float32(float64(math.Float32frombits(0x40490fdb)) * float64(spot[0]) * float64(math.Float32frombits(0x3c360b61)))
	axis = vec3{float32(float64(d.X) / length), float32(float64(d.Y) / length), float32(float64(d.Z) / length)}
	return axis, vec3{float32(math.Cos(float64(phi) * .5)), spot[1], 0}, nil
}

func (c currentDrawContext) fixedLights(inputs currentRigidDrawOperands, p *fixedProgram) ([]fixedLight, error) {
	bindings, err := inputs.LightBindings()
	if err != nil {
		return nil, err
	}
	var lights []fixedLight
	rig := currentRigidLight{specularProgram: true}
	for _, bound := range bindings {
		if err := bound.Admit(); err != nil {
			return nil, err
		}
		if len(lights) == len(p.lights) {
			break
		}
		energy, err := rig.fixedFunctionBoundLight(bound)
		if err != nil {
			return nil, err
		}
		kind, light := fixedDirectional, fixedLight{}
		var vector [3]float32
		switch bound.Kind {
		case nap.DynamicPointLight, nap.DynamicSpotLight:
			at, attenuation := bound.State.Position, bound.State.Value.Attenuation
			kind, vector = fixedPoint, [3]float32{at.X, at.Y, at.Z}
			p.mapped = c.space.kind == currentDrawMap
			light.attenuation = vec3{attenuation[0], attenuation[1], attenuation[2]}
			if attenuation == ([3]float32{}) {
				return nil, &nap.UnsupportedCurrent{Operation: "point light has no attenuation"}
			}
			if bound.Kind == nap.DynamicSpotLight {
				kind = fixedSpot
				if light.axis, light.cone, err = fixedSpotCone(bound.State); err != nil {
					return nil, err
				}
			}
		case nap.DynamicAmbientLight, nap.DynamicDirectionalLight:
			if vector, err = incomingRigidLight(bound.Kind, energy); err != nil {
				return nil, err
			}
		default:
			return nil, &nap.UnsupportedCurrent{Operation: "fixed-function light " + string(bound.Kind)}
		}
		light.vector = vec3{vector[0], vector[1], vector[2]}
		if energy.Enabled {
			light.ambient = vec3{energy.Ambient[0], energy.Ambient[1], energy.Ambient[2]}
			light.diffuse = vec3{energy.Diffuse[0], energy.Diffuse[1], energy.Diffuse[2]}
			light.specular = vec3{energy.Specular[0], energy.Specular[1], energy.Specular[2]}
		}
		p.lights[len(lights)] = kind
		lights = append(lights, light)
	}
	p.lightCount = len(lights)
	return lights, nil
}

func (c currentDrawContext) fixedMapTexture(pool *GeometryResidency, shape *nap.RestShape, source string, slot int) (cachedTexture, error) {
	texture, known, err := shape.Texturing.Textures[slot].ObserveCurrentSourceTexture()
	if err != nil {
		return cachedTexture{}, err
	}
	if known {
		if texture == nil {
			return cachedTexture{}, nil
		}
		if resident, err := pool.currentSourceTextureLease(texture); slot == 5 && err == nil && sourceTextureBumpFormat(resident.rendererFormat) {

			return resident.cachedUpload(SceneTexture{}), nil
		}
		return currentOrdinaryEnvironmentTexture(pool, texture)
	}
	if slot >= len(shape.TextureFiles) || shape.TextureFiles[slot] == "" {
		return cachedTexture{}, nil
	}
	return c.window.loadModelTexture(source, shape.TextureFiles[slot])
}

func (c currentDrawContext) fixedInputs(pool *GeometryResidency, inputs currentRigidDrawOperands, shape *nap.RestShape, source string, particle bool) (fixedProgram, fixedDrawInputs, error) {
	p := fixedProgram{apply: 2, lit: true, bumpStage: fixedBumpEnvLuminance, clipped: c.sourceClip != nil, deferAlpha: c.deferAlpha, particle: particle}
	var in fixedDrawInputs
	var err error
	if p.raster, err = spatialBodyRaster(shape, false); err != nil {
		return p, in, &nap.UnsupportedCurrent{Operation: "material: " + err.Error()}
	}
	if shape.Alpha != nil {
		p.alpha, p.threshold = shape.Alpha.Flags, shape.Alpha.Threshold
	}
	caps, err := c.window.ObserveSourceDeviceCapabilities()
	if err != nil {
		return p, in, err
	}
	if err = caps.Validate(); err != nil {
		return p, in, err
	}
	p.stages = int(min(caps.MaxTextureBlendStages, caps.MaxSimultaneousTextures))
	if shape.Texturing != nil {
		p.apply = shape.Texturing.ApplyMode
		for slot := range min(len(shape.Texturing.Textures), fixedMaps) {
			descriptor := shape.Texturing.Textures[slot]
			if !descriptor.Enabled {
				continue
			}
			texture, err := c.fixedMapTexture(pool, shape, source, slot)
			if err != nil {
				return p, in, err
			}
			if texture.ref == nil {
				continue
			}
			m := fixedTextureMap(descriptor, len(shape.Data.UVSets), texture)
			if !m.present {
				continue
			}
			in.maps[slot] = fixedReaderInputs{descriptor, texture}
			p.maps[slot] = m
		}
	}
	vertex := nap.VertexColorMode{Light: 1}
	if shape.Raster.Vertex != nil {
		vertex = *shape.Raster.Vertex
	}
	p.colors = particle || len(shape.Data.VertexColors) != 0 && len(shape.Data.VertexColors) == len(shape.Positions)
	p.lit = !(p.maps[0].present && p.apply == 0) && !(vertex.Light == 0 && vertex.Vertex == 1)
	state := c.window.OrdinaryLightingState()
	colorSource := p.colors && (!state.Observed || state.ColorVertex)
	p.emissive = p.lit && colorSource && vertex.Vertex == 1
	p.diffuse = p.lit && colorSource && vertex.Vertex == 2
	if c.lightlessColor.valid {
		if !p.lit || !p.colors || !p.maps[0].present || vertex.Light != 0 || p.apply != 2 {
			return p, in, errors.New("fixed material lost its LIGHT0 color declaration or BASE")
		}
		p.diffuse = c.lightlessColor.diffuseColor0
	}
	if p.lit && vertex.Light != 0 {
		if in.lights, err = c.fixedLights(inputs, &p); err != nil {
			return p, in, err
		}
		p.secondary = shape.Specular != nil && shape.Specular.Flags&1 != 0 && p.lightCount > 0
		p.highlight = p.secondary && colorSource && state.Observed && state.SpecularMaterialSource == 1
	}
	if in.projected, err = inputs.ProjectedEffects(); err != nil {
		return p, in, err
	}
	if len(in.projected) > 1 {
		return p, in, &nap.UnsupportedCurrent{Operation: "a second projected texture"}
	}
	p.shadow = len(in.projected) != 0 || c.plotFog != nil || c.space.kind != currentDrawSourceWorld
	effect, err := inputs.Environment()
	if err != nil {
		return p, in, err
	}
	if in.environment, err = prepareCurrentOrdinaryGlowEnvironment(pool, effect); err != nil {
		return p, in, err
	}
	if e := in.environment; e != nil {
		p.environment = true
		p.environmentMap = fixedMap{present: true, filter: e.sampler.Filter, clamp: e.sampler.Clamp,
			levels: len(e.texture.levels), mips: e.texture.mipCount}
	}
	return p, in, nil
}

func (c currentDrawContext) bindFixedMaterial(inputs currentRigidDrawOperands, shape *nap.RestShape, source string, part *spatialPart, class int32, unit bool) (cachedTexture, error) {
	var none cachedTexture
	access, err := c.window.drawAccess()
	if err != nil {
		return none, err
	}
	target, err := access.contourBaseTarget(c.parent, c.displayProfile)
	if err != nil {
		return none, err
	}
	if !target.domain && c.target.owner != nil {
		target = c.target
	}
	pool, err := access.sharedGeometry()
	if err != nil {
		return none, err
	}

	if c.prepareMaps != nil {
		if err = c.prepareMaps(); err != nil {
			return none, err
		}
	}
	p, in, err := c.fixedInputs(pool, inputs, shape, source, part.currentParticle != nil)
	if err != nil {
		return none, err
	}
	p.class, p.unitLayer = class, unit
	p.flat = shape.Raster.Flat
	skin := part.currentSkin
	generated, _ := inputs.(*nap.CurrentGeneratedGeometryDrawObservation)
	world, err := inputs.DrawTransform()
	if err != nil {
		return none, err
	}
	modelWorld, err := inputs.DrawWorld()
	if err != nil {
		return none, err
	}
	p.skin, p.generated = skin != nil, generated != nil
	if p.flat && (p.generated || p.particle || p.skin) {
		return none, &nap.UnsupportedCurrent{Operation: "flat color requires a qualified vertex stream for this material"}
	}
	var resident nap.GeometryResident
	var contour *residentGeometry
	if generated != nil {
		if err = c.window.prepareCurrentGeneratedGeometry(generated, part); err != nil {
			return none, err
		}
	} else if skin == nil && !p.particle {
		if row, ok := inputs.(currentContourRigidOperands); ok {
			if contour, err = row.prepareContourType1Resident(); err != nil {
				return none, err
			}
			resident = contour
		} else {
			resident, _ = rigidMeshBinding(shape.CurrentGeometryData())
		}
		p.resident = resident != nil
	}
	detached := false
	shared, _ := resident.(*residentGeometry)
	if sets := p.uvSets(); p.resident && (p.flat && (shared == nil || !shared.flatTopology) || len(sets) != 0 && sets[len(sets)-1] > 1) {
		p.resident, resident, contour, detached = false, nil, nil, true
	}

	previous := part.fixed
	if previous == nil || previous.program != p || part.renderLayer != c.rigidLayer(unit, false) || part.mesh == nil || p.resident && part.resident == nil ||
		part.displayTarget != target && target.owner != nil {
		next, err := c.compileFixedMaterial(p)
		if err != nil {
			return none, err
		}
		next.detached = detached
		if part.mesh != nil || part.node != nil {
			switch {
			case skin != nil:
				c.window.releaseCurrentSkinBinding(part)
			case generated != nil:
				c.window.releaseCurrentGeneratedBinding(part)
			case p.particle:
				c.window.releaseCurrentParticleBinding(part)
			default:
				c.window.releaseCurrentPart(part)
			}
		}
		if len(next.plan) == 0 {
			part.fixed = next
			return none, nil
		}
		if err = c.createFixedMaterial(part, next, shape, target, class, unit, skin, resident, contour, world); err != nil {
			return none, err
		}
	} else {
		if skin != nil && !skin.sameNative(part.mesh) || generated != nil && (part.currentGenerated == nil || !part.currentGenerated.sameNative(part.mesh)) ||
			p.particle && !part.currentParticle.sameNative(part.mesh) {
			return none, errors.New("fixed-function draw lost its vertex buffer")
		}
		if part.resident != nil && (resident != part.resident.resource || !part.resident.resource.GeometryReady() || !part.resident.resource.sameNativeData(part)) {
			return none, errors.New("fixed-function draw lost its shared geometry")
		}
		if err = previous.refreshVertices(part, shape); err != nil {
			return none, err
		}
	}
	c.invalidateUntrackedCurrentLight(false)
	if err = c.publishFixedMaterial(part, shape, &in, modelWorld, pool); err != nil {
		return none, err
	}
	if !p.particle {
		if err = c.publishTransform(part, world); err != nil {
			return none, err
		}
	} else if c.target.owner == nil && target.owner != nil {
		if err = c.window.commitSpatialPartTarget(part); err != nil {
			return none, err
		}
	}
	s := scene{w: c.window}
	if c.sourceClip != nil {
		c.sourceClip.publish(&s, part)
	}
	if !part.visible {
		s.set(part.node, "set_visible", true)
		part.visible = s.err == nil
	}
	return in.maps[0].texture, s.err
}

func (c currentDrawContext) compileFixedMaterial(p fixedProgram) (*fixedMaterialPasses, error) {
	m := p.material()
	f := &fixedMaterialPasses{program: p, plan: m.passes(), values: map[fixedUniform]any{}, textures: map[fixedUniform]*C.x5_texture{}}
	if len(f.plan) == 0 && !m.emptyReplace() {
		return nil, errors.New("contributing fixed material yielded no render pass")
	}
	for i := range f.plan {
		code, err := p.emit(&f.plan[i])
		if err != nil {
			return nil, &refusedMaterial{nap.UnsupportedCurrent{Operation: "material: " + err.Error()}}
		}
		if c.sourceClip != nil {
			if code, err = c.window.shaderText.clipProgram(*c.sourceClip, code); err != nil {
				return nil, err
			}
		}
		if err = c.window.checkSpatialMaterialBudget(code); err != nil {
			return nil, err
		}
		f.codes = append(f.codes, code)
	}
	return f, nil
}

func (c currentDrawContext) createFixedMaterial(part *spatialPart, f *fixedMaterialPasses, shape *nap.RestShape, target spatialTargetBorrow, class int32, unit bool,
	skin *currentOrdinarySkinSlot, resident nap.GeometryResident, contour *residentGeometry, world [12]float64) error {
	p := &f.program
	prepared := spatialPart{fixed: f, renderLayer: c.rigidLayer(unit, false), bodyClass: int(class), deferAlpha: c.deferAlpha}
	root := c.parent
	if unit {
		root = c.unitParent
	}
	if p.generated {
		carryCurrentGeneratedStorage(&prepared, part)
	} else if p.particle {
		prepared.currentParticle, prepared.points, prepared.normalSource, prepared.colors = part.currentParticle, part.points, part.normalSource, part.colors
		prepared.currentParticleUV, prepared.indices, prepared.currentParticleReport = part.currentParticleUV, part.indices, part.currentParticleReport
	} else if skin != nil {
		prepared.currentSkin, prepared.points, prepared.normalSource = skin, skin.points, skin.normalInput
		if p.colors && len(skin.colors) == len(skin.points) {
			prepared.colors = skin.colors
		}
	} else {
		p.packVertices(&prepared, shape)
		if p.flat && resident == nil {
			actual, err := c.window.RendererIdentity()
			if err != nil {
				return err
			}
			topology := shape.Data
			if data := shape.CurrentGeometryData(); data != nil {
				topology = data.Value()
			}
			if len(topology.Vertices) != len(prepared.points) {
				return fmt.Errorf("flat geometry %q (%d) lost its vertex/index correspondence: %d topology vertices, %d draw points, %d projection vertices", shape.Name, shape.Object, len(topology.Vertices), len(prepared.points), len(shape.Data.Vertices))
			}
			prepared.indices, err = actual.currentSharedUploadIndices(topology)
			if err != nil {
				return err
			}
		}
		if resident != nil {
			prepared.resident = &residentSpatial{transform: world}
			if contour != nil {
				prepared.resident.resource, prepared.resident.contourType1 = contour, true
			}
		} else if err := p.packUVSets(&prepared, shape); err != nil {
			return err
		}
	}
	part.rigidPose.releaseRow()
	*part = prepared
	if err := c.window.createSpatialPartUnderTarget(root, target, shape, part, cachedTexture{}, f.codes[0], -1); err != nil {
		return err
	}
	part.currentColorCode = f.codes[0]
	s := scene{w: c.window}
	previous := part.material
	f.materials = append(f.materials[:0], part.material)
	for i := range f.plan {
		if i > 0 {
			material, err := c.window.newFixedPass(part, f.codes[i], target, p.alphaState(&f.plan[i]))
			if err != nil {
				return err
			}
			f.materials = append(f.materials, material)
			if class != 0 {
				s.set(material, "set_render_priority", worldBodyPriorityMode(shape, int(class), c.deferAlpha))
			}
			s.set(previous, "set_next_pass", material)
			previous = material
		}
		for _, stage := range f.plan[i].stages {
			if stage.reader == fixedShadow {
				f.shadow = f.materials[i]
			}
		}
	}
	return s.err
}

func (p *fixedProgram) packVertices(part *spatialPart, shape *nap.RestShape) {
	part.points = make([][3]float32, len(shape.Positions))
	part.normalSource = make([][3]float32, len(shape.Positions))
	for i, v := range shape.Positions {
		part.points[i] = [3]float32{v.X, v.Z, -v.Y}
	}
	for i, n := range shape.Data.Normals[:min(len(shape.Data.Normals), len(shape.Positions))] {
		part.normalSource[i] = [3]float32{n.X, n.Y, n.Z}
	}
	if p.colors {
		part.colors = make([][4]byte, len(shape.Positions))
		for i, color := range shape.Data.VertexColors {
			part.colors[i] = packedCityColor(color)
		}
	}
}

func (p *fixedProgram) packUVSets(part *spatialPart, shape *nap.RestShape) error {
	for i, set := range p.uvSets() {
		values := shape.Data.UVSets[set]
		if len(values) != len(shape.Positions) {
			return errors.New("material UV set does not match its vertices")
		}
		if i == 0 {
			index := set
			part.auxUVSet, part.auxUV = &index, make([][2]float32, len(values))
			for k, uv := range values {
				part.auxUV[k] = [2]float32{uv.X, uv.Y}
			}
			continue
		}
		if i == 3 {
			for k, uv := range values {
				part.tangentSource[k][2], part.binormalSource[k][2] = uv.X, uv.Y
			}
			break
		}
		stream := make([][3]float32, len(values))
		for k, uv := range values {
			stream[k] = [3]float32{uv.X, uv.Y}
		}
		if i == 1 {
			part.tangentSource = stream
		} else {
			part.binormalSource = stream
		}
	}
	return nil
}

func changedVertices(shape *nap.RestShape, part *spatialPart) bool {
	data := shape.CurrentGeometryData()
	if !data.ModifiedStreams() {
		return false
	}
	return needsRigidUpload(data) && currentDefaultMaterial(shape) &&
		part.currentSkin == nil && part.currentGenerated == nil && part.currentParticle == nil
}

func (f *fixedMaterialPasses) refreshVertices(part *spatialPart, shape *nap.RestShape) error {
	if part.resident != nil || !changedVertices(shape, part) {
		return nil
	}
	var next spatialPart
	f.program.packVertices(&next, shape)
	if err := f.program.packUVSets(&next, shape); err != nil {
		return err
	}
	if slices.Equal(next.points, part.points) && slices.Equal(next.normalSource, part.normalSource) && slices.Equal(next.auxUV, part.auxUV) &&
		slices.Equal(next.tangentSource, part.tangentSource) && slices.Equal(next.binormalSource, part.binormalSource) {
		return nil
	}
	if len(next.points) != len(part.points) {
		return errors.New("changed vertices do not match their buffer")
	}
	part.points, part.normalSource, part.auxUV = next.points, next.normalSource, next.auxUV
	part.tangentSource, part.binormalSource, part.colors = next.tangentSource, next.binormalSource, next.colors
	var e C.x5_win_error
	if C.x5_unit_mesh_deformed_update(part.mesh, floats(part.points), nil, floats(part.auxUV), floats(part.normalSource), floats(part.tangentSource),
		floats(part.binormalSource), (*C.uint8_t)(unsafe.Pointer(unsafe.SliceData(part.colors))), C.size_t(len(part.points)), &e) == 0 {
		return errors.New(C.GoString(&e.text[0]))
	}
	return nil
}

func floats[T [2]float32 | [3]float32](values []T) *C.float {
	return (*C.float)(unsafe.Pointer(unsafe.SliceData(values)))
}

func (w *Window) newFixedPass(part *spatialPart, code string, target spatialTargetBorrow, alpha *nap.NIFAlphaPropertyRaw) (nodeRef, error) {
	mode, _, err := spatialBlend(alpha)
	if err != nil {
		return nil, err
	}
	if mode == "blend_mix" || !target.domain || target.profile != sourceDisplayMIXTypedADD {
		return w.newSpatialMaterial(part, code)
	}
	code = part.retainedShader(code)
	if err = checkSpatialWeightedCode(code, alpha); err != nil {
		return nil, err
	}
	if err = w.checkSpatialMaterialBudget(code); err != nil {
		return nil, err
	}
	text := C.CString(code)
	defer C.free(unsafe.Pointer(text))
	var failure C.x5_win_error
	material := C.x5_unit_mesh_new_material_typed(part.mesh, text, C.X5_SPATIAL_PROGRAM_WEIGHTED, &failure)
	if material == nil {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	return nodeRef(material), nil
}

func (f *fixedMaterialPasses) weighted() bool {
	mode, _, err := spatialBlend(f.program.alphaState(&f.plan[0]))
	return err == nil && mode != "blend_mix"
}

func (f *fixedMaterialPasses) write(s *scene, pass int, name string, value any) {
	key := fixedUniform{pass, name}
	if old, ok := f.values[key]; ok && old == value {
		return
	}
	delete(f.values, key)
	s.set(f.materials[pass], "set_shader_parameter", name, value)
	if s.err == nil {
		f.values[key] = value
	}
}

func (f *fixedMaterialPasses) bind(part *spatialPart, pass int, name string, texture cachedTexture) error {
	key := fixedUniform{pass, name}
	if f.textures[key] == texture.ref {
		return nil
	}
	delete(f.textures, key)
	if err := bindSpatialMaterialTexture(part, f.materials[pass], name, name, texture); err != nil {
		return err
	}
	f.textures[key] = texture.ref
	return nil
}

func fixedUVRows(d nap.NIFTextureDescriptorRaw) (vec3, vec3, error) {
	if a, b, err := currentSpatialUVRows(d); err == nil {
		return a, b, nil
	}
	return uvRows(d.Transform)
}

func (c currentDrawContext) publishFixedMaterial(part *spatialPart, shape *nap.RestShape, in *fixedDrawInputs, world lsystem.DefinitionTransform, pool *GeometryResidency) error {
	f := part.fixed
	p := &f.program
	s := scene{w: c.window}
	rows, normalize, err := nap.FixedFunctionNormalRows(world)
	if err != nil {
		return err
	}
	material := nap.NIFMaterialPropertyRaw{Ambient: nap.NIFVec3{X: 1, Y: 1, Z: 1}, Diffuse: nap.NIFVec3{X: 1, Y: 1, Z: 1}, Glossiness: 10, Alpha: 1}
	if shape.Material != nil {
		material = *shape.Material
	}
	state := c.window.OrdinaryLightingState()
	color := func(v nap.NIFVec3) vec3 { return vec3{X: v.X, Y: v.Y, Z: v.Z} }
	for i := range f.plan {
		environment := false
		for _, stage := range f.plan[i].stages {
			switch slot := int(stage.reader); {
			case stage.reader == fixedEnvironment:
				environment = true
				if err := f.bind(part, i, "environment_tex", in.environment.texture); err != nil {
					return err
				}
				f.write(&s, i, "environment_u", color(in.environment.u))
				f.write(&s, i, "environment_v", color(in.environment.v))
			case slot >= 0:
				if err := f.bind(part, i, fmt.Sprintf("fixed_tex%d", slot), in.maps[slot].texture); err != nil {
					return err
				}
				a, b, err := fixedUVRows(in.maps[slot].descriptor)
				if err != nil {
					return err
				}
				f.write(&s, i, fmt.Sprintf("fixed_map%d_uv_x", slot), a)
				f.write(&s, i, fmt.Sprintf("fixed_map%d_uv_y", slot), b)
				if slot == 5 {
					m, luma := shape.Texturing.BumpMapMatrix, shape.Texturing.EnvMapLumaBias
					f.write(&s, i, "fixed_bump_u", vec3{X: m.X, Y: m.Z, Z: luma.X})
					f.write(&s, i, "fixed_bump_v", vec3{X: m.Y, Y: m.W, Z: luma.Y})
				}
			}
		}
		if p.mapped {
			extent, shift := c.space.extent, c.space.shift
			f.write(&s, i, "fixed_origin", vec3{X: float32(extent.X)/2 + shift.X, Y: shift.Y, Z: float32(extent.Y)/2 + shift.Z})
			f.write(&s, i, "fixed_scale", float64(c.space.plot))
		}
		if p.lit && p.lightCount > 0 || environment {
			for k, name := range [...]string{"current_normal_x", "current_normal_y", "current_normal_z"} {
				f.write(&s, i, name, vec3{X: rows[k][0], Y: rows[k][1], Z: rows[k][2]})
			}
			f.write(&s, i, "current_normalize", normalize)
		}
		f.write(&s, i, "opacity", float64(material.Alpha))
		f.write(&s, i, "current_emissive", color(material.Emissive))
		f.write(&s, i, "current_ambient", color(material.Ambient))
		f.write(&s, i, "current_diffuse", color(material.Diffuse))
		if p.secondary {
			f.write(&s, i, "current_specular", color(material.Specular))
			f.write(&s, i, "current_power", float64(material.Glossiness))
			f.write(&s, i, "current_local_viewer", !state.Observed || state.LocalViewer)
		}
		for k := range in.lights {
			light := &in.lights[k]
			f.write(&s, i, fmt.Sprintf("fixed_dir_%d", k), light.vector)
			f.write(&s, i, fmt.Sprintf("fixed_amb_%d", k), light.ambient)
			f.write(&s, i, fmt.Sprintf("fixed_dif_%d", k), light.diffuse)
			if p.secondary {
				f.write(&s, i, fmt.Sprintf("fixed_spc_%d", k), light.specular)
			}
			if p.lights[k] != fixedDirectional {
				f.write(&s, i, fmt.Sprintf("fixed_att_%d", k), light.attenuation)
			}
			if p.lights[k] == fixedSpot {
				f.write(&s, i, fmt.Sprintf("fixed_axis_%d", k), light.axis)
				f.write(&s, i, fmt.Sprintf("fixed_cone_%d", k), light.cone)
			}
		}
		if s.err != nil {
			return s.err
		}
	}
	if !p.shadow {
		return nil
	}
	frame := c.space.textureFrame()
	if len(in.projected) == 1 {
		return pool.bindCurrentType1Texture(part, in.projected[0], frame)
	}
	if c.plotFog != nil {
		return c.window.bindCurrentMapTextureMaterial(part, &c.plotFog.currentMapTextureMaterial, frame)
	}
	return c.window.bindCurrentMapTextureMaterial(part, &currentMapTextureMaterial{pool: pool, frame: frame}, frame)
}

func fixedFallback(shape *nap.RestShape, part *spatialPart, err error) bool {
	var unsupported *nap.UnsupportedCurrent
	return errors.As(err, &unsupported) && part != nil && currentDefaultMaterial(shape) && shape.SkinIssue == "" &&
		part.currentParticle == nil && part.currentProgram == nil
}
