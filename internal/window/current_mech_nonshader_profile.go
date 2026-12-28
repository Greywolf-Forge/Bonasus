//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

type currentMechNonShaderProgram struct {
	selection nap.CurrentShaderSelection
	code      string
}

func isCurrentMechNonShader(t *nap.CurrentShaderTechnique) bool {
	return t != nil && t.Source().EffectSHA256 == currentUnitMechEffectSHA && t.Source().Ordinal == 2
}

func currentMechNonShaderTechnique(t *nap.CurrentShaderTechnique) (*currentMechNonShaderProgram, error) {
	if !isCurrentMechNonShader(t) || t.Source().Implementation != 0 || t.PassCount() != 1 {
		return nil, unboundCurrentMechNonShader("requires the actual ordinal2 implementation0 single pass")
	}
	vertex, pixel, err := t.PassPrograms(0)
	if err != nil {
		return nil, err
	}
	effect, ordinal := t.Compiled()
	if err := currentMechNonShaderCompiled(effect, ordinal, vertex, pixel); err != nil {
		return nil, err
	}
	return &currentMechNonShaderProgram{}, nil
}

func currentMechFixedPalette(p nap.CurrentShaderPalette) bool {
	return p == (nap.CurrentShaderPalette{}) || p == (nap.CurrentShaderPalette{Rows: 4})
}

func currentMechNonShaderSelection(selection nap.CurrentShaderSelection) (*currentMechNonShaderProgram, error) {
	if !selection.Initialized || selection.Shader == nil {
		return nil, unboundCurrentMechNonShader("requires its initialized physical BC")
	}
	profile, err := currentMechNonShaderTechnique(selection.Technique)
	if err != nil {
		return nil, err
	}

	if selection.Declaration != nil || !currentMechFixedPalette(selection.Palette) ||
		!selection.UsesRenderState || selection.UsesLightState || selection.AuthoredImplementation != 0 ||
		(selection.Implementation != 0 && selection.Implementation != ^uint32(0)) {
		return nil, unboundCurrentMechNonShader(fmt.Sprintf("changed its NULL declaration/palette or inherited-state contract (palette=%+v render=%t light=%t authored=%d implementation=%d)", selection.Palette, selection.UsesRenderState, selection.UsesLightState, selection.AuthoredImplementation, selection.Implementation))
	}
	profile.selection = selection
	return profile, nil
}

func currentMechNonShaderCompiled(effect *fxscan.CompiledEffect, ordinal int, vertex, pixel *fxscan.FXPayload) error {
	if effect == nil || ordinal != 2 || len(effect.Techniques) <= ordinal || len(effect.Parameters) != 24 ||
		effect.Techniques[ordinal].Name != "TCiv4MechNonShader" || len(effect.Techniques[ordinal].Passes) != 1 ||
		vertex != nil || pixel != nil {
		return unboundCurrentMechNonShader("requires the qualified selected effect and literal NULL VS/PS")
	}
	technique := effect.Techniques[ordinal]
	names := [...]string{"Description", "BonesPerPartition", "UsesNiRenderState"}
	if len(technique.Annotations) != len(names) {
		return unboundCurrentMechNonShader("changed its authored group annotations")
	}
	for index, annotation := range technique.Annotations {
		if annotation.Name != names[index] || annotation.TypeID < 0 || annotation.TypeID >= len(effect.Types) ||
			annotation.ValueID < 0 || annotation.ValueID >= len(effect.Values) {
			return unboundCurrentMechNonShader("lost its ordered typed annotation")
		}
		typ, value := effect.Types[annotation.TypeID], effect.Values[annotation.ValueID]
		if typ.Elements != 0 || value.TypeID != annotation.TypeID {
			return unboundCurrentMechNonShader("changed an annotation value type")
		}
		if index == 0 {
			if typ.Type != 4 || typ.Class != 4 || annotation.String == nil {
				return unboundCurrentMechNonShader("lost its source Description")
			}
		} else {
			kind, word := uint32(2), uint32(4)
			if index == 2 {
				kind, word = 1, 1
			}
			if typ.Type != kind || typ.Class != 0 || typ.Rows != 1 || typ.Columns != 1 ||
				len(value.Words) != 1 || value.Words[0] != word {
				return unboundCurrentMechNonShader("changed BonesPerPartition4 or UsesNiRenderState")
			}
		}
	}
	for _, want := range []struct {
		index                   int
		name, semantic          string
		kind, class, rows, cols uint32
	}{
		{11, "mtxDecalTexture", "TEXTRANSFORMDECAL", 3, 2, 4, 4},
		{14, "dwTeamColor", "GLOBAL", 2, 0, 1, 1},
	} {
		parameter := effect.Parameters[want.index]
		if parameter.Name != want.name || len(parameter.Annotations) != 0 ||
			parameter.TypeID < 0 || parameter.TypeID >= len(effect.Types) {
			return unboundCurrentMechNonShader("changed an ordered numeric descriptor")
		}
		typ := effect.Types[parameter.TypeID]
		if typ.Name != want.name || typ.Semantic != want.semantic || typ.Type != want.kind || typ.Class != want.class ||
			typ.Rows != want.rows || typ.Columns != want.cols || typ.Elements != 0 {
			return unboundCurrentMechNonShader("changed the actual DECAL matrix or GLOBAL DWORD extent")
		}
	}
	for index, ntm := range [...]string{"detail", "decal"} {
		parameter := effect.Parameters[16+index]
		if parameter.TypeID < 0 || parameter.TypeID >= len(effect.Types) {
			return unboundCurrentMechNonShader("lost the texture descriptor type")
		}
		typ := effect.Types[parameter.TypeID]
		if typ.Type != 5 || typ.Class != 4 || typ.Elements != 0 ||
			fxscan.CompiledAnnotationString(parameter.Annotations, "NTM") != ntm ||
			(index == 1 && !currentUnitShaderTextureIndex(effect, &parameter, 0)) {
			return unboundCurrentMechNonShader("changed physical DETAIL Map2 or DECAL Map6")
		}
		if index == 0 {
			for _, annotation := range parameter.Annotations {
				if annotation.Name == "NTMIndex" {
					return unboundCurrentMechNonShader("DETAIL gained an indexed descriptor")
				}
			}
		}
	}
	return currentMechNonShaderPass(effect)
}

func currentMechNonShaderPass(effect *fxscan.CompiledEffect) error {
	expected := [...]struct {
		operation, index, value uint32
		parameter               int
	}{
		{178, 0, 0, 20}, {178, 1, 0, 21},
		{116, 0, 0, -1}, {116, 1, 0, -1}, {126, 0, 0, -1}, {126, 1, 0, 11},
		{119, 0, 0, -1}, {119, 1, 2, -1}, {30, 0, 0, 14},
		{103, 0, 13, -1}, {105, 0, 2, -1}, {106, 0, 3, -1},
		{107, 0, 3, -1}, {109, 0, 2, -1}, {110, 0, 3, -1},
		{103, 1, 13, -1}, {105, 1, 2, -1}, {106, 1, 1, -1}, {107, 1, 1, -1},
		{103, 2, 1, -1}, {107, 2, 1, -1}, {146, 0, 0, -1}, {147, 0, 0, -1},
	}
	states := effect.Techniques[2].Passes[0].States
	if len(states) != len(expected) {
		return unboundCurrentMechNonShader("changed its complete23-write pass")
	}
	for index, state := range states {
		want := expected[index]
		if state.Operation != want.operation || state.Index != want.index ||
			state.TypeID < 0 || state.TypeID >= len(effect.Types) ||
			state.ValueID < 0 || state.ValueID >= len(effect.Values) {
			return unboundCurrentMechNonShader(fmt.Sprintf("changed reached pass state%d", index))
		}
		typ, value := effect.Types[state.TypeID], effect.Values[state.ValueID]
		if value.TypeID != state.TypeID {
			return unboundCurrentMechNonShader("pass value changed type")
		}
		if want.parameter == -1 {
			if typ.Type != 2 || typ.Class != 2 || typ.Rows != 1 || typ.Columns != 1 || typ.Elements != 0 ||
				len(state.Resources) != 0 || len(value.Words) != 1 || value.Words[0] != want.value {
				return unboundCurrentMechNonShader(fmt.Sprintf("changed literal pass state%d", index))
			}
			continue
		}
		if len(state.Resources) != 1 || state.Resources[0] < 0 || state.Resources[0] >= len(effect.Resources) {
			return unboundCurrentMechNonShader("lost the unique reached pass resource")
		}
		resource := effect.Resources[state.Resources[0]]
		if resource.TechniqueIndex != 2 || resource.Index != 0 || resource.StateIndex != uint32(index) ||
			resource.TypeID != state.TypeID || resource.ValueID != state.ValueID {
			return unboundCurrentMechNonShader("pass resource belongs to another owner/state")
		}
		if want.parameter == 11 || want.parameter == 14 {
			hash := "ccb5b5bb6fe5a0b8d337ce706ec486237a0061a89d1b1166781cda76c1e5c9ed"
			kind, rows := uint32(3), uint32(4)
			if want.parameter == 14 {
				hash, kind, rows = "4217eade44e1503c4b6e6f209313c4df141d6b9ba4dec3853c1393019d2e54d5", 2, 1
			}
			if resource.Usage != 0 || resource.Payload.SHA256 != hash || typ.Type != kind ||
				typ.Class != 2 || typ.Rows != rows || typ.Columns != rows || typ.Elements != 0 {
				return unboundCurrentMechNonShader("changed the direct DECAL/factor expression")
			}
		} else if resource.Usage != 1 || len(resource.ReferenceParameters) != 1 ||
			resource.ReferenceParameters[0] != want.parameter || resource.ReferenceName != effect.Parameters[want.parameter].Name {
			return unboundCurrentMechNonShader("changed the actual sampler parameter reference")
		}
	}
	writes, err := fxscan.ResolveFXPassSamplerWrites(effect, 2, 0)
	if err != nil {
		return err
	}
	if len(writes) != 10 {
		return unboundCurrentMechNonShader("requires both explicit WRAP/LINEAR samplers")
	}
	for sampler := range 2 {
		parameter := effect.Parameters[20+sampler]
		if parameter.ValueID < 0 || parameter.ValueID >= len(effect.Values) {
			return unboundCurrentMechNonShader("sampler has no actual value")
		}
		value := effect.Values[parameter.ValueID]
		if len(value.Samplers) != 1 || len(value.Samplers[0].States) != 6 {
			return unboundCurrentMechNonShader("changed the actual sampler object")
		}
		texture := value.Samplers[0].States[0]
		if texture.Operation != 164 || len(texture.Resources) != 1 ||
			texture.Resources[0] < 0 || texture.Resources[0] >= len(effect.Resources) {
			return unboundCurrentMechNonShader("sampler lost its texture reference")
		}
		resource := effect.Resources[texture.Resources[0]]
		if resource.Usage != 1 || len(resource.ReferenceParameters) != 1 || resource.ReferenceParameters[0] != 16+sampler {
			return unboundCurrentMechNonShader("sampler changed its DETAIL/DECAL descriptor")
		}

		for offset, expected := range [][2]uint32{{1, 1}, {2, 1}, {5, 2}, {6, 2}, {7, 2}} {
			write := writes[sampler*5+offset]
			if write.Sampler != uint32(sampler) || write.ParameterIndex != 20+sampler ||
				write.State != expected[0] || write.Value != expected[1] {
				return unboundCurrentMechNonShader("changed ordered WRAP/LINEAR writes")
			}
		}
	}
	return nil
}

func unboundCurrentMechNonShader(reason string) error {
	return &nap.UnsupportedCurrent{Operation: "CURRENT MechNonShader: " + reason}
}
