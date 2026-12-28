// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

const currentSymbolEffectSHA = "038b57c6044034353defc16ada8025a1c728e754cbfa1862b76732218b72dd47"

type currentSymbolProgram struct {
	selection nap.CurrentShaderSelection
	raster    string
}

func currentSymbolTechniqueProfile(t *nap.CurrentShaderTechnique) (*currentSymbolProgram, error) {
	if t == nil || t.Source().EffectSHA256 != currentSymbolEffectSHA ||
		t.Source().Ordinal != 0 || t.Source().Implementation != 0 || t.PassCount() != 1 {
		return nil, unboundCurrentSymbol("requires the actual selected implementation0 one-pass effect")
	}
	vertex, pixel, err := t.PassPrograms(0)
	if err != nil {
		return nil, err
	}
	if vertex != nil || pixel != nil {
		return nil, unboundCurrentSymbol("requires literal NULL vertex and pixel stages")
	}
	effect, ordinal := t.Compiled()
	if effect == nil || ordinal != 0 || len(effect.Techniques) < 1 ||
		effect.Techniques[0].Name != "SymbolShader" || len(effect.Techniques[0].Passes) != 1 || len(effect.Parameters) != 13 {
		return nil, unboundCurrentSymbol("lost its complete compiled parameter/pass metadata")
	}
	names := [...]string{"m_Yield1Matrix", "m_Yield2Matrix", "m_Yield3Matrix", "mtxFOW", "dwAlphaColor"}
	for index, name := range names {
		parameter := effect.Parameters[index]
		if parameter.Name != name || parameter.TypeID < 0 || parameter.TypeID >= len(effect.Types) {
			return nil, unboundCurrentSymbol("changed the ordered GLOBAL descriptor")
		}
		typ := effect.Types[parameter.TypeID]
		rows, class, kind := uint32(3), uint32(2), uint32(3)
		if index == 3 {
			rows = 4
		}
		if index == 4 {
			rows, class, kind = 1, 0, 2
		}
		if typ.Type != kind || typ.Class != class || typ.Rows != rows || typ.Columns != rows ||
			typ.Elements != 0 || typ.Semantic != "GLOBAL" {
			return nil, unboundCurrentSymbol("changed the physical GLOBAL type or extent")
		}
	}
	for sampler, ntm := range [...]string{"base", "dark", "detail", "shader"} {
		parameter := effect.Parameters[5+sampler]
		if parameter.TypeID < 0 || parameter.TypeID >= len(effect.Types) {
			return nil, unboundCurrentSymbol("missing texture type")
		}
		typ := effect.Types[parameter.TypeID]
		if typ.Type != 5 || typ.Class != 4 || typ.Elements != 0 || fxscan.CompiledAnnotationString(parameter.Annotations, "NTM") != ntm ||
			sampler == 3 && !currentUnitShaderTextureIndex(effect, &parameter, 2) {
			return nil, unboundCurrentSymbol("changed its ordinary Map0/1/2 or physical ShaderMap2 binding")
		}
	}
	if err := currentSymbolPassProfile(effect); err != nil {
		return nil, err
	}
	return &currentSymbolProgram{}, nil
}

func currentSymbolSelection(selection nap.CurrentShaderSelection) (*currentSymbolProgram, error) {
	if !selection.Initialized || selection.Shader == nil || selection.Technique == nil {
		return nil, unboundCurrentSymbol("requires the initialized physical BC selection")
	}
	profile, err := currentSymbolTechniqueProfile(selection.Technique)
	if err != nil {
		return nil, err
	}

	if selection.Declaration != nil || selection.Palette != (nap.CurrentShaderPalette{}) ||
		!selection.UsesRenderState || selection.UsesLightState || selection.AuthoredImplementation != 0 ||
		(selection.Implementation != 0 && selection.Implementation != ^uint32(0)) {
		return nil, unboundCurrentSymbol(fmt.Sprintf("changed its NULL declaration, palette or inherited-state contract: declaration=%t palette_rows=%d palette_bone_matrix=%t render_state=%t light_state=%t wrapper=%08x authored=%08x default_requested=%t",
			selection.Declaration != nil, selection.Palette.Rows, selection.Palette.BoneMatrix,
			selection.UsesRenderState, selection.UsesLightState, selection.Implementation,
			selection.AuthoredImplementation, selection.DefaultRequested))
	}
	profile.selection = selection
	return profile, nil
}

func currentSymbolPassProfile(effect *fxscan.CompiledEffect) error {
	expected := [...]struct {
		operation, index, value uint32
		parameter               int
	}{
		{48, 0, 0, -1}, {0, 0, 0, -1}, {3, 0, 0, -1}, {9, 0, 4, -1}, {13, 0, 1, -1},
		{4, 0, 1, -1}, {10, 0, 0, -1}, {11, 0, 5, -1}, {6, 0, 5, -1}, {7, 0, 6, -1},
		{178, 0, 0, 9}, {178, 1, 0, 10}, {178, 2, 0, 11}, {178, 3, 0, 12},
		{116, 0, 0, -1}, {116, 1, 1, -1}, {116, 2, 2, -1}, {116, 3, 0x20000, -1},
		{119, 0, 2, -1}, {119, 1, 2, -1}, {119, 2, 2, -1}, {119, 3, 3, -1},
		{126, 0, 0, 0}, {126, 1, 0, 1}, {126, 2, 0, 2}, {126, 3, 0, 3}, {30, 0, 0, 4},
		{103, 0, 2, -1}, {105, 0, 2, -1}, {107, 0, 2, -1}, {109, 0, 2, -1},
		{103, 1, 7, -1}, {105, 1, 2, -1}, {106, 1, 1, -1}, {107, 1, 7, -1}, {109, 1, 2, -1}, {110, 1, 1, -1},
		{103, 2, 7, -1}, {105, 2, 2, -1}, {106, 2, 1, -1}, {107, 2, 7, -1}, {109, 2, 2, -1}, {110, 2, 1, -1},
		{103, 3, 3, -1}, {105, 3, 2, -1}, {106, 3, 1, -1}, {107, 3, 4, -1}, {109, 3, 3, -1}, {110, 3, 1, -1},
		{103, 4, 1, -1}, {107, 4, 1, -1}, {146, 0, 0, -1}, {147, 0, 0, -1},
	}
	expressions := [...]string{
		"f9d66af9d8635585c8afae31714cf7d97068297676aa28b1ad0b81545d9abdda",
		"29f37e60f6da2b63f5a28c403ac83e484c0c4b0a602afdc276d406f25bba2171",
		"3583564b59242b957ce7d90b8a4c216454b2b61c4e1490e6c84747cecbf1a992",
		"5c75d8fb8857bde086fc6991309dac819161cf60c1aa6a53c1ba72d1c1edf444",
		"b4673565665add680065b50db77f0ae24ac6e581a25fc826b126c7feaa998d93",
	}
	states := effect.Techniques[0].Passes[0].States
	if len(states) != len(expected) {
		return unboundCurrentSymbol("changed its complete fixed-function pass")
	}
	for index, state := range states {
		want := expected[index]
		if state.Operation != want.operation || state.Index != want.index || state.ValueID < 0 || state.ValueID >= len(effect.Values) {
			return unboundCurrentSymbol(fmt.Sprintf("changed reached pass state%d", index))
		}
		value := effect.Values[state.ValueID]
		if value.TypeID != state.TypeID {
			return unboundCurrentSymbol("pass state value has another type")
		}
		if want.parameter == -1 {
			if len(state.Resources) != 0 || len(value.Words) != 1 || value.Words[0] != want.value {
				return unboundCurrentSymbol(fmt.Sprintf("changed literal pass state%d", index))
			}
			continue
		}
		if len(state.Resources) != 1 || state.Resources[0] < 0 || state.Resources[0] >= len(effect.Resources) {
			return unboundCurrentSymbol("pass requires its exact resource binding")
		}
		resource := effect.Resources[state.Resources[0]]
		if resource.TechniqueIndex != 0 || resource.Index != 0 || resource.StateIndex != uint32(index) ||
			resource.TypeID != state.TypeID || resource.ValueID != state.ValueID {
			return unboundCurrentSymbol("pass resource belongs to another state")
		}
		if want.parameter < 5 {
			if resource.Usage != 0 || resource.Payload.SHA256 != expressions[want.parameter] {
				return unboundCurrentSymbol("requires the qualified direct matrix/factor expression")
			}
		} else if resource.Usage != 1 || len(resource.ReferenceParameters) != 1 || resource.ReferenceParameters[0] != want.parameter ||
			resource.ReferenceName != effect.Parameters[want.parameter].Name {
			return unboundCurrentSymbol("changed the physical sampler parameter reference")
		}
	}
	writes, err := fxscan.ResolveFXPassSamplerWrites(effect, 0, 0)
	if err != nil {
		return err
	}
	if len(writes) != 20 {
		return unboundCurrentSymbol("requires four explicit clamp/linear sampler write sets")
	}
	for sampler := range 4 {
		parameter := effect.Parameters[9+sampler]
		if parameter.ValueID < 0 || parameter.ValueID >= len(effect.Values) {
			return unboundCurrentSymbol("sampler value is absent")
		}
		value := effect.Values[parameter.ValueID]
		if len(value.Samplers) != 1 || len(value.Samplers[0].States) != 6 {
			return unboundCurrentSymbol("changed its sampler object")
		}
		texture := value.Samplers[0].States[0]
		if texture.Operation != 164 || len(texture.Resources) != 1 || texture.Resources[0] < 0 || texture.Resources[0] >= len(effect.Resources) {
			return unboundCurrentSymbol("sampler lost its actual texture reference")
		}
		resource := effect.Resources[texture.Resources[0]]
		if resource.Usage != 1 || len(resource.ReferenceParameters) != 1 || resource.ReferenceParameters[0] != 5+sampler {
			return unboundCurrentSymbol("sampler changed its texture descriptor")
		}
		for offset, expected := range [][2]uint32{{1, 3}, {2, 3}, {5, 2}, {7, 2}, {6, 2}} {
			write := writes[sampler*5+offset]
			if write.Sampler != uint32(sampler) || write.ParameterIndex != 9+sampler || write.State != expected[0] || write.Value != expected[1] {
				return unboundCurrentSymbol("requires the actual ordered clamp/linear sampler writes")
			}
		}
	}
	return nil
}

func unboundCurrentSymbol(reason string) error {
	return &nap.UnsupportedCurrent{Operation: "CURRENT SymbolShader: " + reason}
}
