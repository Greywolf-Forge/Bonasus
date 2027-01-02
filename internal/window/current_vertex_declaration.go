//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "vertex_execution.h"
*/
import "C"

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

type currentVertexDataOwner interface {
	currentVertexData() (*GeometryResidency, *C.x5_unit_mesh_data)
}

func (r *residentGeometry) currentVertexData() (*GeometryResidency, *C.x5_unit_mesh_data) {
	if r == nil {
		return nil, nil
	}
	return r.pool, r.native
}

type currentVertexInputLayout struct {
	limits VertexInputLimits
	format uint64
}

func (p *GeometryResidency) ValidateCurrentVertexDeclaration(resident nap.GeometryResident, declaration *nap.CurrentShaderDeclaration, bindings []CurrentVertexBinding) error {
	if err := p.check(); err != nil {
		return err
	}
	if declaration == nil {
		if len(bindings) != 0 {
			return errors.New("vertex input mapping has no source declaration")
		}
		return nil
	}
	elements := liveCurrentVertexElements(declaration.Elements())
	if len(elements) == 0 {
		if len(bindings) != 0 {
			return errors.New("empty vertex declaration has unexpected input mappings")
		}
		return nil
	}
	software, err := declaration.SoftwareVertexProcessingRequested()
	if err != nil {
		return err
	}
	if software {
		return p.w.RequireVertexExecution(VertexSoftwareProcessing)
	}
	if len(elements) != len(bindings) {
		return errors.New("source vertex declaration/input mapping count differs")
	}
	actual, err := p.currentVertexInputLayout(resident)
	if err != nil {
		return err
	}
	return validateCurrentVertexBindings(elements, bindings, actual)
}

func (p *GeometryResidency) currentVertexInputLayout(resident nap.GeometryResident) (currentVertexInputLayout, error) {
	if err := p.check(); err != nil {
		return currentVertexInputLayout{}, err
	}
	held, ok := resident.(currentVertexDataOwner)
	if !ok || resident == nil || !resident.GeometryReady() {
		return currentVertexInputLayout{}, errors.New("vertex declaration requires its actual ready Data lease")
	}
	owner, native := held.currentVertexData()
	if owner != p || native == nil {
		return currentVertexInputLayout{}, errors.New("vertex declaration Data belongs to another or retired owner")
	}
	var out C.x5_vertex_input_layout
	var failure C.x5_win_error
	if C.x5_unit_mesh_data_vertex_input_v1(p.w.native, native, &out, &failure) == 0 {
		return currentVertexInputLayout{}, vertexExecutionFailure(&failure)
	}
	return currentVertexInputLayout{
		limits: VertexInputLimits{RendererBackend(out.limits.backend), uint32(out.limits.maximum_bindings), uint32(out.limits.maximum_attributes)},
		format: uint64(out.array_format),
	}, nil
}

func liveCurrentVertexElements(elements []nap.CurrentShaderVertexElement) []nap.CurrentShaderVertexElement {
	out := elements[:0]
	for _, element := range elements {
		if element.Semantic != ^uint32(0) && element.Type != 17 {
			out = append(out, element)
		}
	}
	return out
}

func currentArrayFloatComponents(format uint64, slot uint32) (uint32, error) {
	if slot >= 12 || format&(uint64(1)<<slot) == 0 {
		return 0, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("actual ArrayMesh has no vertex input slot%d", slot)}
	}
	const use2D = uint64(1) << 25
	const emptyVertices = uint64(1) << 28
	const compressedAttributes = uint64(1) << 29
	switch {
	case slot == 0:
		if format&(use2D|emptyVertices|compressedAttributes) == 0 {
			return 3, nil
		}
	case slot == 4 || slot == 5:
		if format&compressedAttributes == 0 {
			return 2, nil
		}
	case slot >= 6 && slot <= 9:
		kind := (format >> (13 + 3*(slot-6))) & 7
		if kind >= 4 && kind <= 7 {
			return uint32(kind - 3), nil
		}
	}
	return 0, &nap.UnsupportedCurrent{Operation: fmt.Sprintf("actual ArrayMesh slot%d does not preserve the reached source float input", slot)}
}

func validateCurrentVertexBindings(elements []nap.CurrentShaderVertexElement, bindings []CurrentVertexBinding, actual currentVertexInputLayout) error {
	if len(elements) != len(bindings) {
		return errors.New("source vertex declaration/input mapping count differs")
	}
	if len(elements) == 0 {
		return nil
	}
	limits := actual.limits
	if limits.MaximumBindings == 0 || limits.MaximumAttributes == 0 {
		return &nap.UnsupportedCurrent{Operation: "actual vertex input limits are unavailable"}
	}
	if limits.Backend != RendererCompatibility && limits.Backend != RendererForwardPlus {
		return &nap.UnsupportedCurrent{Operation: "unknown vertex input binding executor"}
	}
	used := make(map[uint32]struct{}, len(bindings))
	for index, element := range elements {
		binding := bindings[index]
		if binding.Usage != element.Usage || binding.UsageIndex != element.UsageIndex {
			return errors.New("source vertex input mappings changed declaration order or semantic")
		}
		if element.Method != 0 || element.Type > 4 {
			return &nap.UnsupportedCurrent{Operation: "source vertex input requires its actual conversion method/type"}
		}
		if _, prior := used[binding.ArraySlot]; prior {
			return &nap.UnsupportedCurrent{Operation: "distinct source declaration entries alias one native attribute"}
		}
		if binding.ArraySlot >= limits.MaximumAttributes {
			return &nap.UnsupportedCurrent{Operation: "source input exceeds actual native attribute locations"}
		}

		if limits.Backend == RendererCompatibility && binding.ArraySlot >= limits.MaximumBindings {
			return &nap.UnsupportedCurrent{Operation: "source input exceeds actual GLES vertex bindings"}
		}
		components, err := currentArrayFloatComponents(actual.format, binding.ArraySlot)
		if err != nil {
			return err
		}
		wanted := element.Type + 1
		if element.Type == 4 {

			wanted = 4
		}
		if components != wanted {
			return &nap.UnsupportedCurrent{Operation: "actual native input width differs from source declaration"}
		}
		used[binding.ArraySlot] = struct{}{}
	}
	if limits.Backend == RendererForwardPlus && uint64(len(used)) > uint64(limits.MaximumBindings) {
		return &nap.UnsupportedCurrent{Operation: "source input exceeds actual RD vertex bindings"}
	}
	return nil
}

func hasCurrentSkinBasis(d *nap.CurrentShaderDeclaration) bool {
	for _, e := range d.Elements() {
		if e.Usage == 6 || e.Usage == 7 {
			return true
		}
	}
	return false
}

func (p *GeometryResidency) validateSkinBasis(resident nap.GeometryResident, d *nap.CurrentShaderDeclaration) error {
	if software, err := d.SoftwareVertexProcessingRequested(); err != nil {
		return err
	} else if software {
		return p.w.RequireVertexExecution(VertexSoftwareProcessing)
	}
	actual, err := p.currentVertexInputLayout(resident)
	if err != nil {
		return err
	}
	elements := liveCurrentVertexElements(d.Elements())
	var bindings []CurrentVertexBinding
	var seen uint32
	for i, e := range elements {
		if e.Usage > 7 || e.Method != 0 || e.UsageIndex != 0 || seen&(1<<e.Usage) != 0 {
			return &nap.UnsupportedCurrent{Operation: "unsupported palette/basis declaration"}
		}
		seen |= 1 << e.Usage
		var slot uint32
		switch e.Usage {
		case 0:
			slot = 0
		case 1:
			slot = 5
		case 2:
			slot = 9
		case 3:
			slot = 6
		case 5:
			slot = 4
		case 6:
			slot = 8
		case 7:
			slot = 7
		default:
			return &nap.UnsupportedCurrent{Operation: "unsupported palette/basis attribute"}
		}
		sourcetype := [8]uint32{2, 2, 4, 2, 0, 1, 2, 2}
		if e.Type != sourcetype[e.Usage] {
			return &nap.UnsupportedCurrent{Operation: "invalid palette/basis source width"}
		}
		switch slot {
		case 5:
			elements[i].Type = 1
		case 6, 7:
			elements[i].Type = 3
		}
		bindings = append(bindings, CurrentVertexBinding{Usage: e.Usage, ArraySlot: slot})
	}
	if seen != 0xef {
		return &nap.UnsupportedCurrent{Operation: "incomplete palette/basis streams"}
	}
	return validateCurrentVertexBindings(elements, bindings, actual)
}
