//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/silvestris"
)

const currentFlagEffectSHA = nap.CurrentFlagEffectSHA

type currentFlagProgram struct {
	selection nap.CurrentShaderSelection
	material  currentFlagMaterialKey
	gloss     bool

	worldViewParameter int
	worldViewTable     fxscan.D3D9ConstantTable
	worldParameter     int
	worldTable         fxscan.D3D9ConstantTable
	lightParameters    [3]int
	lightTables        [3]fxscan.D3D9ConstantTable
}

type currentFlagMaterialKey struct {
	levels              [6]int
	raster, mode, blend string
}

var currentFlagMaps = [...]int{2, 6, 7, 0}
var currentFlagSamplers = [...]string{"flag_icon", "flag_front", "flag_back", "albedo_tex"}

func currentFlagSamplerProfile(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload) error {
	return currentUnitSamplerProfiles(effect, technique, pass, pixel, []currentSamplerBinding{
		{"detail", -1, 3}, {"decal", 0, 1}, {"decal", 1, 3}, {"base", -1, 1},
	})
}

func currentFlagTechniqueProfile(t *nap.CurrentShaderTechnique) (*currentFlagProgram, error) {
	return currentFlagTechniqueProfileObserved(t, nil)
}

func currentFlagTechniqueProfileObserved(t *nap.CurrentShaderTechnique, observe currentFlagDrawObserver) (*currentFlagProgram, error) {
	if t == nil {
		return nil, unboundCurrentFlag("requires the qualified complete Flag effect and one actual selected pass")
	}
	source := t.Source()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "technique-source", Fields: map[string]any{"Source": source}})
	}
	if source.EffectSHA256 != currentFlagEffectSHA {
		return nil, unboundCurrentFlag("requires the qualified complete Flag effect and one actual selected pass")
	}
	count := t.PassCount()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "technique-pass-count", Fields: map[string]any{"Count": count}})
	}
	if count != 1 {
		return nil, unboundCurrentFlag("requires the qualified complete Flag effect and one actual selected pass")
	}
	vs, ps, err := t.PassPrograms(0)
	if observe != nil {
		fields := map[string]any{"VertexPresent": vs != nil, "PixelPresent": ps != nil}
		if vs != nil {
			fields["VertexSHA256"], fields["VertexProfile"] = vs.SHA256, vs.ShaderProfile
		}
		if ps != nil {
			fields["PixelSHA256"], fields["PixelProfile"] = ps.SHA256, ps.ShaderProfile
		}
		observe(currentFlagDrawEvent{Stage: "technique-programs", Fields: fields, Error: err})
	}
	if err != nil {
		return nil, err
	}
	gloss, err := currentFlagStagePair(vs, ps)
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "technique-profile", Fields: map[string]any{"Gloss": gloss}, Error: err})
	}
	if err != nil {
		return nil, err
	}
	effect, ordinal := t.Compiled()
	if effect == nil || ordinal < 0 || ordinal >= len(effect.Techniques) {
		return nil, errors.New("selected Flag lost its compiled effect")
	}
	states := effect.Techniques[ordinal].Passes[0].States
	if len(states) != 2 || states[0].Operation != 146 || states[1].Operation != 147 {
		return nil, unboundCurrentFlag("requires the qualified ordered VS/PS pass without additional state")
	}
	profile := &currentFlagProgram{gloss: gloss}
	if gloss {
		if err := profile.readGlossParameters(effect, vs); err != nil {
			return nil, err
		}
		if err := currentFlagGlossSamplerProfile(effect, ordinal, 0, ps); err != nil {
			return nil, err
		}
	} else if err := currentFlagSamplerProfile(effect, ordinal, 0, ps); err != nil {
		return nil, err
	}
	return profile, nil
}

func currentFlagSelection(selection nap.CurrentShaderSelection) (*currentFlagProgram, error) {
	return currentFlagSelectionObserved(selection, nil)
}

func currentFlagSelectionObserved(selection nap.CurrentShaderSelection, observe currentFlagDrawObserver) (*currentFlagProgram, error) {
	if !selection.Initialized || selection.Shader == nil || selection.Technique == nil || selection.Declaration == nil {
		return nil, unboundCurrentFlag("requires its completed actual shader selection and declaration")
	}
	profile, err := currentFlagTechniqueProfileObserved(selection.Technique, observe)
	if err != nil {
		return nil, err
	}
	if selection.Palette != (nap.CurrentShaderPalette{}) || !selection.UsesRenderState || selection.UsesLightState {
		return nil, unboundCurrentFlag("requires its actual non-palette program and inherited Ni render state")
	}
	layout, stride, err := selection.Declaration.Layout()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "declaration-layout", Fields: map[string]any{"Layout": layout, "Stride": stride}, Error: err})
	}
	if err != nil {
		return nil, err
	}
	elements := selection.Declaration.Elements()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "declaration-elements", Fields: map[string]any{"Elements": elements}})
	}
	if profile.gloss {
		if stride != 32 || len(elements) != 3 ||
			elements[0] != (nap.CurrentShaderVertexElement{Semantic: 0, Type: 2, Usage: 0}) ||
			elements[1] != (nap.CurrentShaderVertexElement{Semantic: 3, Type: 2, Usage: 3}) ||
			elements[2] != (nap.CurrentShaderVertexElement{Semantic: 5, Type: 1, Usage: 5}) {
			return nil, unboundCurrentFlag("Gloss requires the selected POSITION0/FLOAT3, NORMAL0/FLOAT3 and TEXCOORD0/FLOAT2 declaration")
		}
	} else if stride != 20 || len(elements) != 2 ||
		elements[0] != (nap.CurrentShaderVertexElement{Semantic: 0, Type: 2, Usage: 0}) ||
		elements[1] != (nap.CurrentShaderVertexElement{Semantic: 5, Type: 1, Usage: 5}) {
		return nil, unboundCurrentFlag("requires the selected POSITION0/FLOAT3 and TEXCOORD0/FLOAT2 declaration")
	}
	profile.selection = selection
	return profile, nil
}

func currentFlagMaterialSource(sh *nap.RestShape) (currentFlagMaterialKey, error) {
	return currentFlagProfileMaterialSource(sh, false)
}

func currentFlagProfileMaterialSource(sh *nap.RestShape, gloss bool) (currentFlagMaterialKey, error) {
	var key currentFlagMaterialKey
	shader := "TFlagShader_2TPP"
	if gloss {
		shader = "TFlagGloss"
	}
	if sh == nil || sh.Shader != shader || sh.Texturing == nil {
		return key, unboundCurrentFlag("requires its physical Map bank")
	}
	if len(sh.Data.UVSets) == 0 || len(sh.Data.UVSets[0]) != int(sh.Data.VertexCount) || sh.Data.VertexCount == 0 {
		return key, unboundCurrentFlag("requires the actual complete TEXCOORD0 stream")
	}
	var err error
	key.raster, err = spatialBodyRaster(sh, false)
	if err != nil {
		return key, err
	}
	key.mode, key.blend, err = spatialBlend(sh.Alpha)
	if err != nil {
		return key, err
	}
	if key.blend == "" {
		key.blend = "ALPHA=1.;"
	}
	return key, nil
}

func (p *GeometryResidency) currentFlagInputs(shape *nap.RestShape) (currentFlagMaterialKey, [4]cachedTexture, error) {
	key, inputs, err := p.currentFlagProfileInputs(shape, &currentFlagProgram{})
	var textures [4]cachedTexture
	copy(textures[:], inputs[:])
	return key, textures, err
}

func (p *GeometryResidency) currentFlagProfileInputs(shape *nap.RestShape, profile *currentFlagProgram) (currentFlagMaterialKey, [6]cachedTexture, error) {
	var textures [6]cachedTexture
	key, err := currentFlagProfileMaterialSource(shape, profile.gloss)
	if err != nil {
		return key, textures, err
	}
	maps, _ := profile.bindings()
	for sampler, slot := range maps {
		var texture cachedTexture
		if slot < len(shape.Texturing.Textures) && shape.Texturing.Textures[slot].Enabled {
			if texture, err = p.currentUnitTexture(shape, slot); err != nil {
				return key, textures, err
			}
		}
		if texture.ref == nil {
			if p == nil {
				return key, textures, unboundCurrentFlag(fmt.Sprintf("Map%d is an actual NULL SourceTexture without a renderer", slot))
			}
			if texture, err = p.w.sampledTexture(texture); err != nil {
				return key, textures, err
			}
		}

		key.levels[sampler] = len(texture.levels)
		textures[sampler] = texture
	}
	return key, textures, nil
}

func (p *currentUnitProgram) validateFlagSelection(source string, shape *nap.RestShape) error {
	if shape == nil || source != p.source || shape.Shader != p.shader || p.flag == nil {
		return errors.New("Flag changed its retained source/program")
	}
	selection, selected := shape.CurrentShaderSelection()
	if !selected || selection != p.flag.selection {
		return unboundCurrentFlag("changed its actual selected shader/declaration before retirement")
	}
	return nil
}

func (p *currentUnitProgram) validateFlagMaterial(key currentFlagMaterialKey) error {
	if key != p.flag.material {
		return unboundCurrentFlag(fmt.Sprintf("retained flag material differs from the selected input: %+v -> %+v", p.flag.material, key))
	}
	return nil
}

func (profile *currentFlagProgram) withMaterial(key currentFlagMaterialKey) *currentFlagProgram {
	variant := *profile
	variant.material = key
	return &variant
}

func (p *currentUnitProgram) validateFlagSamplerChange(key currentFlagMaterialKey) error {
	compatible := p.flag.material
	compatible.levels = key.levels
	if compatible != key {
		return p.validateFlagMaterial(key)
	}
	return nil
}

func (p *currentUnitProgram) validateFlag(source string, shape *nap.RestShape) error {
	_, err := p.validatedFlagInputs(source, shape)
	return err
}

func (p *currentUnitProgram) validatedFlagInputs(source string, shape *nap.RestShape) ([6]cachedTexture, error) {
	if err := p.validateFlagSelection(source, shape); err != nil {
		return [6]cachedTexture{}, err
	}
	key, textures, err := p.pool.currentFlagProfileInputs(shape, p.flag)
	if err != nil {
		return textures, err
	}
	return textures, p.validateFlagMaterial(key)
}

func (w *Window) selectCurrentFlagDrawProgram(source string, shape *nap.RestShape, previous *currentUnitProgram) (*currentUnitProgram, error) {
	return w.selectCurrentFlagDrawProgramObserved(source, shape, previous, nil)
}

func (w *Window) selectCurrentFlagDrawProgramObserved(source string, shape *nap.RestShape, previous *currentUnitProgram, observe currentFlagDrawObserver) (result *currentUnitProgram, drawErr error) {
	if observe != nil {
		defer func() {
			observe(currentFlagDrawEvent{Stage: "selector-result", Fields: map[string]any{
				"ProgramPresent": result != nil, "ProgramID": fmt.Sprintf("%p", result),
				"Ready": result != nil && result.ready.Load(), "NativePresent": result != nil && result.native != nil,
			}, Error: drawErr})
		}()
	}
	if w == nil || shape == nil {
		return nil, errors.New("Flag selection lacks its actual Window and reached Geometry")
	}
	selection, selected := shape.CurrentShaderSelection()
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "selection", Fields: map[string]any{
			"Selected": selected, "Initialized": selection.Initialized, "DefaultRequested": selection.DefaultRequested,
			"ShaderID": fmt.Sprintf("%p", selection.Shader), "TechniqueID": fmt.Sprintf("%p", selection.Technique),
			"DeclarationID": fmt.Sprintf("%p", selection.Declaration), "Palette": selection.Palette,
			"Implementation": selection.Implementation, "AuthoredImplementation": selection.AuthoredImplementation,
			"UsesRenderState": selection.UsesRenderState, "UsesLightState": selection.UsesLightState,
			"SoftwareVertexProcessingRequested": selection.SoftwareVertexProcessingRequested,
		}})
	}
	if !selected {
		return nil, unboundCurrentFlag("awaits actual factory/library selection; a NIF name is not admission")
	}
	pool, err := w.SharedGeometryResidency()
	if err != nil {
		return nil, err
	}

	var profile *currentFlagProgram
	if silvestris.X2() && observe == nil && previous != nil && previous.pool == pool &&
		previous.flag != nil && previous.flag.selection == selection && previous.ready.Load() {
		profile = previous.flag
	} else {
		profile, err = currentFlagSelectionObserved(selection, observe)
		if err != nil {
			return nil, err
		}
	}
	if err := pool.checkShaderTechniqueOwner(selection.Technique); err != nil {
		return nil, err
	}

	err = w.writeCurrentFogPropertyOff(shape)
	if observe != nil {
		observe(currentFlagDrawEvent{Stage: "rs28", Fields: map[string]any{"CallSucceeded": err == nil}, Error: err})
	}
	if err != nil {
		return nil, err
	}
	key, textures, err := pool.currentFlagProfileInputs(shape, profile)
	if err != nil {
		return nil, err
	}
	if previous != nil {
		if previous.pool != pool {
			return nil, errors.New("Flag program belongs to another renderer owner")
		}
		if err := previous.check(); err != nil {
			return nil, err
		}
		if err := previous.validateFlagSelection(source, shape); err != nil {
			return nil, err
		}
		if previous.flag.material == key {
			previous.texture = textures[3]
			currentFlagObserveLease(observe, "previous", previous, nil)
			return previous, nil
		}

		if err := previous.validateFlagSamplerChange(key); err != nil {
			return nil, err
		}
	}

	for _, retained := range pool.unitPrograms {
		if retained.flag != nil && retained.flag.selection == selection &&
			retained.source == source && retained.shader == shape.Shader && retained.flag.material == key {
			if err := retained.check(); err != nil {
				return nil, err
			}
			retained.texture = textures[3]
			currentFlagObserveLease(observe, "retained", retained, nil)
			return retained, nil
		}
	}
	profile = profile.withMaterial(key)
	program := &currentUnitProgram{pool: pool, source: source, shader: shape.Shader, flag: profile, texture: textures[3]}
	program.code = profile.mipShader(key)
	program.code, _ = worldMaterialOrder(program.code, shape, 23)
	err = program.retainNative()
	currentFlagObserveLease(observe, "new", program, err)
	if err != nil {
		return nil, err
	}
	return program, nil
}

func (profile *currentFlagProgram) mipShader(key currentFlagMaterialKey) string {
	code := profile.shader(key.raster, key.mode, key.blend)
	_, samplers := profile.bindings()
	for i, name := range samplers {
		if key.levels[i] == 0 {
			continue
		}
		wrap := "repeat_enable"
		if name == "flag_icon" || name == "flag_back" {
			wrap = "repeat_disable"
		}
		code = spatialMipLevels(code, key.levels[i], 0, 2, name, name, wrap)
	}
	return code
}

func currentFlagShader(raster, mode, blend string) string {
	modes := "unshaded,fog_disabled"
	if raster != "" {
		modes += "," + raster
	}
	if mode != "" {
		modes += "," + mode
	}

	return "shader_type spatial;render_mode " + modes + ";" + spatialDisplayRGB +
		"uniform sampler2D flag_icon:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D flag_front:filter_linear_mipmap,repeat_enable;" +
		"uniform sampler2D flag_back:filter_linear_mipmap,repeat_disable;" +
		"uniform sampler2D albedo_tex:filter_linear_mipmap,repeat_enable;" +
		"uniform vec4 flag_base_x;uniform vec4 flag_base_y;varying vec2 flag_base_uv;" +
		"uniform int flag_alpha_func=0;uniform float flag_alpha_ref=0.;" +
		"void vertex(){vec4 source_uv=vec4(UV,1.,1.);flag_base_uv=vec2(dot(source_uv,flag_base_x),dot(source_uv,flag_base_y));}" +
		"void fragment(){vec4 icon=texture(flag_icon,UV);vec3 front=texture(flag_front,UV).rgb;" +
		"vec3 back=texture(flag_back,UV).rgb;vec4 base=texture(albedo_tex,flag_base_uv);float alpha=base.a;" +
		"if(flag_alpha_func==7 || (flag_alpha_func==1 && !(alpha<flag_alpha_ref)) || (flag_alpha_func==2 && !(alpha==flag_alpha_ref)) || (flag_alpha_func==3 && !(alpha<=flag_alpha_ref)) || (flag_alpha_func==4 && !(alpha>flag_alpha_ref)) || (flag_alpha_func==5 && !(alpha!=flag_alpha_ref)) || (flag_alpha_func==6 && !(alpha>=flag_alpha_ref)))discard;" +
		"ALBEDO=base.rgb*mix(icon.rgb*front,back,icon.a);" + currentFlagDisplay(mode) + blend + "}"
}

func currentFlagDisplay(mode string) string {
	if spatialConvertsOutput(mode) {
		return ""
	}
	return "ALBEDO=display_rgb(ALBEDO);"
}

type currentFlagMaterialOperands interface {
	GeometryShaderSelection() (nap.CurrentShaderSelection, bool, error)
}

type currentFlagTreeMaterialOperands struct {
	tree   *nap.CurrentTree
	object int
}

func (v currentFlagTreeMaterialOperands) GeometryShaderSelection() (nap.CurrentShaderSelection, bool, error) {
	return v.tree.GeometryShaderSelection(v.object)
}

func (w *Window) publishCurrentFlagMaterial(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, capture *nap.CurrentLightCapture, globals *nap.CurrentShaderGlobalObservation) error {
	if w == nil || tree == nil || pose == nil || shape == nil || part == nil ||
		program == nil || program.flag == nil || part.currentProgram != program || part.mesh == nil || part.material == nil {
		return errors.New("Flag material lacks its reached CURRENT and physical program/material")
	}
	reached := false
	for index := range pose.Shapes {
		if &pose.Shapes[index] == shape {
			reached = true
			break
		}
	}
	if !reached {
		return errors.New("Flag material shape is not the exact reached member of its CURRENT pose")
	}
	return w.publishCurrentFlagMaterialOperands(currentFlagTreeMaterialOperands{tree: tree, object: int(shape.Object)}, pose, shape, part, program, capture, globals)
}

func (w *Window) publishCurrentFlagMaterialOperands(inputs currentFlagMaterialOperands, pose *nap.Pose, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, capture *nap.CurrentLightCapture, globals *nap.CurrentShaderGlobalObservation) error {
	return w.publishFlagSamplers(inputs, pose, shape, part, program, capture, globals, nil)
}

func (w *Window) publishFlagSamplers(inputs currentFlagMaterialOperands, pose *nap.Pose, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, capture *nap.CurrentLightCapture, globals *nap.CurrentShaderGlobalObservation, texturesOut *[]SceneTexture) error {
	if w == nil || inputs == nil || shape == nil || part == nil ||
		program == nil || program.flag == nil || part.currentProgram != program || part.mesh == nil || part.material == nil {
		return errors.New("Flag material lacks its reached CURRENT and physical program/material")
	}
	if err := program.check(); err != nil {
		return err
	}
	if program.pool.w != w {
		return errors.New("Flag material belongs to another Window")
	}
	selection, selected, err := inputs.GeometryShaderSelection()
	if err != nil {
		return err
	}
	if !selected || selection != program.flag.selection {
		return unboundCurrentFlag("lost its actual tree shader selection")
	}

	textures, err := program.validatedFlagInputs(program.source, shape)
	if err != nil {
		return err
	}
	if program.flag.gloss {
		data := shape.CurrentGeometryData()
		if data == nil {
			return unboundCurrentFlag("Gloss requires its actual CURRENT GeometryData")
		}
		resource, ok := data.Resident().(*residentGeometry)
		if part.normalSource != nil {

		} else if !ok || resource == nil || !resource.GeometryReady() || resource.native == nil ||
			resource.pool != program.pool || !resource.sameNativeData(part) || !part.retainedProgramMesh {
			return unboundCurrentFlag("Gloss requires its bound resident raw NORMAL0 stream")
		}
	}
	actual, err := w.RendererIdentity()
	if err != nil {
		return err
	}
	gles := actual.Backend == RendererCompatibility && actual.Method == "gl_compatibility" && actual.Driver == "opengl3"
	forward := actual.Backend == RendererForwardPlus && actual.Method == "forward_plus" && actual.Driver == "vulkan"
	if !gles {
		if !forward {
			return unboundCurrentFlag("requires its qualified display/blend receiver")
		}

		if err := w.requireSourceDisplayMIXMaterial(part); err != nil {
			return err
		}
	}
	state := w.OrdinaryLightingState()
	if !state.DeviceFogObserved || state.DeviceFogEnabled {
		return unboundCurrentFlag("requires its observed device fog-off boundary")
	}
	maps, samplers := program.flag.bindings()
	for sampler := range maps {
		if err := w.requireCurrentSamplerSRGB(uint32(sampler), 0); err != nil {
			return err
		}
	}
	if program.flag.gloss {
		rigid, _ := inputs.(*packetFlagInputs)
		if err := w.publishCurrentFlagGlossParameters(pose, shape, part, program, capture, globals, rigid); err != nil {
			return err
		}
	}
	if err := program.prepareSelectedBind(program.flag.selection.Technique); err != nil {
		return err
	}
	if err := w.bindMainSamplers(part, samplers, textures[:len(samplers)]); err != nil {
		return err
	}
	if err := w.publishFlagUniforms(part, program, shape); err != nil {
		return err
	}
	program.texture = textures[3]
	if texturesOut != nil {
		for _, t := range textures[:len(samplers)] {
			*texturesOut = append(*texturesOut, t.info)
		}
	}
	return nil
}

type flagMaterialUniforms struct {
	material  nodeRef
	program   *currentUnitProgram
	function  int
	threshold uint8
	base      [2]vec3
}

func (w *Window) publishFlagUniforms(part *spatialPart, program *currentUnitProgram, shape *nap.RestShape) error {
	next := flagMaterialUniforms{material: part.material, program: program, base: [2]vec3{{X: 1}, {Y: 1}}}
	if maps := shape.Texturing.Textures; !program.flag.gloss && len(maps) != 0 && maps[0].Enabled && maps[0].HasTransform {
		var err error
		if next.base[0], next.base[1], err = fixedUVRows(maps[0]); err != nil {
			return err
		}
	}
	if alpha := shape.Alpha; alpha != nil && alpha.Flags&0x200 != 0 {
		next.function, next.threshold = int(alpha.Flags>>10&7), alpha.Threshold
	}
	retain := silvestris.X2() && part.currentEnvironment == nil && part.currentDecals == nil
	if retain && part.flagUniforms != nil && *part.flagUniforms == next {
		return nil
	}
	s := scene{w: w}
	if !program.flag.gloss {

		a, b := next.base[0], next.base[1]
		part.currentParameter(&s, "flag_base_x", vec4{a.X, a.Y, a.Z, 0})
		part.currentParameter(&s, "flag_base_y", vec4{b.X, b.Y, b.Z, 0})
	}
	part.currentParameter(&s, "flag_alpha_func", next.function)
	part.currentParameter(&s, "flag_alpha_ref", float64(next.threshold)/255)
	if s.err != nil || !retain {
		part.flagUniforms = nil
		return s.err
	}
	if part.flagUniforms == nil {
		part.flagUniforms = &flagMaterialUniforms{}
	}
	*part.flagUniforms = next
	return nil
}

func unboundCurrentFlag(reason string) error {
	return &nap.UnsupportedCurrent{Operation: "CURRENT Flag: " + reason}
}
