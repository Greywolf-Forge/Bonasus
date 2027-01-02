// SPDX-License-Identifier: MIT
package fxscan

import (
	"fmt"
	"math"
)

type FXInputValue struct {
	Type  uint32   `json:"type"`
	Words []uint32 `json:"words"`
}

type FXInputs map[string]FXInputValue

type PresDependency struct {
	ParameterIndex int    `json:"parameter_index"`
	Name           string `json:"parameter_name"`
	Word           int    `json:"parameter_word"`
}

type PresBinding struct {
	Register      PresRegister   `json:"register"`
	Source        PresDependency `json:"source"`
	ParameterType uint32         `json:"parameter_type"`
	Bits          uint32         `json:"float32_bits"`
}

type FXUnboundConstant struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

type ShaderFloatBindingScratch struct {
	bindings []PresBinding
	unbound  []FXUnboundConstant
	used     map[PresRegister]bool

	low [16]uint64
}

func (s *ShaderFloatBindingScratch) reset() {

	clear(s.bindings[:cap(s.bindings)])
	clear(s.unbound[:cap(s.unbound)])
	s.bindings = s.bindings[:0]
	s.unbound = s.unbound[:0]
	clear(s.used)
	clear(s.low[:])
}

func BindPresInputs(e *CompiledEffect, p *PresProgram, inputs FXInputs) ([]PresBinding, error) {
	if e == nil || p == nil {
		return nil, fmt.Errorf("FXLC binding: missing effect or program")
	}
	if p.ConstantTable == nil {
		return nil, nil
	}
	b, _, err := bindFXFloatConstants(e, p.ConstantTable, inputs, 2, false, nil, nil)
	return b, err
}

func bindFXFloatConstants(e *CompiledEffect, table *D3D9ConstantTable, inputs FXInputs,
	bank uint32, numericShaderOnly bool, scratch *ShaderFloatBindingScratch, direct *[]uint32) ([]PresBinding, []FXUnboundConstant, error) {
	var bindings []PresBinding
	var unbound []FXUnboundConstant
	var used map[PresRegister]bool
	complete := false
	if scratch == nil {
		used = map[PresRegister]bool{}
	} else {
		bindings, unbound = scratch.bindings[:0], scratch.unbound[:0]
		if scratch.used == nil {
			scratch.used = map[PresRegister]bool{}
		}
		used = scratch.used
		defer func() {

			scratch.bindings, scratch.unbound = bindings, unbound
			if !complete {
				scratch.reset()
			}
		}()
	}
	for _, c := range table.Constants {
		if c.RegisterSet == 3 && numericShaderOnly {
			unbound = append(unbound, FXUnboundConstant{c.Name, "sampler binding outside numeric-constant scope"})
			continue
		}
		if c.RegisterSet != 2 {
			return nil, nil, fmt.Errorf("FXLC binding %q: unsupported register set %d", c.Name, c.RegisterSet)
		}
		if c.TypeID < 0 || c.TypeID >= len(table.Types) {
			return nil, nil, fmt.Errorf("FXLC binding %q: invalid CTAB type", c.Name)
		}
		ct := table.Types[c.TypeID]
		index := -1
		for i, p := range e.Parameters {
			if p.Name == c.Name {
				if index >= 0 {
					return nil, nil, fmt.Errorf("FXLC binding %q: ambiguous effect parameter", c.Name)
				}
				index = i
			}
		}
		if index < 0 {
			return nil, nil, fmt.Errorf("FXLC binding %q: no effect parameter", c.Name)
		}
		parameter := e.Parameters[index]
		if parameter.TypeID < 0 || parameter.TypeID >= len(e.Types) {
			return nil, nil, fmt.Errorf("FXLC binding %q: invalid effect type", c.Name)
		}
		t := e.Types[parameter.TypeID]

		matrixArray := numericShaderOnly && t.Elements > 0 && ct.Elements > 0 &&
			t.Type == 3 && ct.Type == 3 && t.Class == 2 && ct.Class == 3 &&
			t.Rows == 4 && t.Columns == 3 && ct.Rows == 4 && ct.Columns == 3 &&
			uint64(t.Elements) == uint64(ct.Elements)
		vectorArray := numericShaderOnly && t.Elements > 0 && t.Elements == uint32(ct.Elements) &&
			t.Type == 3 && ct.Type == 3 && t.Class == 1 && ct.Class == 1 && t.Rows == 1 && t.Columns == 4
		if ((t.Elements != 0 || ct.Elements > 1) && !matrixArray && !vectorArray) || len(ct.Members) != 0 ||
			(t.Type != 2 && t.Type != 3) || uint32(ct.Type) != t.Type ||
			t.Rows < 1 || t.Rows > 4 || t.Columns < 1 || t.Columns > 4 ||
			uint32(ct.Rows) != t.Rows || uint32(ct.Columns) != t.Columns {
			return nil, nil, fmt.Errorf("FXLC binding %q: unsupported type, array, or dimensions", c.Name)
		}
		words := uint64(t.Rows) * uint64(t.Columns)
		if matrixArray {

			if uint64(c.RegisterCount) != 3*uint64(t.Elements) {
				return nil, nil, fmt.Errorf("FXLC binding %q: matrix array requires full CTAB register count", c.Name)
			}
			words *= uint64(t.Elements)
		}
		if vectorArray {
			if uint32(c.RegisterCount) != t.Elements {
				return nil, nil, fmt.Errorf("FXLC binding %q: vector array requires full CTAB register count", c.Name)
			}
			words *= uint64(t.Elements)
		}
		input, ok := inputs[c.Name]
		if !ok {
			return nil, nil, fmt.Errorf("FXLC binding %q: missing explicit runtime input", c.Name)
		}
		if input.Type != t.Type || uint64(len(input.Words)) != words {
			return nil, nil, fmt.Errorf("FXLC binding %q: runtime input type or word count mismatch", c.Name)
		}
		put := func(reg, component uint32, word int) error {
			address := PresRegister{Bank: bank, Component: 4*reg + component}
			if scratch != nil && bank == 4 && address.Component < uint32(len(scratch.low)*64) {
				wordBits := &scratch.low[address.Component/64]
				mask := uint64(1) << (address.Component % 64)
				if *wordBits&mask != 0 {
					return fmt.Errorf("FXLC binding %q: overlapping CTAB component %+v", c.Name, address)
				}
				*wordBits |= mask
			} else {
				if used[address] {
					return fmt.Errorf("FXLC binding %q: overlapping CTAB component %+v", c.Name, address)
				}
				used[address] = true
			}
			bits := input.Words[word]
			if input.Type == 2 {
				bits = math.Float32bits(float32(int32(bits)))
			}
			if !presFinite(float64(math.Float32frombits(bits))) {
				return fmt.Errorf("FXLC binding %q[%d]: nonfinite inputs are outside numeric qualification", c.Name, word)
			}
			bindings = append(bindings, PresBinding{Register: address, Source: PresDependency{index, c.Name, word}, ParameterType: t.Type, Bits: bits})
			return nil
		}
		if vectorArray {
			for i := range input.Words {
				if err := put(uint32(c.RegisterIndex)+uint32(i/4), uint32(i%4), i); err != nil {
					return nil, nil, err
				}
			}
			continue
		}
		if matrixArray {

			var packed []uint32
			if direct != nil && len(table.Constants) == 1 && c.RegisterIndex == 0 {
				packed = *direct
				if cap(packed) < len(input.Words) {
					packed = make([]uint32, len(input.Words))
				}
				packed = packed[:len(input.Words)]
				*direct = packed
			}
			for element := uint32(0); element < t.Elements; element++ {
				for column := uint32(0); column < 3; column++ {
					for row := uint32(0); row < 4; row++ {
						word := 12*element + 3*row + column
						if packed != nil {
							bits := input.Words[word]
							if !presFinite(float64(math.Float32frombits(bits))) {
								return nil, nil, fmt.Errorf("FXLC binding %q[%d]: nonfinite inputs are outside numeric qualification", c.Name, word)
							}
							packed[12*element+4*column+row] = bits
						} else if err := put(uint32(c.RegisterIndex)+3*element+column, row, int(word)); err != nil {
							return nil, nil, err
						}
					}
				}
			}
			continue
		}
		if ct.Class <= 1 && t.Class <= 1 {
			if c.RegisterCount != 1 || t.Rows != 1 {
				return nil, nil, fmt.Errorf("FXLC binding %q: unsupported scalar/vector layout", c.Name)
			}
			for j := uint32(0); j < t.Columns; j++ {
				if err := put(uint32(c.RegisterIndex), j, int(j)); err != nil {
					return nil, nil, err
				}
			}
			continue
		}
		if (ct.Class != 2 && ct.Class != 3) || (t.Class != 2 && t.Class != 3) {
			return nil, nil, fmt.Errorf("FXLC binding %q: unsupported class conversion", c.Name)
		}
		major, minor := t.Rows, t.Columns
		if ct.Class == 3 {
			major, minor = t.Columns, t.Rows
		}
		if t.Type == 2 && minor < 4 {

			return nil, nil, fmt.Errorf("FXLC binding %q: integer matrix padding conversion is unsupported", c.Name)
		}
		if c.RegisterCount == 0 || uint32(c.RegisterCount) > major {
			return nil, nil, fmt.Errorf("FXLC binding %q: CTAB register count exceeds matrix", c.Name)
		}
		for i := uint32(0); i < uint32(c.RegisterCount); i++ {
			for j := uint32(0); j < minor; j++ {
				row, col := i, j
				if ct.Class == 3 {
					row, col = j, i
				}
				word := row*t.Columns + col
				if t.Class == 3 {
					word = col*t.Rows + row
				}
				if err := put(uint32(c.RegisterIndex)+i, j, int(word)); err != nil {
					return nil, nil, err
				}
			}
		}
	}
	complete = true

	resultBindings, resultUnbound := bindings, unbound
	if len(resultBindings) == 0 {
		resultBindings = nil
	}
	if len(resultUnbound) == 0 {
		resultUnbound = nil
	}
	return resultBindings, resultUnbound, nil
}

func presFinite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

func BindShaderFloatInputs(e *CompiledEffect, table *D3D9ConstantTable, inputs FXInputs) ([]PresBinding, []FXUnboundConstant, error) {
	return BindShaderFloatInputsInto(nil, e, table, inputs)
}

func BindShaderFloatInputsInto(scratch *ShaderFloatBindingScratch, e *CompiledEffect, table *D3D9ConstantTable, inputs FXInputs) ([]PresBinding, []FXUnboundConstant, error) {
	if scratch != nil {
		scratch.reset()
	}
	if e == nil || table == nil {
		return nil, nil, fmt.Errorf("shader constant binding: missing effect or CTAB")
	}
	return bindFXFloatConstants(e, table, inputs, 4, true, scratch, nil)
}

func BindShaderFloatRangeInto(dst []uint32, scratch *ShaderFloatBindingScratch, e *CompiledEffect, table *D3D9ConstantTable, inputs FXInputs, registers int) ([]uint32, error) {
	if scratch != nil {
		scratch.reset()
	}
	if e == nil || table == nil {
		return nil, fmt.Errorf("shader constant binding: missing effect or CTAB")
	}
	dst = dst[:0]
	bindings, unbound, err := bindFXFloatConstants(e, table, inputs, 4, true, scratch, &dst)
	if err != nil {
		return nil, err
	}
	n := len(dst) + len(bindings)
	if len(unbound) != 0 || registers <= 0 || n%4 != 0 || n/4 != registers {
		return nil, fmt.Errorf("shader snapshot did not fill its actual float register range")
	}
	for i, binding := range bindings {
		if binding.Register.Bank != 4 || binding.Register.Component != uint32(i) {
			return nil, fmt.Errorf("shader float register component %d is not a contiguous c0 range", i)
		}
		dst = append(dst, binding.Bits)
	}
	return dst, nil
}
