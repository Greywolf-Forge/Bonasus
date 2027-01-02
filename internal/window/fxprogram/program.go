// SPDX-License-Identifier: MIT

package fxprogram

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/fxscan"
)

type Program struct {
	Inputs        []Input
	Vertex, Pixel Bank
	Samplers      []Sampler
	Parameters    []int
	States        []State
	Source        string
}

type Bank struct {
	Rows  int
	Table fxscan.D3D9ConstantTable
}
type State struct {
	Name  string
	Value uint32
}
type Sampler struct {
	Register    uint32
	Parameter   int
	Slot        int
	ShaderMap   bool
	Repeat, Mip bool
}

func (b Bank) Bind(effect *fxscan.CompiledEffect, src fxscan.FXInputs) ([]uint32, error) {
	if b.Rows == 0 {
		return nil, nil
	}
	words := make([]uint32, 4*b.Rows)
	writes, unbound, err := fxscan.BindShaderFloatInputs(effect, &b.Table, src)
	if err != nil {
		return nil, err
	}
	if len(unbound) != 0 {
		return nil, fmt.Errorf("unbound constant %s", unbound[0].Name)
	}
	for _, write := range writes {
		if write.Register.Bank != 4 || uint64(write.Register.Component) >= uint64(len(words)) {
			return nil, errors.New("constant outside selected float bank")
		}
		words[write.Register.Component] = write.Bits
	}
	return words, nil
}

func (p *Program) keep(index int) {
	if !slices.Contains(p.Parameters, index) {
		p.Parameters = append(p.Parameters, index)
	}
}

func (p *Program) stage(e *fxscan.CompiledEffect, q *fxscan.D3D9Program, vertex bool) (*stage, error) {
	s := &stage{vertex: vertex, defined: make(map[register]uint8), declared: make(map[register]bool), constants: make(map[uint32]string), sampled: make(map[uint32]bool)}
	bank, name := &p.Pixel, "ps"
	if vertex {
		bank, name = &p.Vertex, "vs"
	}
	s.bank = "fx_" + name
	if q == nil && !vertex {
		return s, nil
	}
	if q == nil || q.Stage != name || !(q.Major == 1 && q.Minor == 1 || q.Major == 2 && q.Minor == 0) || q.OpaqueInstructions != 0 || len(q.ConstantTables) > 1 {
		return nil, fmt.Errorf("unsupported %s profile or token stream", name)
	}
	s.major = q.Major
	if len(q.ConstantTables) == 1 {
		table := &q.ConstantTables[0]
		bank.Table.Types = table.Types
		for _, c := range table.Constants {
			if c.RegisterSet == 3 {
				continue
			}
			if c.RegisterSet != 2 || c.RegisterCount == 0 || len(c.EffectParameters) != 1 || c.TypeID < 0 || c.TypeID >= len(table.Types) {
				return nil, fmt.Errorf("unresolved CTAB input %s", c.Name)
			}
			idx := c.EffectParameters[0]
			if idx < 0 || idx >= len(e.Parameters) || e.Parameters[idx].Name != c.Name {
				return nil, fmt.Errorf("stale FX parameter %s", c.Name)
			}
			typ := table.Types[c.TypeID]
			if typ.Type != 3 || typ.Class > 3 || typ.Columns == 0 || typ.Columns > 4 || typ.Rows == 0 || typ.Rows > 4 {
				return nil, fmt.Errorf("unhandled CTAB type for %s", c.Name)
			}
			width := typ.Columns
			if typ.Class == 3 {
				width = typ.Rows
			}
			end := int(c.RegisterIndex) + int(c.RegisterCount)
			if end > 256 || !vertex && end > 32 {
				return nil, fmt.Errorf("%s exceeds the %s constant bank", c.Name, name)
			}
			for i := int(c.RegisterIndex); i < end; i++ {
				r := register{2, uint32(i)}
				if s.defined[r] != 0 {
					return nil, fmt.Errorf("overlapping register c%d", i)
				}
				s.defined[r] = (1 << width) - 1
			}
			bank.Rows = max(bank.Rows, end)
			bank.Table.Constants = append(bank.Table.Constants, c)
			p.keep(idx)
		}
	}
	return s, nil
}

func (in Input) Expression() (string, error) {
	if in.Index > 0 {
		if in.Usage == 5 && in.Index == 1 {
			return "vec4(UV2,0.0,1.0)", nil
		}
		return "", fmt.Errorf("unsupported vertex input %d:%d", in.Usage, in.Index)
	}
	switch in.Usage {
	case 0:
		return "vec4(VERTEX.x,-VERTEX.z,VERTEX.y,1.0)", nil
	case 1:
		return "vec4(UV2,CUSTOM0.w,1.0)", nil
	case 2:
		return "CUSTOM3.zyxw", nil
	case 10:
		return "CUSTOM3", nil
	case 3:
		return "vec4(CUSTOM0.xyz,1.0)", nil
	case 5:
		return "vec4(UV,0.0,1.0)", nil
	case 6:

		return "vec4(CUSTOM2.xyz,1.0)", nil
	case 7:
		return "vec4(CUSTOM1.xyz,1.0)", nil
	}
	return "", fmt.Errorf("unsupported vertex input %d", in.Usage)
}

func (s *stage) emitRelativeConstants(dst *strings.Builder, rows int) {
	if !s.relative {
		return
	}
	dst.WriteString("vec4 fx_constant(float addr){\n")
	for i := uint32(0); i < 256; i++ {
		if v, ok := s.constants[i]; ok {
			fmt.Fprintf(dst, "if(addr==%d.0){return %s;}\n", i, v)
		}
	}
	if rows > 0 {
		fmt.Fprintf(dst, "if(addr>=0.0 && addr<%d.0){return %s[int(addr)];}\n", rows, s.bank)
	}
	dst.WriteString("return vec4(0.0);\n}\n")
}

func Compile(e *fxscan.CompiledEffect, ordinal int, vs, ps *fxscan.FXPayload) (*Program, error) {
	if e == nil || ordinal < 0 || ordinal >= len(e.Techniques) || len(e.Techniques[ordinal].Passes) != 1 || vs == nil || vs.Shader == nil || ps != nil && ps.Shader == nil {
		return nil, errors.New("single programmable vertex pass required")
	}
	p := new(Program)
	if err := p.pass(e, ordinal, ps == nil); err != nil {
		return nil, err
	}
	vertex, err := p.stage(e, vs.Shader, true)
	if err != nil {
		return nil, err
	}
	if err = vertex.emit(vs.Shader); err != nil {
		return nil, err
	}
	if vertex.defined[register{4, 0}] != 15 {
		return nil, errors.New("vertex program did not write complete clip position")
	}
	p.Inputs = vertex.inputs
	var pixelProgram *fxscan.D3D9Program
	if ps != nil {
		pixelProgram = ps.Shader
	}
	pixel, err := p.stage(e, pixelProgram, false)
	if err != nil {
		return nil, err
	}
	var global, entry, exit strings.Builder
	basis := slices.ContainsFunc(vertex.inputs, func(v Input) bool { return v.Usage == 6 || v.Usage == 7 })
	for _, in := range vertex.inputs {
		expr, err := in.Expression()
		if in.Usage == 1 && !basis {
			expr = "vec4(CUSTOM1.xyz,1.0)"
		}
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&entry, "vec4 %s=%s;\n", register{1, in.Register}.name(), expr)
	}
	for _, s := range []*stage{vertex, pixel} {
		rows := p.Pixel.Rows
		if s.vertex {
			rows = p.Vertex.Rows
		}
		if rows > 0 {
			fmt.Fprintf(&global, "uniform vec4 %s[%d];\n", s.bank, rows)
		}
	}
	for _, sampler := range p.Samplers {
		filter, repeat := "filter_linear", "repeat_disable"
		if sampler.Mip {
			filter += "_mipmap"
		}
		if sampler.Repeat {
			repeat = "repeat_enable"
		}
		fmt.Fprintf(&global, "uniform sampler2D fx_s%d:%s,%s;\n", sampler.Register, filter, repeat)
	}
	vertex.emitRelativeConstants(&global, p.Vertex.Rows)
	for _, r := range vertex.outputs {
		to := register{3, r.index}
		expr := r.name()
		if r.kind == 5 {
			to.kind = 1
			expr = "clamp(" + expr + ",0.0,1.0)"
		}
		bits := vertex.defined[r]
		fields := mask(bits)
		width := [...]string{"", "float", "vec2", "vec3", "vec4"}[len(fields)]
		if width == "" {
			return nil, errors.New("output has no initialized lanes")
		}
		fmt.Fprintf(&global, "varying %s %s;\n", width, varying(r))
		fmt.Fprintf(&exit, "%s=(%s).%s;\n", varying(r), expr, fields)
		pixel.defined[to] = bits
		pixel.declared[to] = true
		fmt.Fprintf(&pixel.code, "vec4 %s;\n%s.%s=%s;\n", to.name(), to.name(), fields, varying(r))
	}

	fmt.Fprintf(&exit, "vec4 fx_pos=%s;\nPOSITION=vec4(fx_pos.x,-fx_pos.y,fx_pos.w-(1.0-CLIP_SPACE_FAR)*fx_pos.z,fx_pos.w);\n", register{4, 0}.name())
	if ps != nil {
		if err = pixel.emit(ps.Shader); err != nil {
			return nil, err
		}
		out := register{8, 0}
		if pixel.major == 1 {
			out.kind = 0
		}
		if pixel.defined[out] != 15 {
			return nil, errors.New("pixel program did not write complete color")
		}
		fmt.Fprintf(&pixel.code, "vec4 fx_result=%s;\n", out.name())
	} else {
		if vertex.defined[register{5, 0}]&7 != 7 || vertex.defined[register{6, 0}]&3 != 3 {
			return nil, errors.New("fixed stage lacks vertex diffuse or UV0")
		}
		pixel.sampled[0] = true
		fmt.Fprintf(&pixel.code, "vec4 fx_result=texture(fx_s0,%s.xy);\nfx_result.rgb*=%s.rgb;\n", register{3, 0}.name(), register{1, 0}.name())
	}
	for index := range pixel.sampled {
		if !slices.ContainsFunc(p.Samplers, func(s Sampler) bool { return s.Register == index }) {
			return nil, fmt.Errorf("unbound sampler s%d", index)
		}
	}
	slices.Sort(p.Parameters)
	p.Source = global.String() + "void vertex(){\n" + entry.String() + vertex.code.String() + exit.String() + "}\nvoid fragment(){\n" + pixel.code.String()
	return p, nil
}
