// SPDX-License-Identifier: MIT
package fxscan

import (
	"fmt"
	"math"
	"sort"
)

type PresValue struct {
	Register     PresRegister     `json:"register"`
	Bits         uint32           `json:"float32_bits"`
	Number       float32          `json:"value"`
	Dependencies []PresDependency `json:"dependencies,omitempty"`
}

type PresExecution struct {
	Status          string      `json:"status"`
	ArithmeticModel string      `json:"arithmetic_model"`
	Writes          []PresValue `json:"output_writes"`
	Temporaries     []PresValue `json:"temporary_writes,omitempty"`
}

type presCell struct {
	value float64
	deps  []PresDependency
}

func EvaluatePres(p *PresProgram, bindings []PresBinding) (*PresExecution, error) {
	if p == nil || p.ArithmeticStatus != presArithmeticSupported {
		return nil, fmt.Errorf("FXLC evaluation: program is outside the supported arithmetic subset")
	}
	for _, in := range p.Instructions {
		if s := presInstructionStatus(in); s != presArithmeticSupported {
			return nil, fmt.Errorf("FXLC evaluation at %d: %s", in.Offset, s)
		}
	}
	cells := map[PresRegister]presCell{}
	for i, bits := range p.ImmediateBits {
		v := math.Float64frombits(bits)
		if !presFinite(v) {
			return nil, fmt.Errorf("FXLC evaluation: nonfinite CLIT component %d", i)
		}
		cells[PresRegister{1, uint32(i)}] = presCell{value: v}
	}
	for _, b := range bindings {
		if b.Register.Bank != 2 {
			return nil, fmt.Errorf("FXLC evaluation: unsupported input binding bank %d", b.Register.Bank)
		}
		if _, ok := cells[b.Register]; ok {
			return nil, fmt.Errorf("FXLC evaluation: duplicate input binding %+v", b.Register)
		}
		v := float64(math.Float32frombits(b.Bits))
		if !presFinite(v) {
			return nil, fmt.Errorf("FXLC evaluation: nonfinite bound input")
		}
		cells[b.Register] = presCell{v, []PresDependency{b.Source}}
	}
	work := 128 * (len(p.Instructions) + len(bindings) + len(p.ImmediateBits) + 1)
	read := func(o PresOperand, component uint32) (presCell, error) {
		if o.Relative != nil || uint64(o.Register.Component)+uint64(component) > math.MaxUint32 {
			return presCell{}, fmt.Errorf("FXLC evaluation: unsupported or overflowing address")
		}
		address := PresRegister{o.Register.Bank, o.Register.Component + component}
		v, ok := cells[address]
		if !ok {
			return presCell{}, fmt.Errorf("FXLC evaluation: undefined register component %+v", address)
		}
		work -= len(v.deps) + 1
		if work < 0 {
			return presCell{}, fmt.Errorf("FXLC evaluation: dependency work budget exceeded")
		}
		return v, nil
	}
	written := map[PresRegister]PresValue{}
	write := func(address PresRegister, value float64, deps []PresDependency) error {
		f := float32(value)
		if !presFinite(value) || !presFinite(float64(f)) {
			return fmt.Errorf("FXLC evaluation: nonfinite result is outside numeric qualification")
		}
		deps = presUniqueDependencies(deps)
		cells[address] = presCell{float64(f), deps}
		written[address] = PresValue{address, math.Float32bits(f), f, deps}
		return nil
	}
	for _, in := range p.Instructions {
		if in.Opcode == 0x500 {

			var sum float64
			var deps []PresDependency
			for j := uint32(0); j < in.Components; j++ {
				first := j
				if in.Scalar {
					first = 0
				}
				a, err := read(in.Inputs[0], first)
				if err != nil {
					return nil, err
				}
				b, err := read(in.Inputs[1], j)
				if err != nil {
					return nil, err
				}
				product := float64(a.value * b.value)
				sum = float64(sum + product)
				deps = append(deps, a.deps...)
				deps = append(deps, b.deps...)
			}
			if err := write(in.Output.Register, sum, deps); err != nil {
				return nil, err
			}
			continue
		}

		for j := uint32(0); j < in.Components; j++ {
			first := j
			if in.Scalar {
				first = 0
			}
			v, err := read(in.Inputs[0], first)
			if err != nil {
				return nil, err
			}
			if in.Opcode == 0x101 {
				v.value = -v.value
			}
			address := PresRegister{in.Output.Register.Bank, in.Output.Register.Component + j}
			if err := write(address, v.value, v.deps); err != nil {
				return nil, err
			}
		}
	}
	r := &PresExecution{Status: "evaluated-FXLC-register-effects-only", ArithmeticModel: "finite float64 operations; float32 constants, temporaries and output stores; no original-D3DX parity claim"}
	for _, v := range presSortedValues(written) {
		if v.Register.Bank == 7 {
			r.Temporaries = append(r.Temporaries, v)
		} else {
			r.Writes = append(r.Writes, v)
		}
	}
	return r, nil
}

func presInstructionStatus(in PresInstruction) string {
	inputs := 1
	if in.Opcode == 0x500 {
		inputs = 2
	} else if in.Opcode != 0x100 && in.Opcode != 0x101 {
		return "unsupported-opcode"
	}
	if len(in.Inputs) != inputs {
		return "unsupported-opcode-arity"
	}
	if in.Token&0x000f0000 != 0 || in.Components < 1 || in.Components > 4 {
		return "unsupported-instruction-flags-or-component-count"
	}
	for _, o := range append(append([]PresOperand(nil), in.Inputs...), in.Output) {
		if o.Relative != nil {
			return "unsupported-relative-addressing"
		}
		if o.Register.Bank != 1 && o.Register.Bank != 2 && o.Register.Bank != 4 && o.Register.Bank != 7 {
			return "unsupported-register-bank"
		}
	}
	if in.Output.Register.Bank != 4 && in.Output.Register.Bank != 7 {
		return "unsupported-output-bank"
	}
	if in.Opcode != 0x500 && uint64(in.Output.Register.Component%4)+uint64(in.Components) > 4 {
		return "unsupported-cross-register-output"
	}
	return presArithmeticSupported
}

func presUniqueDependencies(in []PresDependency) []PresDependency {
	set := map[PresDependency]bool{}
	for _, d := range in {
		set[d] = true
	}
	out := make([]PresDependency, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ParameterIndex != out[j].ParameterIndex {
			return out[i].ParameterIndex < out[j].ParameterIndex
		}
		if out[i].Word != out[j].Word {
			return out[i].Word < out[j].Word
		}
		return out[i].Name < out[j].Name
	})
	return out
}

func presSortedValues(values map[PresRegister]PresValue) []PresValue {
	out := make([]PresValue, 0, len(values))
	for _, v := range values {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Register.Bank != out[j].Register.Bank {
			return out[i].Register.Bank < out[j].Register.Bank
		}
		return out[i].Register.Component < out[j].Register.Component
	})
	return out
}
