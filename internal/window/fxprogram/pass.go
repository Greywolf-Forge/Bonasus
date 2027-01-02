// SPDX-License-Identifier: MIT
package fxprogram

import (
	"errors"
	"fmt"
	"strings"

	"bonasusx5/internal/fxscan"
)

func (p *Program) pass(e *fxscan.CompiledEffect, ordinal int, fixed bool) error {
	writes, err := fxscan.ResolveFXPassSamplerWrites(e, ordinal, 0)
	if err != nil {
		return err
	}
	type binding struct {
		index  int
		states [14]uint32
	}
	var slots [16]*binding
	for _, w := range writes {
		if w.Sampler >= 16 || w.ParameterIndex < 0 || w.ParameterIndex >= len(e.Parameters) || w.ElementIndex != 0 || w.State < 1 || w.State == 4 || w.State > 7 {
			return fmt.Errorf("unhandled sampler %d state %d", w.Sampler, w.State)
		}
		b := slots[w.Sampler]
		if b == nil {
			b = &binding{index: w.ParameterIndex}
			slots[w.Sampler] = b
		}
		if b.index != w.ParameterIndex {
			return fmt.Errorf("changed sampler parameter for s%d", w.Sampler)
		}
		b.states[w.State] = w.Value
	}
	for i, b := range slots {
		if b == nil {
			continue
		}
		register := uint32(i)
		s, err := sampler(e, b.index)
		if err != nil {
			return err
		}
		v := b.states
		if v[1] != v[2] || v[1] != 1 && v[1] != 3 || v[3] != 0 && v[3] != v[1] || v[5] != 2 || v[6] != 2 || v[7] != 0 && v[7] != 2 {
			return fmt.Errorf("unhandled sampler s%d states %v", register, v[1:8])
		}
		s.Register, s.Repeat, s.Mip = register, v[1] == 1, v[7] == 2
		p.keep(s.Parameter)
		p.Samplers = append(p.Samplers, s)
	}
	var modulate, texture bool
	for _, state := range e.Techniques[ordinal].Passes[0].States {
		if state.Name == "Vertexshader" || state.Name == "Pixelshader" || state.Name == "Sampler" {
			continue
		}
		if state.ValueID < 0 || state.ValueID >= len(e.Values) || len(e.Values[state.ValueID].Words) != 1 || len(state.Resources) != 0 {
			return fmt.Errorf("non-literal state %s", state.Name)
		}
		v := e.Values[state.ValueID].Words[0]
		switch state.Name {
		case "D3DRS_ZENABLE", "D3DRS_ZWRITEENABLE", "D3DRS_ZFUNC", "D3DRS_ALPHABLENDENABLE", "D3DRS_ALPHATESTENABLE", "D3DRS_ALPHAFUNC", "D3DRS_ALPHAREF", "D3DRS_SRCBLEND", "D3DRS_DESTBLEND":
			if state.Index != 0 {
				return fmt.Errorf("indexed render state %s", state.Name)
			}
			p.States = append(p.States, State{state.Name, v})
		case "D3DTSS_TEXCOORDINDEX":
			if state.Index != v || fixed {
				return errors.New("unhandled coordinate generation")
			}
		case "D3DTSS_TEXTURETRANSFORMFLAGS":

			if fixed || v != 0 && v != 256 {
				return errors.New("unhandled texture coordinate projection")
			}
		case "D3DRS_LIGHTING":
			if !fixed || v != 1 {
				return errors.New("unhandled lighting state")
			}
		case "D3DTSS_COLOROP", "D3DTSS_COLORARG0", "D3DTSS_COLORARG1":
			if !fixed || state.Index != 0 {
				return errors.New("unhandled fixed texture stage")
			}
			switch state.Name {
			case "D3DTSS_COLOROP":
				modulate = v == 4
			case "D3DTSS_COLORARG1":
				texture = v == 2
			case "D3DTSS_COLORARG0":
				if v != 0 {
					return errors.New("unhandled fixed argument")
				}
			}
		default:
			return fmt.Errorf("unsupported effect pass state %q", state.Name)
		}
	}
	if fixed && (!modulate || !texture || len(p.Samplers) != 1 || p.Samplers[0].Register != 0) {
		return errors.New("unhandled fixed color operation")
	}
	return nil
}

func sampler(e *fxscan.CompiledEffect, index int) (Sampler, error) {
	var s Sampler
	v := e.Parameters[index].ValueID
	if v < 0 || v >= len(e.Values) || len(e.Values[v].Samplers) != 1 {
		return s, errors.New("expected one sampler value")
	}
	found := false
	for i, state := range e.Values[v].Samplers[0].States {
		if state.Operation != 164 {
			continue
		}
		if found || len(state.Resources) != 1 || state.Resources[0] < 0 || state.Resources[0] >= len(e.Resources) {
			return s, errors.New("missing or ambiguous sampler texture reference")
		}
		r := e.Resources[state.Resources[0]]
		if r.Usage != 1 || r.Index != uint32(index) || r.StateIndex != uint32(i) || r.ElementIndex != 0 || len(r.ReferenceParameters) != 1 {
			return s, errors.New("unresolved sampler texture binding")
		}
		s.Parameter = r.ReferenceParameters[0]
		if s.Parameter < 0 || s.Parameter >= len(e.Parameters) || e.Parameters[s.Parameter].Name != r.ReferenceName {
			return s, errors.New("changed sampler texture parameter")
		}
		found = true
	}
	if !found {
		return s, errors.New("no texture in sampler")
	}
	param := e.Parameters[s.Parameter]
	if param.TypeID < 0 || param.TypeID >= len(e.Types) || e.Types[param.TypeID].Type != 5 {
		return s, fmt.Errorf("nontexture sampler source %s", param.Name)
	}
	var role string
	indexed := false
	for _, a := range param.Annotations {
		switch strings.ToLower(a.Name) {
		case "ntm":
			if role != "" || a.String == nil {
				return s, errors.New("invalid NTM annotation")
			}
			role = strings.ToLower(*a.String)
		case "ntmindex":
			if indexed || a.ValueID < 0 || a.ValueID >= len(e.Values) || len(e.Values[a.ValueID].Words) != 1 {
				return s, errors.New("invalid NTM index")
			}
			s.Slot = int(e.Values[a.ValueID].Words[0])
			indexed = true
		}
	}
	switch role {
	case "base":
		if s.Slot != 0 {
			return s, errors.New("nonzero base index")
		}
	case "detail", "dark", "gloss", "glow", "bump":
		if s.Slot != 0 {
			return s, errors.New("nonzero material texture index")
		}
		s.Slot = map[string]int{"dark": 1, "detail": 2, "gloss": 3, "glow": 4, "bump": 5}[role]
	case "shader":
		s.ShaderMap = true
	case "decal":
		s.Slot += 6
	default:
		return s, fmt.Errorf("unresolved NTM %q for %s", role, param.Name)
	}
	return s, nil
}
