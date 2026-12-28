// SPDX-License-Identifier: MIT
package nap

type currentSkinPaletteBuffer struct {
	words    []uint32
	released bool
}

type currentSkinPaletteStorage interface {
	allocate(bytes uint32) (*currentSkinPaletteBuffer, error)
	release(*currentSkinPaletteBuffer)
}

type currentSkinPaletteGoStorage struct{}

func (currentSkinPaletteGoStorage) allocate(bytes uint32) (*currentSkinPaletteBuffer, error) {
	words := uint64(bytes) / 4
	if bytes%4 != 0 || words > uint64(^uint(0)>>1) {
		return nil, unsupportedCurrent("Skin palette allocation cannot be represented by the host word slice")
	}
	return &currentSkinPaletteBuffer{words: make([]uint32, int(words))}, nil
}
func (currentSkinPaletteGoStorage) release(buffer *currentSkinPaletteBuffer) {
	if buffer != nil {
		buffer.words = nil
		buffer.released = true
	}
}

func currentSkinPaletteAllocation(buffer *currentSkinPaletteBuffer, bytes uint32) error {
	if buffer == nil || buffer.released || uint64(len(buffer.words))*4 != uint64(bytes) {
		return unsupportedCurrent("Skin palette allocator did not provide the requested live byte span")
	}
	return nil
}

func skinPaletteAllocationBytes(count, format uint32) (uint32, error) {
	if format != 3 && format != 4 {
		return 0, unsupportedCurrent("Skin palette format %d has no qualified packer", format)
	}

	bytes := uint64(count) * uint64(format) * 16
	if bytes > uint64(^uint32(0)) {
		return 0, unsupportedCurrent("Skin palette count %d format %d overflows its 32-bit allocation byte count", count, format)
	}
	return uint32(bytes), nil
}
