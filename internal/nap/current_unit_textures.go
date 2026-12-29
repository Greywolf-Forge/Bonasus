// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"strings"
)

type UnitTextureSource struct {
	kind      uint8
	colorType int32
	rgba      [4]float32
	asset     string
}

const (
	unitTextureNull uint8 = iota + 1
	unitTextureColor
	unitTextureAsset
)

func UnitColorTexture(colorType int32, rgba [4]float32) (UnitTextureSource, error) {
	if colorType < 0 {
		return UnitTextureSource{}, errors.New("Unit texture requires an observed ColorTypes value")
	}
	for _, component := range rgba {
		if !finite32(component) {
			return UnitTextureSource{}, errors.New("Unit color texture has a nonfinite component")
		}
	}
	return UnitTextureSource{kind: unitTextureColor, colorType: colorType, rgba: rgba}, nil
}

func UnitAssetTexture(path string) (UnitTextureSource, error) {
	if strings.IndexByte(path, 0) >= 0 {
		return UnitTextureSource{}, errors.New("Unit texture asset contains NUL")
	}
	if path == "" {
		return UnitTextureSource{kind: unitTextureNull}, nil
	}
	return UnitTextureSource{kind: unitTextureAsset, asset: path}, nil
}

func (s UnitTextureSource) Color() (int32, [4]float32, bool) {
	return s.colorType, s.rgba, s.kind == unitTextureColor
}
func (s UnitTextureSource) Asset() (string, bool) { return s.asset, s.kind == unitTextureAsset }
func (s UnitTextureSource) IsNull() bool          { return s.kind == unitTextureNull }

func (d NIFTextureDescriptorRaw) CurrentUnitTexture() (UnitTextureSource, bool) {
	if d.unitSource == nil {
		return UnitTextureSource{}, false
	}
	return *d.unitSource, true
}

type UnitPlayerTextures struct {
	Primary, Secondary, Decal UnitTextureSource
}

type UnitPlayerTextureSources struct {
	Primary, Secondary, Decal CurrentSourceTextureReference
}

func unitDecalCount(value *NIFTexturingPropertyRaw) int {
	count := 0
	for slot := 6; slot < len(value.Textures); slot++ {
		if value.Textures[slot].Enabled {
			count++
		}
	}
	return count & 0xff
}

func unitPlayerLayout(value *NIFTexturingPropertyRaw) (base, flag bool) {
	count := unitDecalCount(value)
	flag = count == 2 && len(value.Textures) > 2 && value.Textures[2].Enabled
	return count != 0 && !flag, flag
}

func assignUnitTexture(value *NIFTexturingPropertyRaw, slot int, source UnitTextureSource, physical CurrentSourceTextureReference) error {
	return assignPlayerTexture(value, slot, &source, physical)
}

func assignPlayerTexture(value *NIFTexturingPropertyRaw, slot int, source *UnitTextureSource, physical CurrentSourceTextureReference) error {
	if slot < 0 || slot >= len(value.Textures) || !value.Textures[slot].Enabled {
		return fmt.Errorf("CURRENT Unit color reached absent texture descriptor %d", slot)
	}
	if source != nil && source.IsNull() && !physical.IsNull() {
		return errors.New("CURRENT Unit NULL request has a non-NULL physical source")
	}
	descriptor := &value.Textures[slot]
	old := descriptor.unitSource

	if err := descriptor.SetCurrentSourceTexture(physical); err != nil {
		return err
	}
	if source == nil {
		return nil
	}
	if old != nil && *old == *source {
		descriptor.unitSource = old
	} else {
		copy := *source
		descriptor.unitSource = &copy
	}
	return nil
}

func (s *CurrentTree) ApplyUnitPlayerColor(root int, textures UnitPlayerTextures, sources UnitPlayerTextureSources) error {
	if textures.Primary.kind != unitTextureColor || textures.Secondary.kind != unitTextureColor ||
		(textures.Decal.kind != unitTextureAsset && textures.Decal.kind != unitTextureNull) {
		return errors.New("CURRENT Unit color requires observed primary, secondary and optional decal textures")
	}
	requests := [3]UnitTextureSource{textures.Primary, textures.Decal, textures.Secondary}
	physical := [3]CurrentSourceTextureReference{sources.Primary, sources.Decal, sources.Secondary}
	return s.applyPlayerTexturePasses(root, nil, func(value *NIFTexturingPropertyRaw, slot, lane int) error {
		return assignUnitTexture(value, slot, requests[lane], physical[lane])
	})
}

func (s *CurrentTree) ApplyPlayerTextureSources(readRoot func() (int, error), primary, decal, secondary CurrentSourceTextureReference) error {
	if readRoot == nil {
		return errors.New("CURRENT player texture passes require a reached root reader")
	}
	physical := [3]CurrentSourceTextureReference{primary, decal, secondary}
	return s.applyPlayerTexturePasses(0, readRoot, func(value *NIFTexturingPropertyRaw, slot, lane int) error {
		return assignPlayerTexture(value, slot, nil, physical[lane])
	})
}

func (s *CurrentTree) applyPlayerTexturePasses(root int, readRoot func() (int, error), assign func(*NIFTexturingPropertyRaw, int, int) error) error {
	for pass := 0; pass < 4; pass++ {
		if readRoot != nil && pass < 2 {
			var err error
			root, err = readRoot()
			if err != nil {
				return err
			}
		}
		err := s.walkUnitAV(root, func(_ int, node *plotCurrentAV) error {
			if node.shape == nil {
				return nil
			}
			state, err := node.unitLocalProperties()
			if err != nil {
				return err
			}
			_, ref, err := state.first("NiTexturingProperty")
			if err != nil || ref.origin == nil {
				return err
			}
			value, err := ref.texturing()
			if err != nil {
				return err
			}
			base, flagLayout := unitPlayerLayout(value)
			if pass == 0 && base {
				if !value.Textures[0].Enabled {

					if _, err := value.EnsureCurrentBaseMap(); err != nil {
						return err
					}
				}
				return assign(value, 0, 0)
			}
			if flagLayout {
				switch pass {
				case 1:
					return assign(value, 6, 0)
				case 2:
					return assign(value, 2, 1)
				case 3:
					return assign(value, 7, 2)
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return nil
}
