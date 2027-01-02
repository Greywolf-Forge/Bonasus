// SPDX-License-Identifier: MIT
package fxprogram

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"bonasusx5/internal/fxscan"
)

type register struct{ kind, index uint32 }

func reg(v fxscan.D3D9Operand) register { return register{v.RegisterType, v.RegisterNumber} }
func (r register) name() string         { return fmt.Sprintf("fx_r%d_%d", r.kind, r.index) }
func varying(r register) string         { return "io_" + r.name() }

type stage struct {
	vertex    bool
	major     uint8
	code      strings.Builder
	defined   map[register]uint8
	constants map[uint32]string
	declared  map[register]bool
	sampled   map[uint32]bool
	inputs    []Input
	outputs   []register
	bank      string
	relative  bool
}

type Input struct{ Usage, Index, Register uint32 }

func mask(s uint8) string {
	var b strings.Builder
	for i := range 4 {
		if s&(1<<i) != 0 {
			b.WriteByte("xyzw"[i])
		}
	}
	return b.String()
}

func decimal(word uint32) (string, error) {
	value := float64(math.Float32frombits(word))
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", errors.New("nonfinite shader immediate")
	}
	s := strconv.FormatFloat(value, 'g', -1, 32)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0"
	}
	return s, nil
}

func (s *stage) declare(r register) {
	if !s.declared[r] {
		s.declared[r] = true
		fmt.Fprintf(&s.code, "vec4 %s;\n", r.name())
		if s.vertex && (r.kind == 5 || r.kind == 6) {
			s.outputs = append(s.outputs, r)
		}
	}
}

func (s *stage) source(o fxscan.D3D9Operand, used uint8) (string, error) {
	if o.Swizzle == nil || o.SourceModifier == nil || o.WriteMask != nil {
		return "", errors.New("missing source operand")
	}
	r := reg(o)
	v := r.name()
	if o.Relative {
		if !s.vertex || r.kind != 2 {
			return "", errors.New("unsupported indexed register")
		}
		var component uint8
		if a := o.RelativeAddress; a != nil {
			if a.RegisterType != 3 || a.RegisterNumber != 0 || a.Relative || a.Swizzle == nil || *a.Swizzle != (*a.Swizzle&3)*0x55 || a.SourceModifier == nil || *a.SourceModifier != 0 {
				return "", errors.New("invalid float constant address")
			}
			component = *a.Swizzle & 3
		} else if o.ImplicitRelative != "a0.x" {
			return "", errors.New("missing constant address")
		}
		a := register{3, 0}
		if s.defined[a]&(1<<component) == 0 || s.major == 1 && component != 0 {
			return "", errors.New("undefined relative register")
		}
		s.relative = true
		v = fmt.Sprintf("fx_constant(%d.0+%s.%c)", r.index, a.name(), "xyzw"[component])
	} else if r.kind == 2 {
		if c, ok := s.constants[r.index]; ok {
			v = c
		} else {
			v = fmt.Sprintf("%s[%d]", s.bank, r.index)
		}
	}
	var read uint8
	var fields [4]byte
	for i := range 4 {
		k := (*o.Swizzle >> (i * 2)) & 3
		fields[i] = "xyzw"[k]
		if used&(1<<i) != 0 {
			read |= 1 << k
		}
	}
	if missing := read &^ s.defined[r]; missing != 0 {
		return "", fmt.Errorf("read of undefined %s.%s", v, mask(missing))
	}
	if *o.Swizzle != 0xe4 {
		v += "." + string(fields[:])
	}
	switch *o.SourceModifier {
	case 0:
	case 1:
		v = "(-" + v + ")"
	default:
		return "", fmt.Errorf("unsupported source modifier %d", *o.SourceModifier)
	}
	return v, nil
}

type assignment struct {
	to   register
	bits uint8
	expr string
}

func (s *stage) assign(a assignment, expr string) {
	s.declare(a.to)
	fields := mask(a.bits)
	fmt.Fprintf(&s.code, "%s.%s=(%s).%s;\n", a.to.name(), fields, expr, fields)
	s.defined[a.to] |= a.bits
}

func (s *stage) operation(i fxscan.D3D9Instruction) (assignment, error) {
	var zero assignment
	if i.Predicated || i.Controls != 0 || i.Status != "decoded-operands" || len(i.Operands) == 0 {
		return zero, errors.New("unsupported instruction encoding")
	}
	d := i.Operands[0]
	if d.Relative || d.WriteMask == nil || *d.WriteMask == 0 || d.DestinationModifier == nil || *d.DestinationModifier > 1 || d.DestinationShift == nil || *d.DestinationShift != 0 {
		return zero, errors.New("unsupported destination")
	}
	r, bits := reg(d), *d.WriteMask
	n := len(i.Operands) - 1
	op := i.Mnemonic
	if op == "def" {
		if n != 0 || len(i.ImmediateWords) != 4 || r.kind != 2 || bits != 15 || s.defined[r] != 0 || *d.DestinationModifier != 0 || r.index >= 256 || !s.vertex && r.index >= 32 {
			return zero, errors.New("invalid def")
		}
		var f [4]string
		for k, w := range i.ImmediateWords {
			v, e := decimal(w)
			if e != nil {
				return zero, e
			}
			f[k] = v
		}
		s.constants[r.index] = "vec4(" + strings.Join(f[:], ",") + ")"
		s.defined[r] = 15
		return zero, nil
	}
	if op == "dcl" {
		decl := i.Declaration
		if decl == nil || n != 0 || *d.DestinationModifier != 0 {
			return zero, errors.New("invalid input declaration")
		}
		if s.vertex {
			if r.kind != 1 || s.defined[r] != 0 || bits != 15 || decl.TextureType != 0 {
				return zero, errors.New("unsupported vertex declaration")
			}
			s.inputs = append(s.inputs, Input{decl.Usage, decl.UsageIndex, r.index})
			s.defined[r] = bits
		} else if r.kind == 10 {
			if decl.TextureType != 2 {
				return zero, errors.New("pixel sampler requires a 2D resource")
			}
		} else if (r.kind != 1 && r.kind != 3) || s.defined[r]&bits != bits {
			return zero, fmt.Errorf("unlinked pixel input %s.%s", r.name(), mask(bits))
		}
		return zero, nil
	}
	if op == "texkill" {
		if s.vertex || n != 0 || s.defined[r]&7 != 7 || *d.DestinationModifier != 0 {
			return zero, errors.New("invalid texkill")
		}
		fmt.Fprintf(&s.code, "if(any(lessThan(%s.xyz,vec3(0.0)))){discard;}\n", r.name())
		return zero, nil
	}
	if r.kind != 0 && !(s.vertex && (r.kind == 3 && r.index == 0 || r.kind == 4 && r.index == 0 || r.kind == 5 && r.index <= 1 || r.kind == 6 && r.index <= 7)) &&
		!(!s.vertex && (r.kind == 8 && r.index == 0 || r.kind == 3 && s.major == 1 && op == "tex")) {
		return zero, errors.New("unsupported result register")
	}
	var args [3]string
	width, count := bits, 1
	switch op {
	case "mov", "mova", "frc":
	case "mul", "add", "sub", "max", "min", "slt", "sge":
		count = 2
	case "mad", "lrp":
		count = 3
	case "dp3":
		width, count = 7, 2
	case "dp4":
		width, count = 15, 2
	case "pow":
		width, count = 1, 2
	case "rsq", "rcp", "expp":
		width = 1
	case "nrm":
		width = 7
		if bits&8 != 0 {
			return zero, errors.New("undefined nrm alpha")
		}
	case "tex":
		if s.vertex {
			return zero, errors.New("vertex sampler requires a separate binding")
		}
		if s.major == 1 {
			count = 0
		} else {
			width, count = 3, 2
		}
	default:
		return zero, fmt.Errorf("unsupported arithmetic %q", op)
	}
	if n != count {
		return zero, fmt.Errorf("expected %d sources", count)
	}
	for k, src := range i.Operands[1:] {
		if op == "tex" && k == 1 {
			continue
		}
		v, e := s.source(src, width)
		if e != nil {
			return zero, e
		}
		args[k] = v
	}
	a, b, c := args[0], args[1], args[2]
	var value string
	switch op {
	case "mov", "mova":
		value = a
		if r.kind == 3 {
			if !s.vertex {
				return zero, errors.New("address in pixel stage")
			}
			value = "roundEven(" + a + ")"
		}
	case "mul":
		value = a + "*" + b
	case "add":
		value = a + "+" + b
	case "sub":
		value = a + "-" + b
	case "mad":
		value = a + "*" + b + "+" + c
	case "lrp":
		value = "mix(" + c + "," + b + "," + a + ")"
	case "dp3":
		value = "vec4(dot((" + a + ").xyz,(" + b + ").xyz))"
	case "dp4":
		value = "vec4(dot(" + a + "," + b + "))"
	case "nrm":
		value = "vec4(normalize((" + a + ").xyz),0.0)"
	case "min", "max":
		value = op + "(" + a + "," + b + ")"
	case "slt":
		value = "vec4(lessThan(" + a + "," + b + "))"
	case "sge":
		value = "vec4(greaterThanEqual(" + a + "," + b + "))"
	case "frc":
		value = "fract(" + a + ")"
	case "rcp":
		value = "vec4(1.0/(" + a + ").x)"
	case "rsq":
		value = "vec4(inversesqrt(abs((" + a + ").x)))"
	case "pow":
		value = "vec4(pow(abs((" + a + ").x),(" + b + ").x))"
	case "expp":
		if s.major != 1 {
			return zero, errors.New("expp vector encoding requires VS 1")
		}
		x := "(" + a + ").x"
		value = "vec4(exp2(floor(" + x + ")),fract(" + x + "),exp2(" + x + "),1.0)"
	case "tex":
		idx := r.index
		if s.major == 1 {
			if r.kind != 3 || s.defined[r]&3 != 3 {
				return zero, errors.New("missing texture coordinate")
			}
			a = r.name()
		} else {
			sampler := i.Operands[2]
			if sampler.RegisterType != 10 || sampler.Relative || sampler.Swizzle == nil || *sampler.Swizzle != 0xe4 || sampler.SourceModifier == nil || *sampler.SourceModifier != 0 {
				return zero, errors.New("invalid 2D sampler")
			}
			idx = sampler.RegisterNumber
		}
		s.sampled[idx] = true
		value = fmt.Sprintf("texture(fx_s%d,(%s).xy)", idx, a)
	}
	if *d.DestinationModifier == 1 {
		value = "clamp(" + value + ",0.0,1.0)"
	}
	if op == "mova" && r.kind != 3 {
		return zero, errors.New("mova needs the address register")
	}
	if s.vertex && r.kind == 3 && (s.major == 1 && (op != "mov" || bits != 1) || s.major == 2 && op != "mova" || *d.DestinationModifier != 0) {
		return zero, errors.New("invalid address register assignment")
	}
	return assignment{r, bits, value}, nil
}

func (s *stage) emit(q *fxscan.D3D9Program) error {
	for i := 0; i < len(q.Instructions); i++ {
		ins := q.Instructions[i]
		if ins.Coissue {
			return fmt.Errorf("%s offset %d: orphan coissue", q.Profile, ins.Offset)
		}
		a, err := s.operation(ins)
		if err != nil {
			return fmt.Errorf("%s offset %d %s: %w", q.Profile, ins.Offset, ins.Mnemonic, err)
		}
		if a.bits == 0 {
			continue
		}
		if i+1 < len(q.Instructions) && q.Instructions[i+1].Coissue {
			i++
			b, err := s.operation(q.Instructions[i])
			if err != nil {
				return fmt.Errorf("coissue offset %d: %w", q.Instructions[i].Offset, err)
			}
			if s.vertex || s.major != 1 || b.bits == 0 || a.to == b.to && a.bits&b.bits != 0 {
				return errors.New("invalid coissue pair")
			}
			temp := fmt.Sprintf("fx_pair%d", i)
			fmt.Fprintf(&s.code, "vec4 %s=%s;\n", temp, a.expr)
			s.assign(b, b.expr)
			s.assign(a, temp)
		} else {
			s.assign(a, a.expr)
		}
	}
	return nil
}
