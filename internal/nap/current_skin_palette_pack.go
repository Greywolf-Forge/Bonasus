// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

func initializeSkinPaletteTail(words []uint32, transpose bool) {
	if transpose {
		words[14], words[13], words[12] = 0, 0, 0
	} else {
		words[11], words[7], words[3] = 0, 0, 0
	}
	words[15] = 0x3f800000
}

func skinPaletteScaledWord(rotation, scale float32) (uint32, error) {
	if math.Float32bits(rotation)&0x7f800000 == 0x7f800000 || math.Float32bits(scale)&0x7f800000 == 0x7f800000 {
		return 0, unsupportedCurrent("Skin palette packer reached a nonfinite multiplication operand")
	}

	return math.Float32bits(float32(pc24.Mul(float64(rotation), float64(scale)))), nil
}

func packSkinPalette4(words []uint32, transform lsystem.DefinitionTransform, transpose bool) error {
	sources := [9]int{0, 3, 6, 1, 4, 7, 2, 5, 8}
	if transpose {
		sources = [9]int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	}
	for index, destination := range [...]int{0, 1, 2, 4, 5, 6, 8, 9, 10} {
		word, err := skinPaletteScaledWord(transform.Rotation[sources[index]], transform.Scale)
		if err != nil {
			return err
		}
		words[destination] = word
	}
	if transpose {
		words[3] = math.Float32bits(transform.Translation[0])
		words[7] = math.Float32bits(transform.Translation[1])
		words[11] = math.Float32bits(transform.Translation[2])
	} else {
		words[12] = math.Float32bits(transform.Translation[0])
		words[13] = math.Float32bits(transform.Translation[1])
		words[14] = math.Float32bits(transform.Translation[2])
	}
	return nil
}

func packSkinPalette3(words []uint32, transform lsystem.DefinitionTransform) error {
	first, err := skinPaletteScaledWord(transform.Rotation[0], transform.Scale)
	if err != nil {
		return err
	}
	words[3] = math.Float32bits(transform.Translation[0])
	words[0] = first
	words[7] = math.Float32bits(transform.Translation[1])
	words[11] = math.Float32bits(transform.Translation[2])
	for index, destination := range [...]int{4, 8, 1, 5, 9, 2, 6, 10} {
		word, err := skinPaletteScaledWord(transform.Rotation[[...]int{3, 6, 1, 4, 7, 2, 5, 8}[index]], transform.Scale)
		if err != nil {
			return err
		}
		words[destination] = word
	}
	return nil
}
