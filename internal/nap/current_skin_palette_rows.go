// SPDX-License-Identifier: MIT
package nap

func SkinPaletteRows35(palette SkinPaletteView, block NIFSkinPartitionBlockRaw) ([]uint32, error) {
	return SkinPaletteRows35Into(nil, palette, block)
}

func SkinPaletteRows35Into(dst []uint32, palette SkinPaletteView, block NIFSkinPartitionBlockRaw) ([]uint32, error) {
	rows := dst[:0]
	if block.NumBones == 0 {
		return rows, nil
	}
	words, err := palette.PaletteWords()
	if err != nil {
		return rows, err
	}
	format := palette.Format()
	if format != 3 && format != 4 {
		return rows, unsupportedCurrent("semantic35 requires the retained palette format %d", format)
	}
	if capacity := int(block.NumBones) * 12; cap(rows) < capacity {
		rows = make([]uint32, 0, capacity)
	}
	for slot := 0; slot < int(block.NumBones); slot++ {
		if slot >= len(block.Bones) {
			return rows, unsupportedCurrent("semantic35 bone-map pointer is short at slot %d", slot)
		}
		start := uint64(block.Bones[slot]) * uint64(format) * 4
		if start+12 > uint64(len(words)) {
			return rows, unsupportedCurrent("semantic35 palette pointer is short at mapped bone %d", block.Bones[slot])
		}
		rows = append(rows, words[int(start):int(start)+12]...)
	}
	return rows, nil
}
