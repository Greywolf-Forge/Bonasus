// SPDX-License-Identifier: MIT
package window

import (
	"fmt"

	"bonasusx5/internal/fxscan"
	"bonasusx5/internal/nap"
)

func currentUnitLiteralSamplerProfile(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload) error {
	return currentUnitSamplerProfiles(effect, technique, pass, pixel, []currentSamplerBinding{{"base", -1, 1}})
}

func currentUnitFOWSamplerProfile(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload) error {
	return currentUnitSamplerProfiles(effect, technique, pass, pixel, []currentSamplerBinding{{"base", -1, 1}, {"shader", 1, 3}})
}

func currentUnitGlossSamplerProfile(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload) error {
	return currentUnitSamplerProfiles(effect, technique, pass, pixel, []currentSamplerBinding{
		{"gloss", 0, 1}, {"base", -1, 1}, {"glow", 0, 1},
	})
}

type currentSamplerBinding struct {
	ntm     string
	index   int
	address uint32
}

func currentUnitSamplerProfiles(effect *fxscan.CompiledEffect, technique, pass int, pixel *fxscan.FXPayload, profile []currentSamplerBinding) error {
	var scratch [8]fxscan.FXSamplerWrite
	writes, err := fxscan.ResolveFXPassSamplerWritesInto(scratch[:0], effect, technique, pass)
	if err != nil {
		return currentUnitSamplerProfileError("%v", err)
	}
	states := effect.Techniques[technique].Passes[pass].States
	var reachedPixel *fxscan.FXPayload
	pixelState := -1
	for i, state := range states {
		if state.Operation == 147 {
			reachedPixel = &effect.Resources[state.Resources[0]].Payload
			pixelState = i
		}
	}
	if pixel == nil || pixel != reachedPixel || pixel.Shader == nil || len(pixel.Shader.ConstantTables) != 1 {
		return currentUnitSamplerProfileError("requires the actual final PS/CTAB from this pass")
	}
	samplers := len(profile)
	parameters := make([]int, samplers)
	for i := range parameters {
		parameters[i] = -1
	}
	table := &pixel.Shader.ConstantTables[0]
	for _, constant := range table.Constants {
		if constant.RegisterSet != 3 {
			continue
		}
		slot := int(constant.RegisterIndex)
		if slot >= len(parameters) || parameters[slot] != -1 || constant.RegisterCount != 1 ||
			len(constant.EffectParameters) != 1 || constant.TypeID < 0 || constant.TypeID >= len(table.Types) ||
			table.Types[constant.TypeID].Type != 12 {
			return currentUnitSamplerProfileError("has no translation for the reached PS sampler2D register set")
		}
		parameters[slot] = constant.EffectParameters[0]
	}
	for slot, parameter := range parameters {
		if parameter < 0 || parameter >= len(effect.Parameters) {
			return currentUnitSamplerProfileError("sampler s%d has no actual parameter", slot)
		}
		samplerParameter := &effect.Parameters[parameter]
		samplerType := &effect.Types[samplerParameter.TypeID]
		samplerValue := &effect.Values[samplerParameter.ValueID]
		if samplerType.Elements != 0 || len(samplerValue.Samplers) != 1 {
			return currentUnitSamplerProfileError("s%d requires its nonarray sampler object", slot)
		}
		textureStates := 0
		for index, state := range samplerValue.Samplers[0].States {
			if state.Operation != 164 {
				continue
			}
			textureStates++
			if textureStates != 1 || len(state.Resources) != 1 || state.Resources[0] < 0 || state.Resources[0] >= len(effect.Resources) {
				return currentUnitSamplerProfileError("s%d needs one qualified Texture binding", slot)
			}
			resource := &effect.Resources[state.Resources[0]]
			if resource.TechniqueIndex != ^uint32(0) || resource.Index != uint32(parameter) ||
				(resource.ElementIndex != 0 && resource.ElementIndex != ^uint32(0)) ||
				resource.StateIndex != uint32(index) || resource.TypeID != state.TypeID || resource.ValueID != state.ValueID ||
				resource.Usage != 1 || len(resource.ReferenceParameters) != 1 {
				return currentUnitSamplerProfileError("s%d Texture is not this sampler's exact parameter reference", slot)
			}
			texture := resource.ReferenceParameters[0]
			if texture < 0 || texture >= len(effect.Parameters) {
				return currentUnitSamplerProfileError("s%d Texture parameter is unavailable", slot)
			}
			target := &effect.Parameters[texture]
			if target.TypeID < 0 || target.TypeID >= len(effect.Types) || target.Name != resource.ReferenceName {
				return currentUnitSamplerProfileError("s%d Texture metadata differs from its parameter", slot)
			}
			typ := effect.Types[target.TypeID]
			binding := profile[slot]
			if typ.Class != 4 || typ.Type != 5 || typ.Elements != 0 ||
				fxscan.CompiledAnnotationString(target.Annotations, "NTM") != binding.ntm {
				return currentUnitSamplerProfileError("s%d requires its qualified Texture/NTM binding", slot)
			}
			if binding.index >= 0 && !currentUnitShaderTextureIndex(effect, target, uint32(binding.index)) {
				return currentUnitSamplerProfileError("s%d requires its reached physical %s-map index%d", slot, binding.ntm, binding.index)
			}
		}
		if textureStates != 1 {
			return currentUnitSamplerProfileError("s%d Texture binding was not observed", slot)
		}
	}

	present := make([][14]bool, samplers)
	values := make([][14]uint32, samplers)
	for _, write := range writes {
		if uint64(write.Sampler) >= uint64(samplers) || write.ParameterIndex != parameters[write.Sampler] ||
			write.ElementIndex != 0 || write.PassStateIndex != pixelState {
			return currentUnitSamplerProfileError("has writes outside the reached PS sampler objects")
		}
		switch write.State {
		case 1, 2, 5, 6, 7:
			present[write.Sampler][write.State], values[write.Sampler][write.State] = true, write.Value
		default:
			return currentUnitSamplerProfileError("state %d has no qualified implementation in the existing profile", write.State)
		}
	}
	for slot := range parameters {
		address := profile[slot].address
		for _, field := range [][2]uint32{{1, address}, {2, address}, {5, 2}, {6, 2}, {7, 2}} {
			if !present[slot][field[0]] {
				return currentUnitSamplerProfileError("s%d state %d is inherited/unobserved; no default may supply it", slot, field[0])
			}
			if values[slot][field[0]] != field[1] {
				return currentUnitSamplerProfileError("s%d final state %d=%d differs from supported value %d", slot, field[0], values[slot][field[0]], field[1])
			}
		}
	}
	return nil
}

func currentUnitShaderTextureIndex(effect *fxscan.CompiledEffect, target *fxscan.FXParameter, index uint32) bool {
	found := false
	for _, annotation := range target.Annotations {
		if annotation.Name != "NTMIndex" {
			continue
		}
		if found || annotation.TypeID < 0 || annotation.TypeID >= len(effect.Types) ||
			annotation.ValueID < 0 || annotation.ValueID >= len(effect.Values) {
			return false
		}
		typ, value := effect.Types[annotation.TypeID], effect.Values[annotation.ValueID]
		if typ.Type != 2 || typ.Class != 0 || typ.Rows != 1 || typ.Columns != 1 || typ.Elements != 0 ||
			value.TypeID != annotation.TypeID || len(value.Words) != 1 || value.Words[0] != index {
			return false
		}
		found = true
	}
	return found
}

func currentUnitSamplerProfileError(format string, values ...any) error {
	return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("raw Unit sampler profile: "+format, values...)}
}
