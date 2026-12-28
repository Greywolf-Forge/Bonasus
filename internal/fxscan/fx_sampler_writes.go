// SPDX-License-Identifier: MIT
package fxscan

import (
	"errors"
	"fmt"
)

var ErrUnsupportedFXSamplerWrites = errors.New("unsupported FXO literal sampler writes")

type FXSamplerWrite struct {
	Sampler           uint32 `json:"sampler"`
	State             uint32 `json:"state"`
	Value             uint32 `json:"value"`
	PassStateIndex    int    `json:"pass_state_index"`
	ParameterIndex    int    `json:"parameter_index"`
	ElementIndex      int    `json:"element_index"`
	SamplerStateIndex int    `json:"sampler_state_index"`
}

func ResolveFXPassSamplerWrites(effect *CompiledEffect, techniqueIndex, passIndex int) ([]FXSamplerWrite, error) {
	return ResolveFXPassSamplerWritesInto(nil, effect, techniqueIndex, passIndex)
}

func ResolveFXPassSamplerWritesInto(dst []FXSamplerWrite, effect *CompiledEffect, techniqueIndex, passIndex int) ([]FXSamplerWrite, error) {
	if effect == nil || techniqueIndex < 0 || techniqueIndex >= len(effect.Techniques) {
		return nil, fmt.Errorf("%w: technique index %d out of range", ErrUnsupportedFXSamplerWrites, techniqueIndex)
	}
	technique := &effect.Techniques[techniqueIndex]
	if passIndex < 0 || passIndex >= len(technique.Passes) {
		return nil, fmt.Errorf("%w: pass index %d out of range", ErrUnsupportedFXSamplerWrites, passIndex)
	}
	r := fxSamplerResolver{effect: effect, technique: techniqueIndex, pass: passIndex, writes: dst[:0]}
	for i, state := range technique.Passes[passIndex].States {
		origin := FXSamplerWrite{PassStateIndex: i, ParameterIndex: -1, ElementIndex: -1, SamplerStateIndex: -1}
		if err := r.passState(state, origin); err != nil {
			return nil, fmt.Errorf("%w: technique %d pass %d state %d: %v",
				ErrUnsupportedFXSamplerWrites, techniqueIndex, passIndex, i, err)
		}
	}
	return r.writes, nil
}

type fxSamplerResolver struct {
	effect          *CompiledEffect
	technique, pass int
	writes          []FXSamplerWrite
}

func (r *fxSamplerResolver) passState(state FXState, origin FXSamplerWrite) error {
	switch {
	case state.Operation >= 165 && state.Operation <= 177:
		return r.literal(state, state.Index, origin)
	case state.Operation == 146 || state.Operation == 147:
		return r.shader(state, origin)
	case state.Operation == 178:
		return r.inlineSampler(state, origin)
	case state.Operation < uint32(len(fxStateOperations)):

		return nil
	default:
		return fmt.Errorf("unknown state operation %d", state.Operation)
	}
}

func (r *fxSamplerResolver) value(typeID, valueID int) (*FXType, *FXValue, error) {
	if typeID < 0 || typeID >= len(r.effect.Types) || valueID < 0 || valueID >= len(r.effect.Values) {
		return nil, nil, fmt.Errorf("type/value index outside compiled effect")
	}
	t, v := &r.effect.Types[typeID], &r.effect.Values[valueID]
	if v.TypeID != typeID {
		return nil, nil, fmt.Errorf("value belongs to a different type")
	}
	return t, v, nil
}

func (r *fxSamplerResolver) literal(state FXState, sampler uint32, origin FXSamplerWrite) error {
	if len(state.Resources) != 0 {
		return fmt.Errorf("sampler state %d needs a runtime parameter/PRES resource", state.Operation)
	}
	t, v, err := r.value(state.TypeID, state.ValueID)
	if err != nil {
		return err
	}
	if t.Type < 1 || t.Type > 3 || t.Class > 3 || t.Elements != 0 || t.Rows != 1 || t.Columns != 1 ||
		len(v.Words) != 1 || len(v.ObjectIDs) != 0 || len(v.Samplers) != 0 {
		return fmt.Errorf("sampler state %d is not one literal numeric DWORD", state.Operation)
	}

	origin.Sampler, origin.State, origin.Value = sampler, state.Operation-164, v.Words[0]
	r.writes = append(r.writes, origin)
	return nil
}

func (r *fxSamplerResolver) passResource(state FXState, origin FXSamplerWrite) (*FXResource, error) {
	if len(state.Resources) != 1 || state.Resources[0] < 0 || state.Resources[0] >= len(r.effect.Resources) {
		return nil, fmt.Errorf("state requires exactly one qualified pass-owned resource")
	}
	resource := &r.effect.Resources[state.Resources[0]]
	if resource.TechniqueIndex != uint32(r.technique) || resource.Index != uint32(r.pass) ||
		resource.StateIndex != uint32(origin.PassStateIndex) || resource.TypeID != state.TypeID || resource.ValueID != state.ValueID {
		return nil, fmt.Errorf("resource belongs to another technique/pass/state/value")
	}
	return resource, nil
}

func fxSamplerType(t *FXType) bool {
	return t.Class == 4 && t.Type >= 10 && t.Type <= 14
}

func (r *fxSamplerResolver) samplerValue(t *FXType, v *FXValue) error {
	count := max(t.Elements, 1)
	if !fxSamplerType(t) || uint64(len(v.Samplers)) != uint64(count) || len(v.Words) != 0 || len(v.ObjectIDs) != 0 {
		return fmt.Errorf("sampler object has an unqualified type/element layout")
	}
	return nil
}

func (r *fxSamplerResolver) parameter(index int, name string) (*FXType, *FXValue, error) {
	if index < 0 || index >= len(r.effect.Parameters) || name == "" {
		return nil, nil, fmt.Errorf("sampler parameter binding is missing")
	}
	p := &r.effect.Parameters[index]
	if p.Name != name {
		return nil, nil, fmt.Errorf("sampler binding metadata differs from the exact parameter name")
	}
	matches := 0
	for _, candidate := range r.effect.Parameters {
		if candidate.Name == name {
			matches++
		}
	}
	if matches != 1 {
		return nil, nil, fmt.Errorf("sampler parameter binding is ambiguous")
	}
	t, v, err := r.value(p.TypeID, p.ValueID)
	if err == nil {
		err = r.samplerValue(t, v)
	}
	return t, v, err
}

func (r *fxSamplerResolver) sampler(s FXSampler, register uint32, origin FXSamplerWrite) error {
	for i, state := range s.States {
		origin.SamplerStateIndex = i
		switch {
		case state.Operation >= 165 && state.Operation <= 177:

			if err := r.literal(state, register, origin); err != nil {
				return fmt.Errorf("sampler register %d state %d: %w", register, i, err)
			}
		case state.Operation == 164:

		default:
			return fmt.Errorf("unexpected sampler-block operation %d", state.Operation)
		}
	}
	return nil
}

func (r *fxSamplerResolver) inlineSampler(state FXState, origin FXSamplerWrite) error {
	t, v, err := r.value(state.TypeID, state.ValueID)
	if err != nil {
		return err
	}
	if !fxSamplerType(t) || t.Elements != 0 {
		return fmt.Errorf("SetSampler requires a nonarray sampler object")
	}
	if len(state.Resources) != 0 {
		resource, err := r.passResource(state, origin)
		if err != nil {
			return err
		}
		if resource.Usage != 1 || len(resource.ReferenceParameters) != 1 {
			return fmt.Errorf("SetSampler requires a literal object or one qualified sampler reference")
		}
		origin.ParameterIndex = resource.ReferenceParameters[0]
		t, v, err = r.parameter(origin.ParameterIndex, resource.ReferenceName)
		if err != nil {
			return err
		}
		if t.Elements != 0 {
			return fmt.Errorf("SetSampler array reference needs an actual element selector")
		}
	}
	if err := r.samplerValue(t, v); err != nil {
		return err
	}
	origin.ElementIndex = 0
	return r.sampler(v.Samplers[0], state.Index, origin)
}

func (r *fxSamplerResolver) shader(state FXState, origin FXSamplerWrite) error {
	t, v, err := r.value(state.TypeID, state.ValueID)
	if err != nil {
		return err
	}

	if state.Index == 0 && t.Type == 2 && t.Class == 2 && t.Elements == 0 &&
		t.Rows == 1 && t.Columns == 1 && len(state.Resources) == 0 &&
		len(v.Words) == 1 && v.Words[0] == 0 && len(v.ObjectIDs) == 0 && len(v.Samplers) == 0 {
		return nil
	}
	stage, typ, base := "ps", uint32(15), uint32(0)
	if state.Operation == 146 {
		stage, typ, base = "vs", 16, 257
	}
	if state.Index != 0 || t.Type != typ || t.Class != 4 || t.Elements != 0 ||
		len(v.ObjectIDs) != 1 || len(v.Words) != 0 || len(v.Samplers) != 0 {
		return fmt.Errorf("shader state has an unqualified stage/object layout")
	}
	resource, err := r.passResource(state, origin)
	if err != nil {
		return err
	}
	payload := &resource.Payload
	if resource.Usage == 1 {
		payload, err = ResolveFXShaderParameterDefault(r.effect, r.technique, r.pass, origin.PassStateIndex)
		if err != nil {
			return err
		}
	} else if resource.Usage != 0 || resource.ObjectID != v.ObjectIDs[0] {
		return fmt.Errorf("shader requires its static pass-owned payload, not a parameter/default/selector")
	}
	if payload.Size == 0 && payload.Shader == nil {
		return nil
	}
	program := payload.Shader
	if payload.Size == 0 || program == nil || program.Stage != stage {
		return fmt.Errorf("shader payload has no qualified %s program", stage)
	}
	for _, comment := range program.Comments {

		if comment.Tag == "PRES" && comment.Size != 4 {
			return fmt.Errorf("shader PRES/skip-constant dependencies are outside the literal subset")
		}
	}
	if len(program.ConstantTables) > 1 {
		return fmt.Errorf("multiple shader CTAB tables are unqualified")
	}
	prefixEnd := program.EndOffset - 4
	if len(program.Instructions) != 0 {
		prefixEnd = program.Instructions[0].Offset
	}
	for _, table := range program.ConstantTables {
		if table.Offset < 4 || table.Offset >= prefixEnd {
			return fmt.Errorf("shader CTAB outside the initial comment prefix is unqualified")
		}
		for _, c := range table.Constants {
			if c.TypeID < 0 || c.TypeID >= len(table.Types) {
				return fmt.Errorf("shader CTAB type index out of range")
			}
			ct := &table.Types[c.TypeID]
			if c.RegisterSet != 3 {
				if ct.Class == 4 {
					return fmt.Errorf("shader object is not a qualified sampler register")
				}
				continue
			}
			if ct.Class != 4 || ct.Type < 10 || ct.Type > 14 || len(ct.Members) != 0 || len(c.EffectParameters) != 1 {
				return fmt.Errorf("CTAB sampler %q has no unambiguous object/parameter binding", c.Name)
			}
			origin.ParameterIndex = c.EffectParameters[0]
			t, v, err := r.parameter(origin.ParameterIndex, c.Name)
			if err != nil {
				return err
			}

			if uint32(c.RegisterCount) > max(t.Elements, 1) {
				return fmt.Errorf("CTAB sampler register count exceeds the parameter array")
			}
			for element := 0; element < int(c.RegisterCount); element++ {
				origin.ElementIndex = element
				register := base + uint32(c.RegisterIndex) + uint32(element)
				if err := r.sampler(v.Samplers[element], register, origin); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
