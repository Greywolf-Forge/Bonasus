// SPDX-License-Identifier: MIT
package nap

import "math"

func (s *CurrentTree) ApplyCurrentShaderTexture(root, slot int, source CurrentSourceTextureReference) error {
	return s.visitCurrentShaderTexture(root, slot, source, false)
}

func (s *CurrentTree) ClearCurrentShaderTexture(root, slot int) error {
	return s.visitCurrentShaderTexture(root, slot, CurrentSourceTextureReference{}, true)
}

func (s *CurrentTree) visitCurrentShaderTexture(root, slot int, source CurrentSourceTextureReference, clear bool) error {
	if slot < 0 || slot >= math.MaxUint16 {
		return unsupportedCurrent("shader texture traversal slot %d exceeds its WORD high-water", slot)
	}
	return s.walkUnitAV(root, func(object int, _ *plotCurrentAV) error {
		list, err := s.mutablePropertyList(object)
		if err != nil {
			return err
		}
		if list.mutation != nil {
			return unsupportedCurrent("shader texture traversal reached an unfinished property-list mutation")
		}
		_, ref, err := list.first("NiTexturingProperty")
		if err != nil || !ref.present() {
			return err
		}
		p, err := ref.texturing()
		if err != nil {
			return err
		}
		state, err := p.shaderMapReplacementState(slot)
		if err != nil {
			return err
		}
		if state.mapReplacement != nil {

			return unsupportedCurrent("shader texture traversal must finish its pending Map replacement")
		}
		if clear {
			return p.ReplaceCurrentShaderTextureMap(slot, nil)
		}
		value, err := NewCurrentShaderTextureMap(source, uint32(slot), 3, 1, nil)
		if err != nil {
			return err
		}
		return p.ReplaceCurrentShaderTextureMap(slot, &value)
	})
}
