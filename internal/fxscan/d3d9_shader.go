// SPDX-License-Identifier: MIT
package fxscan

import (
	"encoding/binary"
	"fmt"
)

type D3D9Program struct {
	Schema             string              `json:"schema"`
	ContainerOffset    int                 `json:"container_offset"`
	VersionToken       uint32              `json:"version_token"`
	Profile            string              `json:"profile"`
	Stage              string              `json:"stage"`
	Major              uint8               `json:"major"`
	Minor              uint8               `json:"minor"`
	Instructions       []D3D9Instruction   `json:"instructions"`
	Comments           []D3D9Comment       `json:"comments,omitempty"`
	ConstantTables     []D3D9ConstantTable `json:"constant_tables,omitempty"`
	EndOffset          int                 `json:"end_offset"`
	OpaqueInstructions int                 `json:"opaque_instructions"`
	OpaqueComments     int                 `json:"opaque_comments"`
	Status             string              `json:"status"`
	Validation         string              `json:"validation"`
	Execution          string              `json:"execution"`
}

type D3D9Instruction struct {
	Offset         int              `json:"byte_offset"`
	Token          uint32           `json:"token"`
	Opcode         uint16           `json:"opcode"`
	Mnemonic       string           `json:"mnemonic"`
	Controls       uint8            `json:"controls"`
	Predicated     bool             `json:"predicated,omitempty"`
	Coissue        bool             `json:"coissue,omitempty"`
	OperandWords   []uint32         `json:"operand_words,omitempty"`
	Operands       []D3D9Operand    `json:"operands,omitempty"`
	Declaration    *D3D9Declaration `json:"declaration,omitempty"`
	ImmediateWords []uint32         `json:"immediate_words,omitempty"`
	ImmediateType  string           `json:"immediate_type,omitempty"`
	Status         string           `json:"status"`
}

type D3D9Operand struct {
	Offset              int          `json:"byte_offset"`
	Role                string       `json:"role"`
	Token               uint32       `json:"token"`
	RegisterType        uint32       `json:"register_type"`
	RegisterName        string       `json:"register_type_name"`
	RegisterNumber      uint32       `json:"register_number"`
	Swizzle             *uint8       `json:"swizzle,omitempty"`
	SourceModifier      *uint8       `json:"source_modifier,omitempty"`
	WriteMask           *uint8       `json:"write_mask,omitempty"`
	DestinationModifier *uint8       `json:"destination_modifier,omitempty"`
	DestinationShift    *uint8       `json:"destination_shift,omitempty"`
	Relative            bool         `json:"relative,omitempty"`
	RelativeAddress     *D3D9Operand `json:"relative_address,omitempty"`
	ImplicitRelative    string       `json:"implicit_relative,omitempty"`
}

type D3D9Declaration struct {
	Token       uint32 `json:"token"`
	Usage       uint32 `json:"usage"`
	UsageIndex  uint32 `json:"usage_index"`
	TextureType uint32 `json:"texture_type"`
}

type D3D9Comment struct {
	Offset        int    `json:"byte_offset"`
	Size          int    `json:"payload_bytes"`
	SHA256        string `json:"sha256"`
	Tag           string `json:"tag,omitempty"`
	Kind          string `json:"kind"`
	ConstantTable *int   `json:"constant_table_index,omitempty"`
}

var d3d9OpcodeNames = map[uint16]string{
	0: "nop", 1: "mov", 2: "add", 3: "sub", 4: "mad", 5: "mul", 6: "rcp", 7: "rsq",
	8: "dp3", 9: "dp4", 10: "min", 11: "max", 12: "slt", 13: "sge", 14: "exp", 15: "log",
	16: "lit", 17: "dst", 18: "lrp", 19: "frc", 20: "m4x4", 21: "m4x3", 22: "m3x4", 23: "m3x3", 24: "m3x2",
	25: "call", 26: "callnz", 27: "loop", 28: "ret", 29: "endloop", 30: "label", 31: "dcl", 32: "pow",
	33: "crs", 34: "sgn", 35: "abs", 36: "nrm", 37: "sincos", 38: "rep", 39: "endrep", 40: "if",
	41: "ifc", 42: "else", 43: "endif", 44: "break", 45: "breakc", 46: "mova", 47: "defb", 48: "defi",
	64: "texcoord", 65: "texkill", 66: "tex", 67: "texbem", 68: "texbeml", 69: "texreg2ar", 70: "texreg2gb",
	71: "texm3x2pad", 72: "texm3x2tex", 73: "texm3x3pad", 74: "texm3x3tex", 75: "texm3x3diff",
	76: "texm3x3spec", 77: "texm3x3vspec", 78: "expp", 79: "logp", 80: "cnd", 81: "def",
	82: "texreg2rgb", 83: "texdp3tex", 84: "texm3x2depth", 85: "texdp3", 86: "texm3x3", 87: "texdepth",
	88: "cmp", 89: "bem", 90: "dp2add", 91: "dsx", 92: "dsy", 93: "texldd", 94: "setp", 95: "texldl", 96: "breakp",
	0xfffd: "phase",
}

type d3d9Shape struct {
	dst, src, immediate int
	declaration         bool
}

func shaderShape(op uint16, major, minor uint8) (d3d9Shape, bool) {
	s := d3d9Shape{dst: 1}
	switch op {
	case 0, 28, 29, 39, 42, 43, 44, 0xfffd:
		s.dst = 0
	case 25, 30, 38, 40, 96:
		s.dst = 0
		s.src = 1
	case 26, 27, 41, 45:
		s.dst = 0
		s.src = 2
	case 31:
		s.declaration = true
	case 47:
		s.immediate = 1
	case 48, 81:
		s.immediate = 4
	case 1, 6, 7, 14, 15, 16, 19, 35, 36, 46, 78, 79, 91, 92:
		s.src = 1
	case 2, 3, 5, 8, 9, 10, 11, 12, 13, 17, 20, 21, 22, 23, 24, 32, 33, 76, 89, 94, 95:
		s.src = 2
	case 4, 18, 80, 88, 90:
		s.src = 3
	case 34, 37:
		s.src = 3
		if major >= 3 {
			s.src = 1
		}
	case 64:
		if major == 1 && minor >= 4 {
			s.src = 1
		}
	case 65, 87:
	case 66:
		if major >= 2 {
			s.src = 2
		} else if minor >= 4 {
			s.src = 1
		}
	case 67, 68, 69, 70, 71, 72, 73, 74, 75, 77, 82, 83, 84, 85, 86:
		s.src = 1
	case 93:
		s.src = 4
	default:
		return d3d9Shape{}, false
	}
	return s, true
}

func d3d9Words(b []byte) []uint32 {
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = binary.LittleEndian.Uint32(b[i*4:])
	}
	return w
}

func decodeD3D9Shader(b []byte) (*D3D9Program, error) {
	if len(b) < 8 || len(b)%4 != 0 {
		return nil, fmt.Errorf("D3D9: truncated or unaligned shader stream")
	}
	w := d3d9Words(b)
	v := w[0]
	p := &D3D9Program{Schema: "bonasus/d3d9-token-structure/v1", VersionToken: v, Major: uint8(v >> 8), Minor: uint8(v), Status: "decoded-token-structure", Validation: "not-device-validated; profile legality, dataflow and arithmetic not certified", Execution: "not-executed"}
	switch v >> 16 {
	case 0xfffe:
		p.Stage = "vs"
	case 0xffff:
		p.Stage = "ps"
	default:
		return nil, fmt.Errorf("D3D9: invalid version 0x%08x", v)
	}
	p.Profile = fmt.Sprintf("%s_%d_%d", p.Stage, p.Major, p.Minor)
	if p.Major < 1 || p.Major > 3 {
		return nil, fmt.Errorf("D3D9: unsupported major version %d", p.Major)
	}
	for at := 1; at < len(w); {
		token := w[at]
		op := uint16(token)
		start := at
		at++
		if op == 0xffff {
			if token != 0x0000ffff || at != len(w) {
				return nil, fmt.Errorf("D3D9: invalid END or trailing bytes at %d", start*4)
			}
			p.EndOffset = at * 4
			return p, nil
		}
		if op == 0xfffe {
			n := int((token >> 16) & 0x7fff)
			if token>>31 != 0 || n > len(w)-at {
				return nil, fmt.Errorf("D3D9: comment overflow at %d", start*4)
			}
			payload := b[at*4 : (at+n)*4]
			c := D3D9Comment{Offset: start * 4, Size: len(payload), SHA256: SHA(payload), Kind: "opaque-comment"}
			if len(payload) >= 4 {
				printable := true
				for _, x := range payload[:4] {
					if x < 32 || x > 126 {
						printable = false
					}
				}
				if printable {
					c.Tag = string(payload[:4])
				} else {
					c.Tag = fmt.Sprintf("0x%08x", w[at])
				}
				if c.Tag == "CTAB" {
					table, err := decodeD3D9CTAB(payload[4:])
					if err != nil {
						return nil, fmt.Errorf("D3D9: CTAB at %d: %w", at*4, err)
					}
					table.Offset = (at + 1) * 4
					if table.Version != v {
						return nil, fmt.Errorf("D3D9: CTAB version 0x%08x conflicts with shader 0x%08x", table.Version, v)
					}
					index := len(p.ConstantTables)
					c.ConstantTable = &index
					c.Kind = "decoded-CTAB"
					p.ConstantTables = append(p.ConstantTables, *table)
				} else if c.Tag == "PRES" || c.Tag == "FXLC" || c.Tag == "PRSI" || c.Tag == "CLIT" {
					c.Kind = "opaque-" + c.Tag
				}
			}
			if c.ConstantTable == nil {
				p.OpaqueComments++
			}
			p.Comments = append(p.Comments, c)
			at += n
			continue
		}
		if token>>31 != 0 {
			return nil, fmt.Errorf("D3D9: operand in instruction position at %d", start*4)
		}
		shape, known := shaderShape(op, p.Major, p.Minor)
		n := int((token >> 24) & 15)
		if p.Major < 2 {
			if !known {
				return nil, fmt.Errorf("D3D9: unknown legacy opcode %d at %d; cannot infer boundary", op, start*4)
			}
			if n != 0 || token&(1<<28) != 0 {
				return nil, fmt.Errorf("D3D9: length/predicate in legacy instruction at %d", start*4)
			}
			n = shape.dst + shape.src + shape.immediate
			if shape.declaration {
				n++
			}
		}
		if n > len(w)-at {
			return nil, fmt.Errorf("D3D9: instruction overflow at %d", start*4)
		}
		ins := D3D9Instruction{Offset: start * 4, Token: token, Opcode: op, Mnemonic: d3d9OpcodeNames[op], Controls: uint8(token >> 16), Predicated: token&(1<<28) != 0, Coissue: token&(1<<30) != 0, OperandWords: append([]uint32(nil), w[at:at+n]...), Status: "decoded-operands"}
		if known {
			if err := decodeD3D9Operands(&ins, shape, p, at*4); err != nil {
				return nil, fmt.Errorf("D3D9: %s at %d: %w", ins.Mnemonic, ins.Offset, err)
			}
		} else {
			ins.Mnemonic = fmt.Sprintf("opcode_%d", op)
			ins.Status = "opaque-opcode-explicit-length"
			p.OpaqueInstructions++
			p.Status = "decoded-boundaries-with-opaque-instructions"
		}
		p.Instructions = append(p.Instructions, ins)
		at += n
	}
	return nil, fmt.Errorf("D3D9: missing END token")
}

func decodeD3D9Operands(ins *D3D9Instruction, s d3d9Shape, p *D3D9Program, base int) error {
	words := ins.OperandWords
	at := 0
	read := func(role string) error {
		if at >= len(words) {
			return fmt.Errorf("missing %s token", role)
		}
		x, err := d3d9Operand(words[at], base+at*4, role, p.Stage)
		if err != nil {
			return err
		}
		at++
		if x.Relative {
			if p.Stage == "ps" && p.Major < 3 {
				return fmt.Errorf("relative addressing is not defined for %s", p.Profile)
			}
			if p.Major < 2 {
				x.ImplicitRelative = "a0.x"
			} else {
				if at >= len(words) {
					return fmt.Errorf("missing relative-address token")
				}
				a, err := d3d9Operand(words[at], base+at*4, "relative-address", p.Stage)
				if err != nil {
					return err
				}
				if a.Relative || (a.RegisterType != 3 && a.RegisterType != 15) {
					return fmt.Errorf("invalid relative-address register")
				}
				x.RelativeAddress = &a
				at++
			}
		}
		ins.Operands = append(ins.Operands, x)
		return nil
	}
	if s.declaration {
		if at >= len(words) {
			return fmt.Errorf("missing declaration token")
		}
		t := words[at]
		at++
		if t>>31 == 0 {
			return fmt.Errorf("declaration marker bit is not set")
		}
		ins.Declaration = &D3D9Declaration{Token: t, Usage: t & 31, UsageIndex: (t >> 16) & 15, TextureType: (t >> 27) & 15}
	}
	if s.dst != 0 {
		if err := read("destination"); err != nil {
			return err
		}
	}
	if ins.Predicated {
		if err := read("predicate"); err != nil {
			return err
		}
	}
	for i := 0; i < s.src; i++ {
		if err := read("source"); err != nil {
			return err
		}
	}
	if s.immediate != 0 {
		if s.immediate > len(words)-at {
			return fmt.Errorf("truncated immediate constant")
		}
		ins.ImmediateWords = append([]uint32(nil), words[at:at+s.immediate]...)
		at += s.immediate
		switch ins.Opcode {
		case 81:
			ins.ImmediateType = "float32-bits"
		case 48:
			ins.ImmediateType = "int32-bits"
		case 47:
			ins.ImmediateType = "bool-dword"
		}
	}
	if at != len(words) {
		return fmt.Errorf("%d unaccounted operand words", len(words)-at)
	}
	return nil
}

func d3d9Operand(w uint32, offset int, role, stage string) (D3D9Operand, error) {
	x := D3D9Operand{Offset: offset, Role: role, Token: w, RegisterType: ((w >> 28) & 7) | ((w >> 8) & 24), RegisterNumber: w & 2047, Relative: w&(1<<13) != 0}
	if w>>31 == 0 {
		return x, fmt.Errorf("parameter marker bit is not set at %d", offset)
	}
	names := []string{"temporary", "input", "constant-float", "address", "raster-output", "attribute-output", "texture-output-or-output", "constant-int", "color-output", "depth-output", "sampler", "constant-float-bank2", "constant-float-bank3", "constant-float-bank4", "constant-bool", "loop", "temporary-float16", "misc", "label", "predicate"}
	if x.RegisterType < uint32(len(names)) {
		x.RegisterName = names[x.RegisterType]
	} else {
		x.RegisterName = "unknown-register-type"
	}
	if x.RegisterType == 3 && stage == "ps" {
		x.RegisterName = "texture"
	}
	if role == "destination" {
		mask, modifier, shift := uint8(w>>16)&15, uint8(w>>20)&15, uint8(w>>24)&15
		x.WriteMask, x.DestinationModifier, x.DestinationShift = &mask, &modifier, &shift
	} else {
		swizzle, modifier := uint8(w>>16), uint8(w>>24)&15
		x.Swizzle, x.SourceModifier = &swizzle, &modifier
	}
	return x, nil
}
