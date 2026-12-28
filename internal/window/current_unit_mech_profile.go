// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

const (
	currentUnitPlainMechVertexSHA = "7537f009469dc1cadb77683858715469849d4993ce179f0377875c2ee8244bb9"
	currentUnitPlainMechPixelSHA  = "e2dd39194b6a275aefcc359e09250a66907388e1bdbdc00c3da335b07f3b305e"
	currentUnitGlossMechVertexSHA = "3f9f7c07ae527aa48c73b7c943ed6c2db1ca04cfb0c7492da3d768c28c75bc04"
	currentUnitGlossMechPixelSHA  = "da72c36529f5bbdca2a669f8be43b9de639da760a55c65873c2184628a2fdc80"
)

func currentUnitMechVertexGloss(vertex *fxscan.FXPayload) (bool, error) {
	if vertex == nil || vertex.Shader == nil {
		return false, &nap.UnsupportedCurrent{Operation: "raw Mech lost its actual VS"}
	}
	switch vertex.SHA256 {
	case currentUnitPlainMechVertexSHA:
		return false, nil
	case currentUnitGlossMechVertexSHA:
		return true, nil
	default:
		return false, &nap.UnsupportedCurrent{Operation: "raw Mech has no qualified VS register layout"}
	}
}

func currentUnitMechTechniqueAnnotations(effect *fxscan.CompiledEffect, technique fxscan.FXTechnique, gloss bool) error {
	names := []string{"Description", "BonesPerPartition", "UsesNiRenderState"}
	if gloss {
		names = []string{"shadername", "Description", "BonesPerPartition", "UsesNiRenderState", "implementation"}
	}
	if len(technique.Annotations) != len(names) {
		return &nap.UnsupportedCurrent{Operation: "raw Mech has another authored group/implementation contract"}
	}
	for index, annotation := range technique.Annotations {
		if annotation.Name != names[index] || annotation.TypeID < 0 || annotation.TypeID >= len(effect.Types) || annotation.ValueID < 0 || annotation.ValueID >= len(effect.Values) {
			return &nap.UnsupportedCurrent{Operation: "raw Mech has additional or reordered technique annotations"}
		}
		typ, value := effect.Types[annotation.TypeID], effect.Values[annotation.ValueID]
		if typ.Elements != 0 || value.TypeID != annotation.TypeID {
			return &nap.UnsupportedCurrent{Operation: "raw Mech annotation lost its actual literal type"}
		}
		switch annotation.Name {
		case "Description", "shadername":
			if typ.Type != 4 || typ.Class != 4 || annotation.String == nil || (annotation.Name == "shadername" && *annotation.String != "TCiv4MechShaderGloss") {
				return &nap.UnsupportedCurrent{Operation: "raw Mech annotation lost its exact source string/group"}
			}
		default:
			wantType, wantWord := uint32(2), uint32(0)
			if annotation.Name == "BonesPerPartition" {
				wantWord = 20
			}
			if annotation.Name == "UsesNiRenderState" {
				wantType, wantWord = 1, 1
			}
			if typ.Type != wantType || typ.Class != 0 || typ.Rows != 1 || typ.Columns != 1 || len(value.Words) != 1 || value.Words[0] != wantWord {
				return &nap.UnsupportedCurrent{Operation: "raw Mech annotation differs from the qualified literal"}
			}
		}
	}
	return nil
}

func currentUnitMechPassProfile(effect *fxscan.CompiledEffect, ordinal int) error {
	if effect == nil || ordinal < 0 || ordinal >= len(effect.Techniques) || len(effect.Techniques[ordinal].Passes) != 1 {
		return &nap.UnsupportedCurrent{Operation: "raw Mech requires its actual single effect pass"}
	}
	technique := effect.Techniques[ordinal]
	gloss := technique.Name == "TCiv4MechShaderGloss"
	if !gloss && technique.Name != "TCiv4MechShader" {
		return &nap.UnsupportedCurrent{Operation: "raw Mech has another authored technique name"}
	}
	if err := currentUnitMechTechniqueAnnotations(effect, technique, gloss); err != nil {
		return err
	}
	states := technique.Passes[0].States
	operations := []uint32{146, 147}
	if gloss {
		operations = []uint32{4, 10, 146, 147}
	}
	if len(states) != len(operations) {
		return &nap.UnsupportedCurrent{Operation: "raw Mech requires its exact ordered inherited/override alpha pass"}
	}
	for i, operation := range operations {
		state := states[i]
		if state.Operation != operation || state.Index != 0 {
			return &nap.UnsupportedCurrent{Operation: "raw Mech has additional or reordered effect pass writes"}
		}
		if !gloss || i >= 2 {
			if len(state.Resources) != 1 {
				return &nap.UnsupportedCurrent{Operation: "raw Mech stage lost its unique source resource"}
			}
			continue
		}
		if state.TypeID < 0 || state.TypeID >= len(effect.Types) || state.ValueID < 0 || state.ValueID >= len(effect.Values) || len(state.Resources) != 0 {
			return &nap.UnsupportedCurrent{Operation: "raw Mech alpha override is not its literal integer"}
		}
		typ, value := effect.Types[state.TypeID], effect.Values[state.ValueID]
		if typ.Type != 2 || typ.Class != 2 || typ.Rows != 1 || typ.Columns != 1 || typ.Elements != 0 ||
			value.TypeID != state.TypeID || len(value.Words) != 1 || value.Words[0] != 0 {
			return &nap.UnsupportedCurrent{Operation: "raw Mech alpha override differs from the reached zero integer"}
		}
	}
	return nil
}

func currentUnitMechSamplerProfile(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload) error {
	if pass != 0 {
		return &nap.UnsupportedCurrent{Operation: "raw Mech requires its actual first pass"}
	}
	if err := currentUnitMechPassProfile(effect, technique); err != nil {
		return err
	}
	bindings := []currentSamplerBinding{{"detail", -1, 1}, {"decal", 0, 1}}
	if effect.Techniques[technique].Name == "TCiv4MechShaderGloss" {
		bindings = []currentSamplerBinding{{"detail", -1, 1}, {"gloss", 0, 1}, {"decal", 0, 1}, {"glow", 0, 1}}
	}
	return currentUnitSamplerProfiles(effect, technique, pass, pixel, bindings)
}

func currentUnitMechDecalRange(effect *fxscan.CompiledEffect, vs *fxscan.FXPayload) (int, fxscan.D3D9ConstantTable, error) {
	var result fxscan.D3D9ConstantTable
	parameter, found := -1, false
	if effect == nil || vs == nil || vs.Shader == nil {
		return -1, result, errors.New("raw Mech DECAL lost its actual compiled effect/VS")
	}
	gloss, err := currentUnitMechVertexGloss(vs)
	if err != nil {
		return -1, result, err
	}
	first := uint16(64)
	if gloss {
		first = 67
	}
	for _, table := range vs.Shader.ConstantTables {
		for index, constant := range table.Constants {
			if constant.RegisterSet != 2 || constant.RegisterIndex != first {
				continue
			}
			if found || constant.RegisterCount != 2 || len(constant.EffectParameters) != 1 ||
				constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
				return -1, result, &nap.UnsupportedCurrent{Operation: "raw Mech requires its exact two-register DECAL CTAB"}
			}
			parameter = constant.EffectParameters[0]
			if parameter < 0 || parameter >= len(effect.Parameters) {
				return -1, result, errors.New("DECAL binding outside effect parameters")
			}
			binding := effect.Parameters[parameter]
			if binding.TypeID < 0 || binding.TypeID >= len(effect.Types) {
				return -1, result, errors.New("DECAL binding lost its effect type")
			}
			declared, compiled := effect.Types[binding.TypeID], table.Types[constant.TypeID]
			if declared.Semantic != "TEXTRANSFORMDECAL" || declared.Class != 2 || declared.Type != 3 ||
				declared.Rows != 4 || declared.Columns != 4 || declared.Elements != 0 ||
				compiled.Class != 3 || compiled.Type != 3 || compiled.Rows != 4 || compiled.Columns != 4 || compiled.Elements != 1 {
				return -1, result, &nap.UnsupportedCurrent{Operation: "raw Mech requires its full matrixRows DECAL value and matrixColumns CTAB"}
			}

			for _, annotation := range binding.Annotations {
				if annotation.Name == "NTMIndex" {
					return -1, result, &nap.UnsupportedCurrent{Operation: "raw Mech DECAL has an unqualified matrix-index annotation"}
				}
			}
			result = table
			result.Constants = table.Constants[index : index+1 : index+1]
			found = true
		}
	}
	if !found {
		return -1, result, errors.New("selected raw Mech VS has no qualified DECAL matrix prefix")
	}
	return parameter, result, nil
}

func currentUnitMechSamplerCount(gloss bool) int {
	if gloss {
		return 4
	}
	return 2
}

func requireCurrentUnitMechSamplerSRGB(gloss bool, require func(uint32, uint32) error) error {
	for sampler := 0; sampler < currentUnitMechSamplerCount(gloss); sampler++ {
		if err := require(uint32(sampler), 0); err != nil {
			return err
		}
	}
	return nil
}
