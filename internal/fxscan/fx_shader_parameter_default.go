// SPDX-License-Identifier: MIT
package fxscan

import (
	"errors"
	"fmt"
)

var ErrUnsupportedFXShaderParameterDefault = errors.New("unsupported immutable FX shader parameter default")

func ResolveFXShaderParameterDefault(effect *CompiledEffect, techniqueIndex, passIndex, stateIndex int) (*FXPayload, error) {
	fail := func(format string, args ...any) (*FXPayload, error) {
		return nil, fmt.Errorf("%w: %s", ErrUnsupportedFXShaderParameterDefault, fmt.Sprintf(format, args...))
	}
	if effect == nil || techniqueIndex < 0 || techniqueIndex >= len(effect.Techniques) {
		return fail("technique index is outside the actual effect")
	}
	technique := &effect.Techniques[techniqueIndex]
	if passIndex < 0 || passIndex >= len(technique.Passes) {
		return fail("pass index is outside the actual technique")
	}
	pass := &technique.Passes[passIndex]
	if stateIndex < 0 || stateIndex >= len(pass.States) {
		return fail("state index is outside the actual pass")
	}
	state := &pass.States[stateIndex]
	kind, stage := uint32(15), "ps"
	switch state.Operation {
	case 146:
		kind, stage = 16, "vs"
	case 147:
	default:
		return fail("state is not a shader writer")
	}
	if state.Index != 0 || !fxShaderDefaultObjectValue(effect, state.TypeID, state.ValueID, kind) ||
		len(state.Resources) != 1 {
		return fail("shader state has no single nonarray stage/object receiver")
	}
	resourceIndex := state.Resources[0]
	if resourceIndex < 0 || resourceIndex >= len(effect.Resources) {
		return fail("shader resource index is outside the effect")
	}
	resource := &effect.Resources[resourceIndex]
	if uint64(resource.TechniqueIndex) != uint64(techniqueIndex) ||
		uint64(resource.Index) != uint64(passIndex) || uint64(resource.StateIndex) != uint64(stateIndex) ||
		resource.ElementIndex != ^uint32(0) || resource.TypeID != state.TypeID || resource.ValueID != state.ValueID ||
		resource.ObjectID != effect.Values[state.ValueID].ObjectIDs[0] {
		return fail("resource does not belong to this exact pass state")
	}
	if resource.Usage != 1 || resource.Payload.Kind != "parameter-name-reference" || resource.Payload.Shader != nil ||
		resource.SelectorUnknown != nil || resource.SelectorExpression != nil ||
		resource.ReferenceStatus != "exact-top-level-name-only" || resource.ReferenceName == "" ||
		len(resource.ReferenceParameters) != 1 {
		return fail("state requires a literal single parameter reference, not a selector/expression")
	}
	parameterIndex := resource.ReferenceParameters[0]
	if parameterIndex < 0 || parameterIndex >= len(effect.Parameters) {
		return fail("referenced parameter is outside the actual effect")
	}
	parameter := &effect.Parameters[parameterIndex]
	if parameter.Name != resource.ReferenceName || parameter.Flags != 0 ||
		!fxShaderDefaultObjectValue(effect, parameter.TypeID, parameter.ValueID, kind) {
		return fail("referenced parameter is not an unshared scalar %s object", stage)
	}
	names := 0
	for _, other := range effect.Parameters {
		if other.Name == resource.ReferenceName {
			names++
		}
	}
	if names != 1 {
		return fail("parameter name does not identify one top-level declaration")
	}

	if !fxShaderDefaultUniqueDeclaration(effect, parameter.ValueID) {
		return fail("parameter value is owned by another declaration slot")
	}
	objectID := effect.Values[parameter.ValueID].ObjectIDs[0]
	for i, value := range effect.Values {
		if i == parameter.ValueID {
			continue
		}
		for _, otherID := range value.ObjectIDs {
			if otherID == objectID {
				return fail("shader object is aliased by another value")
			}
		}
	}
	objectIndex := -1
	for i, object := range effect.Objects {
		if object.ObjectID == objectID {
			if objectIndex != -1 {
				return fail("shader object has multiple initializer occurrences")
			}
			objectIndex = i
		}
	}
	if objectIndex == -1 {
		return fail("shader object has no explicit initializer")
	}

	for _, write := range effect.Resources {
		if write.ObjectID == objectID {
			return fail("shader object is rewritten by a resource")
		}
	}
	payload := &effect.Objects[objectIndex].Payload
	if payload.Size == 0 {
		if payload.Kind != "null-object" || payload.Shader != nil || payload.SHA256 != SHA(nil) {
			return fail("empty initializer is not a known NULL object")
		}
		return payload, nil
	}
	if payload.Shader == nil || payload.Shader.Stage != stage {
		return fail("object initializer has no decoded %s function", stage)
	}
	return payload, nil
}

func fxShaderDefaultObjectValue(effect *CompiledEffect, typeID, valueID int, kind uint32) bool {
	if typeID < 0 || typeID >= len(effect.Types) || valueID < 0 || valueID >= len(effect.Values) {
		return false
	}
	t, v := &effect.Types[typeID], &effect.Values[valueID]
	return t.Type == kind && t.Class == 4 && t.Elements == 0 &&
		v.TypeID == typeID && len(v.ObjectIDs) == 1 && len(v.Words) == 0 && len(v.Samplers) == 0 &&
		v.ObjectIDs[0] < effect.ObjectCount
}

func fxShaderDefaultUniqueDeclaration(effect *CompiledEffect, valueID int) bool {
	owners := 0
	count := func(id int) {
		if id == valueID {
			owners++
		}
	}
	annotations := func(items []FXAnnotation) {
		for _, item := range items {
			count(item.ValueID)
		}
	}
	for _, parameter := range effect.Parameters {
		count(parameter.ValueID)
		annotations(parameter.Annotations)
	}
	for _, technique := range effect.Techniques {
		annotations(technique.Annotations)
		for _, pass := range technique.Passes {
			annotations(pass.Annotations)
			for _, state := range pass.States {
				count(state.ValueID)
			}
		}
	}
	for _, value := range effect.Values {
		for _, sampler := range value.Samplers {
			for _, state := range sampler.States {
				count(state.ValueID)
			}
		}
	}
	return owners == 1
}
