// SPDX-License-Identifier: MIT
package fxscan

import (
	"fmt"
	"strings"
)

func CompiledParameterUsed(effect *CompiledEffect, technique, parameter int) (bool, error) {
	if effect == nil || technique < 0 || technique >= len(effect.Techniques) ||
		parameter < 0 || parameter >= len(effect.Parameters) {
		return false, fmt.Errorf("FXO dependency query requires an owned technique and top-level parameter")
	}
	q := fxParameterUsage{
		effect: effect, target: parameter,
		names: make(map[string][]int), active: make(map[int]bool), done: make(map[int]bool),
	}
	for i, p := range effect.Parameters {
		q.names[p.Name] = append(q.names[p.Name], i)
	}

	for _, pass := range effect.Techniques[technique].Passes {
		for _, state := range pass.States {
			if used, err := q.state(state); used || err != nil {
				return used, err
			}
		}
	}
	return false, nil
}

type fxParameterUsage struct {
	effect       *CompiledEffect
	target       int
	names        map[string][]int
	active, done map[int]bool
}

func (q *fxParameterUsage) state(state FXState) (bool, error) {
	t := q.effect.Types[state.TypeID]
	if len(state.Resources) == 0 {
		if fxUsageSampler(t) {
			return q.sampler(q.effect.Values[state.ValueID])
		}
		if t.Type == 15 || t.Type == 16 {
			return false, fmt.Errorf("FXO dependency state %d requires its shader object evaluator", state.Offset)
		}
		return false, nil
	}
	if len(state.Resources) != 1 {
		return false, fmt.Errorf("FXO dependency state %d has unsupported resource replacement", state.Offset)
	}
	r := q.effect.Resources[state.Resources[0]]
	switch r.Usage {
	case 1, 2:
		if len(r.ReferenceParameters) != 1 {
			return false, fmt.Errorf("FXO dependency state %d has no unique owned parameter", state.Offset)
		}
		if used, err := q.parameter(r.ReferenceParameters[0]); used || err != nil {
			return used, err
		}
		if r.Usage == 1 {
			return false, nil
		}

		if r.SelectorExpression == nil {
			return false, fmt.Errorf("FXO dependency state %d requires selector FXLC inputs", state.Offset)
		}
		return q.pres(*r.SelectorExpression, "selector FXLC")
	case 0:
		if t.Type == 15 || t.Type == 16 {
			return q.shader(r.Payload)
		}
		return q.pres(r.Payload, "FXLC")
	default:
		return false, fmt.Errorf("FXO dependency state %d has unsupported usage %d", state.Offset, r.Usage)
	}
}

func (q *fxParameterUsage) parameter(index int) (bool, error) {
	if index == q.target {
		return true, nil
	}
	if q.done[index] {
		return false, nil
	}
	if q.active[index] {
		return false, fmt.Errorf("FXO dependency cycle at parameter %d", index)
	}
	if len(q.active) >= 128 {
		return false, fmt.Errorf("FXO dependency nesting exceeds 128 parameters")
	}
	q.active[index] = true
	defer delete(q.active, index)
	p := q.effect.Parameters[index]
	t := q.effect.Types[p.TypeID]
	if fxUsageSampler(t) {
		if used, err := q.sampler(q.effect.Values[p.ValueID]); used || err != nil {
			return used, err
		}
	} else if t.Type == 15 || t.Type == 16 {
		if used, err := q.shaderParameter(index, p, t); used || err != nil {
			return used, err
		}
	}
	q.done[index] = true
	return false, nil
}

func (q *fxParameterUsage) shaderParameter(index int, p FXParameter, t FXType) (bool, error) {
	value := q.effect.Values[p.ValueID]
	if t.Class != 4 || uint32(len(value.ObjectIDs)) != max(t.Elements, 1) {
		return false, fmt.Errorf("FXO dependency parameter %s has unsupported shader object shape", p.Name)
	}
	initializer := -1
	for i, resource := range q.effect.Resources {
		if len(resource.ReferenceParameters) != 1 || resource.ReferenceParameters[0] != index {
			continue
		}
		if t.Elements != 0 && resource.Usage == 1 {
			return false, fmt.Errorf("FXO dependency parameter %s requires its array root shader evaluator", p.Name)
		}
		if initializer < 0 && ((t.Elements == 0 && resource.Usage == 1) ||
			(t.Elements != 0 && resource.Usage == 2)) {
			initializer = i
		}
	}
	if initializer < 0 {
		return false, fmt.Errorf("FXO dependency parameter %s has no qualified shader initializer", p.Name)
	}

	for _, id := range value.ObjectIDs {
		var payload *FXPayload
		for i := range q.effect.Objects {
			object := &q.effect.Objects[i]
			if object.ObjectID != id {
				continue
			}
			if payload != nil {
				return false, fmt.Errorf("FXO dependency parameter %s has ambiguous shader object %d", p.Name, id)
			}
			payload = &object.Payload
		}
		if payload == nil {
			return false, fmt.Errorf("FXO dependency parameter %s lacks its owned shader object %d", p.Name, id)
		}

		for _, resource := range q.effect.Resources[:initializer+1] {
			if resource.ObjectID == id {
				return false, fmt.Errorf("FXO dependency parameter %s has a shader object rewrite before its initializer", p.Name)
			}
		}
		if payload.Size == 0 {

			rewritten := false
			for _, resource := range q.effect.Resources[initializer+1:] {
				rewritten = rewritten || resource.ObjectID == id
				if rewritten && len(resource.ReferenceParameters) == 1 &&
					resource.ReferenceParameters[0] == index &&
					((t.Elements == 0 && resource.Usage == 1) || (t.Elements != 0 && resource.Usage == 2)) {
					return false, fmt.Errorf("FXO dependency parameter %s has a NULL shader object requiring its later initializer", p.Name)
				}
			}
		}
		if used, err := q.shader(*payload); used || err != nil {
			return used, err
		}
	}
	return false, nil
}

func (q *fxParameterUsage) sampler(value FXValue) (bool, error) {

	for _, sampler := range value.Samplers {
		for _, state := range sampler.States {
			if used, err := q.state(state); used || err != nil {
				return used, err
			}
		}
	}
	return false, nil
}

func fxUsageSampler(t FXType) bool { return t.Class == 4 && t.Type >= 10 && t.Type <= 14 }

func (q *fxParameterUsage) shader(payload FXPayload) (bool, error) {
	if payload.Size == 0 {
		return false, nil
	}
	program := payload.Shader
	if program == nil {
		return false, fmt.Errorf("FXO dependency payload %d has no decoded shader", payload.Offset)
	}
	if len(program.ConstantTables) > 1 {
		return false, fmt.Errorf("FXO dependency payload %d has multiple CTAB sections", payload.Offset)
	}
	for _, table := range program.ConstantTables {
		if used, err := q.constants(table, false); used || err != nil {
			return used, err
		}
	}

	for _, comment := range program.Comments {
		if comment.Tag == "PRES" {
			if comment.Size == 4 {
				return false, nil
			}
			return q.pres(payload, "PRES")
		}
	}
	return false, nil
}

func (q *fxParameterUsage) pres(payload FXPayload, context string) (bool, error) {
	if payload.Size == 0 {
		return false, nil
	}
	if payload.preshaderErr != nil {
		return false, fmt.Errorf("FXO dependency %s payload %d: %w", context, payload.Offset, payload.preshaderErr)
	}
	p := payload.preshader
	if p == nil {
		return false, fmt.Errorf("FXO dependency payload %d requires decoded %s inputs", payload.Offset, context)
	}
	if p.Bytes == 0 {
		return false, nil
	}
	if p.Version != 0x46580200 && p.Version != 0x46580201 {
		return false, fmt.Errorf("FXO dependency %s payload %d has unsupported version %#x", context, payload.Offset, p.Version)
	}

	hasFXLC := false
	for _, section := range p.Sections {
		if section.Tag == "FXLC" {
			hasFXLC = true
			break
		}
	}
	if !hasFXLC {
		return false, nil
	}

	if len(p.ImmediateBits)%4 != 0 {
		return false, fmt.Errorf("FXO dependency %s payload %d has invalid CLIT count %d", context, payload.Offset, len(p.ImmediateBits))
	}
	if p.ConstantTable == nil {
		return false, nil
	}
	return q.constants(*p.ConstantTable, true)
}

func (q *fxParameterUsage) constants(table D3D9ConstantTable, pres bool) (bool, error) {
	for _, constant := range table.Constants {
		matches := q.names[constant.Name]
		if len(matches) == 0 {

			if split := strings.IndexAny(constant.Name, ".[@"); split > 0 &&
				len(q.names[constant.Name[:split]]) != 0 {
				return false, fmt.Errorf("FXO dependency constant %s requires nested parameter resolution", constant.Name)
			}
			continue
		}
		if len(matches) != 1 {
			return false, fmt.Errorf("FXO dependency constant %s is ambiguous", constant.Name)
		}
		if constant.TypeID < 0 || constant.TypeID >= len(table.Types) {
			return false, fmt.Errorf("FXO dependency constant %s has invalid CTAB type", constant.Name)
		}
		p := q.effect.Parameters[matches[0]]
		if err := fxUsageInputBinding(q.effect.Types[p.TypeID], table.Types[constant.TypeID], constant, pres); err != nil {
			return false, err
		}
		if used, err := q.parameter(matches[0]); used || err != nil {
			return used, err
		}
	}
	return false, nil
}

func fxUsageInputBinding(parameter FXType, constant D3D9ConstantType, c D3D9Constant, pres bool) error {
	blocked := func() error {
		return fmt.Errorf("FXO dependency constant %s requires unsupported effect/CTAB binding", c.Name)
	}
	if constant.Class == 4 {

		if c.RegisterSet != 3 || !fxUsageSampler(parameter) ||
			constant.Type < 10 || constant.Type > 14 ||
			uint32(c.RegisterCount) > max(parameter.Elements, 1) {
			return blocked()
		}
		return nil
	}
	matrix := func(class uint32) bool { return class == 2 || class == 3 }
	if parameter.Type < 1 || parameter.Type > 3 || uint32(constant.Type) != parameter.Type ||
		len(constant.Members) != 0 || c.RegisterSet > 2 ||
		parameter.Rows == 0 || parameter.Rows > 4 || parameter.Columns == 0 || parameter.Columns > 4 ||
		uint32(constant.Rows) != parameter.Rows || uint32(constant.Columns) != parameter.Columns ||
		max(uint32(constant.Elements), 1) != max(parameter.Elements, 1) ||
		(uint32(constant.Class) != parameter.Class && !(matrix(uint32(constant.Class)) && matrix(parameter.Class))) {
		return blocked()
	}

	wantSet := parameter.Type - 1
	if !pres && uint32(c.RegisterSet) != wantSet {
		return blocked()
	}
	count := max(parameter.Elements, 1)
	if c.RegisterSet == 0 {
		count *= parameter.Rows * parameter.Columns
	} else {
		switch constant.Class {
		case 0, 1:
		case 2:
			count *= parameter.Rows
		case 3:
			count *= parameter.Columns
		default:
			return blocked()
		}
	}
	if parameter.Type == 3 && parameter.Elements == 0 &&
		matrix(parameter.Class) && matrix(uint32(constant.Class)) {

		if c.RegisterCount == 0 || uint32(c.RegisterCount) > count {
			return blocked()
		}
		return nil
	}
	if uint32(c.RegisterCount) != count {
		return blocked()
	}
	return nil
}
