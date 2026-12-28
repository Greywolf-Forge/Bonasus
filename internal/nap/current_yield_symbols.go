// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func (s *CurrentTree) ApplyCurrentYieldSymbolTransforms(root int, pairs [][2]int32, maximum func() (int32, error), matrices *[3]NIFMatrix3Raw) error {
	found := errors.New("read local texture property")
	var property *NIFTexturingPropertyRaw
	err := s.walkUnitAV(root, func(object int, _ *plotCurrentAV) error {
		state, err := s.mutablePropertyList(object)
		if err != nil {
			return err
		}
		if state.mutation != nil {
			return unsupportedCurrent("yield property lookup reached an unfinished property-list mutation")
		}
		_, ref, err := state.first("NiTexturingProperty")
		if err != nil || !ref.present() {
			return err
		}
		property, err = ref.texturing()
		if err != nil {
			return err
		}
		return found
	})
	if err != nil && err != found {
		return err
	}

	if len(pairs) == 0 {
		return nil
	}
	if property == nil || property.current == nil || property.current.terminal {
		return unsupportedCurrent("yield transforms reached no live physical LOCAL type8 property")
	}
	if property.current.mapReplacement != nil {
		return unsupportedCurrent("yield transforms must finish the pending Map replacement")
	}
	if matrices == nil {
		return unsupportedCurrent("yield transforms have no retained Entity matrix words")
	}
	for index := 0; index < min(len(pairs), 3); index++ {
		if index >= len(property.Textures) {
			return unsupportedCurrent("yield transform reached absent normal Map %d", index)
		}
		descriptor := &property.Textures[index]
		if !descriptor.Enabled || descriptor.currentMap == nil || descriptor.currentMap.terminal || descriptor.currentMap.kind != 0 {
			return unsupportedCurrent("yield transform reached no live ordinary Map %d", index)
		}
		texture, err := descriptor.CurrentSourceTexture()
		if err != nil {
			return err
		}

		if maximum == nil {
			return unsupportedCurrent("yield transform has no reached maximum reader")
		}
		pair := pairs[index]
		limit, err := maximum()
		if err != nil {
			return err
		}
		row := uint32(limit)*uint32(pair[0]) + uint32(pair[1]) - 1
		if pair[1] == 0 {
			row = 15
		}
		width, height, err := texture.Dimensions()
		if err != nil {
			return err
		}

		offset := NIFVec2{Y: pc24.DivUint32Product(width, row, height)}

		fresh := newDefaultCurrentTextureTransform()
		fresh.setCurrentTextureOffset(offset)
		fresh.setCurrentTextureScale(NIFVec2{X: 1, Y: 1})
		descriptor.installCurrentTextureTransform(fresh)
		matrix, err := descriptor.Transform.GetCurrentTextureMatrix()
		if err != nil {
			return err
		}

		matrices[index] = NIFMatrix3Raw{matrix[0], matrix[3], matrix[6], matrix[1], matrix[4], matrix[7], matrix[2], matrix[5], matrix[8]}
	}
	return nil
}

func (a *CurrentAssets) UpdateCurrentYieldSymbolGlobals(matrices [3]NIFMatrix3Raw, yieldAlpha [4]float32, entityAlpha float32) (accepted [5]bool, completed int, err error) {
	names := [...]string{"m_Yield1Matrix", "m_Yield2Matrix", "m_Yield3Matrix"}
	for index, name := range names {
		var data [36]byte
		for word, value := range matrices[index] {
			binary.LittleEndian.PutUint32(data[word*4:], math.Float32bits(value))
		}
		accepted[index], err = a.UpdateShaderGlobal(name, 36, data[:])
		if err != nil {
			return accepted, completed, err
		}
		completed++
	}
	var alpha [16]byte
	for word, value := range yieldAlpha {
		binary.LittleEndian.PutUint32(alpha[word*4:], math.Float32bits(value))
	}
	accepted[3], err = a.UpdateShaderGlobal("m_YieldAlpha", 16, alpha[:])
	if err != nil {
		return accepted, completed, err
	}
	completed++

	factor := math.Trunc(pc24.Mul(float64(entityAlpha), 255))
	if math.IsNaN(factor) || factor < -9223372036854775808.0 || factor >= 9223372036854775808.0 {
		return accepted, completed, unsupportedCurrent("yield alpha has no qualified native int64 conversion")
	}
	var packed [4]byte
	binary.LittleEndian.PutUint32(packed[:], uint32(uint8(int64(factor)))*0x01010101)
	accepted[4], err = a.UpdateShaderGlobal("dwAlphaColor", 4, packed[:])
	if err != nil {
		return accepted, completed, err
	}
	completed++
	return accepted, completed, nil
}
