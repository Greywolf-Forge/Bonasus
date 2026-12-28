// SPDX-License-Identifier: MIT
package fxscan

import (
	"encoding/binary"
	"fmt"
)

const presArithmeticSupported = "supported-MOV-NEG-DOT-subset"

type PresRegister struct {
	Bank      uint32 `json:"bank"`
	Component uint32 `json:"component"`
}

type PresOperand struct {
	Register      PresRegister  `json:"register"`
	Relative      *PresRegister `json:"relative,omitempty"`
	EncodedOffset uint32        `json:"encoded_offset"`
}

type PresInstruction struct {
	Offset     int           `json:"byte_offset"`
	Token      uint32        `json:"token"`
	Opcode     uint32        `json:"opcode"`
	Name       string        `json:"name"`
	Components uint32        `json:"components"`
	Scalar     bool          `json:"scalar_first_input"`
	Inputs     []PresOperand `json:"inputs"`
	Output     PresOperand   `json:"output"`
	Status     string        `json:"status"`
}

type PresSection struct {
	Offset int    `json:"byte_offset"`
	Bytes  int    `json:"payload_bytes"`
	SHA256 string `json:"sha256"`
	Tag    string `json:"tag"`
	Status string `json:"status"`
}

type PresProgram struct {
	Schema            string             `json:"schema"`
	SHA256            string             `json:"sha256"`
	Bytes             int                `json:"bytes"`
	Version           uint32             `json:"version"`
	Sections          []PresSection      `json:"sections,omitempty"`
	ConstantTable     *D3D9ConstantTable `json:"constant_table,omitempty"`
	ImmediateBits     []uint64           `json:"immediate_float64_bits,omitempty"`
	Instructions      []PresInstruction  `json:"instructions,omitempty"`
	FXLCTrailingWords []uint32           `json:"uninterpreted_fxlc_trailing_words,omitempty"`
	CLITTrailingWords []uint32           `json:"uninterpreted_clit_trailing_words,omitempty"`
	ArithmeticStatus  string             `json:"arithmetic_status"`
	Issues            []string           `json:"issues,omitempty"`
	Scope             string             `json:"scope"`
}

func DecodePresProgram(b []byte) (*PresProgram, error) {
	p := &PresProgram{Schema: "bonasus/fxlc-program/v1", SHA256: SHA(b), Bytes: len(b),
		ArithmeticStatus: "no-FXLC", Scope: "FXLC register arithmetic only; PRSI and other opaque metadata are not interpreted"}
	if len(b) == 0 {
		p.ArithmeticStatus = "empty-PRES-marker"
		return p, nil
	}
	if len(b) < 4 || len(b)%4 != 0 {
		return nil, fmt.Errorf("FXLC: truncated or unaligned program")
	}
	p.Version = binary.LittleEndian.Uint32(b)
	if p.Version != 0x46580200 && p.Version != 0x46580201 {
		p.ArithmeticStatus = "unknown-version"
		p.Issues = append(p.Issues, fmt.Sprintf("version 0x%08x is outside the source-qualified subset", p.Version))
		return p, nil
	}
	w := presWords(b)
	seen := map[string]bool{}
	blocked, hasCode, ended := false, false, false
	for at := 1; at < len(w); {
		start, token := at, w[at]
		at++
		if token == 0x0000ffff {
			if at != len(w) {
				return nil, fmt.Errorf("FXLC: trailing bytes after END")
			}
			ended = true
			break
		}
		if token&0xffff != 0xfffe || token>>31 != 0 {
			return nil, fmt.Errorf("FXLC: expected comment token at %d", start*4)
		}
		n := int(token >> 16)
		if n < 1 || n > len(w)-at {
			return nil, fmt.Errorf("FXLC: section overflow at %d", start*4)
		}
		tag := string(b[at*4 : (at+1)*4])
		body := b[(at+1)*4 : (at+n)*4]
		s := PresSection{Offset: start * 4, Bytes: n * 4, SHA256: SHA(b[at*4 : (at+n)*4]), Tag: tag, Status: "opaque-section"}
		if seen[tag] && (tag == "CTAB" || tag == "CLIT" || tag == "FXLC") {
			return nil, fmt.Errorf("FXLC: duplicate %s section", tag)
		}
		seen[tag] = true
		switch tag {
		case "CTAB":
			t, err := decodeD3D9CTAB(body)
			if err != nil {
				return nil, fmt.Errorf("FXLC: CTAB at %d: %w", (at+1)*4, err)
			}
			t.Offset = (at + 1) * 4
			p.ConstantTable = t
			s.Status = "decoded-CTAB"
		case "CLIT":
			q := presWords(body)
			if len(q) == 0 || uint64(q[0])*2 > uint64(len(q)-1) {
				return nil, fmt.Errorf("FXLC: truncated CLIT")
			}
			count := int(q[0])
			for i := 0; i < count; i++ {
				p.ImmediateBits = append(p.ImmediateBits, uint64(q[1+2*i])|uint64(q[2+2*i])<<32)
			}
			p.CLITTrailingWords = append([]uint32(nil), q[1+2*count:]...)
			s.Status = "decoded-float64-bit-patterns"
			if count%4 != 0 {
				blocked = true
				p.Issues = append(p.Issues, "CLIT count is not a multiple of four")
			}
		case "FXLC":
			ins, tail, err := decodePresInstructions(body, (at+1)*4)
			if err != nil {
				return nil, err
			}
			p.Instructions, p.FXLCTrailingWords = ins, tail
			hasCode = true
			s.Status = "decoded-counted-instruction-stream; trailing words uninterpreted"
			for _, in := range ins {
				if in.Status != presArithmeticSupported {
					blocked = true
					p.Issues = append(p.Issues, fmt.Sprintf("instruction at %d: %s", in.Offset, in.Status))
				}
			}
		case "PRSI":

			s.Status = "opaque-PRSI; not used to infer bindings or output ranges"
		default:
			blocked = true
			p.Issues = append(p.Issues, fmt.Sprintf("unrecognized section %q", tag))
		}
		p.Sections = append(p.Sections, s)
		at += n
	}
	if !ended {
		return nil, fmt.Errorf("FXLC: missing END")
	}
	if hasCode {
		p.ArithmeticStatus = presArithmeticSupported
	}
	if blocked {
		p.ArithmeticStatus = "unsupported-FXLC-subset"
	}
	return p, nil
}

func presWords(b []byte) []uint32 {
	w := make([]uint32, len(b)/4)
	for i := range w {
		w[i] = binary.LittleEndian.Uint32(b[i*4:])
	}
	return w
}

func decodePresInstructions(b []byte, base int) ([]PresInstruction, []uint32, error) {
	w := presWords(b)
	if len(w) == 0 || uint64(w[0]) > uint64(len(w)-1)/5 {
		return nil, nil, fmt.Errorf("FXLC: impossible instruction count")
	}
	at := 1
	readOperand := func() (PresOperand, error) {
		var o PresOperand
		if len(w)-at < 3 {
			return o, fmt.Errorf("FXLC: truncated operand at %d", base+at*4)
		}
		relative := w[at]
		at++
		if relative > 1 {
			return o, fmt.Errorf("FXLC: invalid relative flag %d", relative)
		}
		if relative == 1 {
			if len(w)-at < 4 {
				return o, fmt.Errorf("FXLC: truncated relative operand")
			}
			o.Relative = &PresRegister{Bank: w[at], Component: w[at+1]}
			if o.Relative.Bank == 5 {
				o.Relative.Component /= 4
			}
			at += 2
		}
		o.Register = PresRegister{Bank: w[at], Component: w[at+1]}
		o.EncodedOffset = w[at+1]
		if o.Register.Bank == 5 {
			o.Register.Component /= 4
		}
		at += 2
		return o, nil
	}
	var result []PresInstruction
	for i := uint32(0); i < w[0]; i++ {
		if len(w)-at < 2 {
			return nil, nil, fmt.Errorf("FXLC: truncated instruction")
		}
		token, inputs := w[at], w[at+1]
		in := PresInstruction{Offset: base + at*4, Token: token, Opcode: (token >> 20) & 0x7ff,
			Components: token & 0xffff, Scalar: token>>31 != 0, Status: presArithmeticSupported}
		at += 2
		if uint64(inputs)+1 > uint64(len(w)-at)/3 {
			return nil, nil, fmt.Errorf("FXLC: impossible operand count at %d", in.Offset)
		}
		for j := uint32(0); j <= inputs; j++ {
			o, err := readOperand()
			if err != nil {
				return nil, nil, err
			}
			if j == inputs {
				in.Output = o
			} else {
				in.Inputs = append(in.Inputs, o)
			}
		}
		switch in.Opcode {
		case 0x100:
			in.Name = "mov"
		case 0x101:
			in.Name = "neg"
		case 0x500:
			in.Name = "dot"
		default:
			in.Name = fmt.Sprintf("opcode-0x%03x", in.Opcode)
		}
		in.Status = presInstructionStatus(in)
		result = append(result, in)
	}
	return result, append([]uint32(nil), w[at:]...), nil
}
