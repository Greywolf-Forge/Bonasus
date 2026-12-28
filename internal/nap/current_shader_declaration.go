// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"slices"

	"bonasusx5/internal/fxscan"
)

type CurrentShaderVertexElement struct {
	Semantic   uint32
	Type       uint32
	Method     uint32
	Usage      uint32
	UsageIndex uint32
}

type CurrentShaderDeclaration struct {
	elements          []CurrentShaderVertexElement
	softwareRequested bool
}

func (d *CurrentShaderDeclaration) Elements() []CurrentShaderVertexElement {
	if d == nil {
		return nil
	}
	return slices.Clone(d.elements)
}
func (d *CurrentShaderDeclaration) SoftwareVertexProcessingRequested() (bool, error) {
	if d == nil {
		return false, errors.New("NULL CURRENT vertex declaration")
	}
	return d.softwareRequested, nil
}

func (d *CurrentShaderDeclaration) Layout() (elements []byte, stride uint32, err error) {
	return d.layout(true)
}

func (d *CurrentShaderDeclaration) Stride() (uint32, error) {
	_, stride, err := d.layout(false)
	return stride, err
}

func (d *CurrentShaderDeclaration) layout(emit bool) (elements []byte, stride uint32, err error) {
	if d == nil {
		return nil, 0, errors.New("NULL CURRENT vertex declaration")
	}

	sizes := [...]uint32{4, 8, 12, 16, 4, 4, 4, 8, 4, 4, 8, 4, 8, 4, 4, 4, 8}
	for _, element := range d.elements {
		if element.Semantic == ^uint32(0) || element.Type == 17 {
			continue
		}
		if element.Type >= uint32(len(sizes)) || element.Method > 6 || element.Usage > 13 {
			return nil, stride, unsupportedCurrent("CURRENT vertex element requires its actual type/method/usage table")
		}
		if emit {
			var raw [8]byte
			binary.LittleEndian.PutUint16(raw[2:4], uint16(stride))
			raw[4], raw[5], raw[6], raw[7] = byte(element.Type), byte(element.Method), byte(element.Usage), byte(element.UsageIndex)
			elements = append(elements, raw[:]...)
		}
		stride += sizes[element.Type]
	}
	if !emit {
		return nil, stride, nil
	}
	if len(elements) == 0 {
		return nil, 0, nil
	}

	elements = append(elements, 0xff, 0, 0, 0, 17, 0, 0, 0)
	return elements, stride, nil
}

type currentInputSemantic struct {
	usage, index uint32
	duplicate    bool
}

func currentTechniqueDeclaration(t *CurrentShaderTechnique, software bool, backend CurrentShaderDeclarationBackend) (*CurrentShaderDeclaration, error) {
	if t == nil {
		return nil, errors.New("shader declaration has no technique")
	}
	var semantics []currentInputSemantic
	unique := 0
	for _, pass := range t.passPrograms {
		if pass.vertexError != nil {
			return nil, pass.vertexError
		}
		if pass.vertex == nil {
			continue
		}
		inputs, err := currentProgramInputSemantics(pass.vertex.Shader)
		if err != nil {
			return nil, err
		}
		prior := len(semantics)
		for _, input := range inputs {

			for _, old := range semantics[:prior] {
				if !old.duplicate && old.usage == input.usage && old.index == input.index {
					input.duplicate = true
					break
				}
			}
			semantics = append(semantics, input)
			if !input.duplicate {
				unique++
			}
		}
	}
	if len(semantics) == 0 {
		return nil, nil
	}
	if backend == nil {
		return nil, unsupportedCurrent("missing stream capability query")
	}
	maximumStreams, err := backend.ShaderMaximumVertexStreams()
	if err != nil {
		return nil, err
	}
	if maximumStreams < 1 {
		return nil, unsupportedCurrent("renderer cannot create this stream")
	}
	d := &CurrentShaderDeclaration{elements: make([]CurrentShaderVertexElement, unique), softwareRequested: software}
	for i := range d.elements {
		d.elements[i] = CurrentShaderVertexElement{Semantic: ^uint32(0), Type: 17}
	}
	next := 0
	for _, input := range semantics {
		if input.duplicate {
			continue
		}
		element, ok := currentShaderElement(input.usage, input.index)
		if !ok {
			continue
		}
		d.elements[next] = element
		next++
	}
	return d, nil
}

func currentProgramInputSemantics(program *fxscan.D3D9Program) ([]currentInputSemantic, error) {
	if program == nil || program.Stage != "vs" || program.OpaqueInstructions != 0 {
		return nil, unsupportedCurrent("vertex input semantics require the actual decoded VS")
	}
	var out []currentInputSemantic
	declared := make(map[uint32]bool)
	for _, instruction := range program.Instructions {
		if instruction.Opcode != 31 || instruction.Declaration == nil {
			continue
		}
		if len(instruction.Operands) != 1 {
			return nil, unsupportedCurrent("VS DCL requires its actual input operand")
		}
		register := instruction.Operands[0]
		if register.RegisterType != 1 {
			continue
		}
		if register.Relative {
			return nil, unsupportedCurrent("relative VS declaration input")
		}
		out = append(out, currentInputSemantic{usage: instruction.Declaration.Usage, index: instruction.Declaration.UsageIndex})
		declared[register.RegisterNumber] = true
	}
	for _, instruction := range program.Instructions {
		for _, operand := range instruction.Operands {
			if operand.RegisterType == 1 && !declared[operand.RegisterNumber] {
				return nil, unsupportedCurrent("VS input v%d has no explicit DCL semantic", operand.RegisterNumber)
			}
		}
	}
	return out, nil
}

func currentShaderElement(usage, index uint32) (CurrentShaderVertexElement, bool) {
	e := CurrentShaderVertexElement{Usage: usage, UsageIndex: index}
	switch usage {
	case 0:
		e.Semantic, e.Type = 0, 2
	case 1:
		e.Semantic, e.Type = 1, 2
	case 2:
		e.Semantic, e.Type = 2, 4
	case 3:
		e.Semantic, e.Type = 3, 2
	case 5:
		if index > 7 {
			return e, false
		}
		e.Semantic, e.Type = 5+index, 1
	case 6:
		e.Semantic, e.Type = 13, 2
	case 7:
		e.Semantic, e.Type = 14, 2
	case 10:
		e.Semantic, e.Type = 4, 4
	default:
		return e, false
	}
	return e, true
}
