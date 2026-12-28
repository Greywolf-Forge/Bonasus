// SPDX-License-Identifier: MIT
package nap

import "fmt"

const (
	flagDecalMap     = 2
	flagPrimaryMap   = 6
	flagSecondaryMap = 7
)

func flagPlayerMap(value *NIFTexturingPropertyRaw, slot int) bool {
	if value == nil || len(value.Textures) <= flagSecondaryMap ||
		(slot != flagDecalMap && slot != flagPrimaryMap && slot != flagSecondaryMap) {
		return false
	}
	flags, known, err := value.CurrentTextureFlags()
	if err != nil || known&0x0ff0 != 0x0ff0 || flags&0x0ff0 != 0x20 {
		return false
	}
	for _, index := range [...]int{flagPrimaryMap, flagDecalMap, flagSecondaryMap} {
		if m := &value.Textures[index]; !m.Enabled || m.currentMap == nil {
			return false
		}
	}
	return true
}

func (s *CurrentTree) ApplyFlagPlayerTextures(root int, primary, decal, secondary CurrentSourceTextureReference) error {
	for _, pass := range []struct {
		slot   int
		source CurrentSourceTextureReference
	}{{flagPrimaryMap, primary}, {flagDecalMap, decal}, {flagSecondaryMap, secondary}} {
		if err := s.walkUnitAV(root, func(object int, node *plotCurrentAV) error {
			if node.geometry == nil && node.shape == nil {
				return nil
			}
			if node.geometry == nil || node.effectSnapshot {
				return unsupportedCurrent("Flag appearance requires its live physical Geometry")
			}
			state, err := node.unitLocalProperties()
			if err != nil {
				return err
			}
			_, ref, err := state.first("NiTexturingProperty")
			if err != nil || !ref.present() {
				return err
			}
			value, err := ref.texturing()
			if err != nil {
				return err
			}
			flags, known, err := value.CurrentTextureFlags()
			if err != nil {
				return err
			}
			if known&0x0ff0 != 0x0ff0 {
				return unsupportedCurrent("Flag appearance lacks actual Texturing+18 decal-count bits")
			}
			if flags&0x0ff0 != 0x20 || len(value.Textures) <= flagDecalMap || value.Textures[flagDecalMap].currentMap == nil {
				return nil
			}
			if pass.slot >= len(value.Textures) || !value.Textures[pass.slot].Enabled || value.Textures[pass.slot].currentMap == nil {
				return unsupportedCurrent("Flag appearance reached missing physical Map%d", pass.slot)
			}

			if err := value.Textures[pass.slot].SetCurrentSourceTexture(pass.source); err != nil {
				return fmt.Errorf("Flag Map%d object%d source assignment: %w", pass.slot, object, err)
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
