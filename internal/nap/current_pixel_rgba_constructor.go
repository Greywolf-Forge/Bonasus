// SPDX-License-Identifier: MIT
package nap

import "math"

type CurrentPixelDataDescriptor uint32

const (
	CurrentPixelRGBA32 CurrentPixelDataDescriptor = iota + 1
	CurrentPixelBGRA32
	currentPixelBGR565
	currentPixelRGB24
	currentPixelBGR24
	currentPixelRGBA5551
	currentPixelBGRA5551
	currentPixelBGRA4444
	currentPixelPalette8
	currentPixelPaletteAlpha8
	currentPixelDXT1
	currentPixelDXT3
	currentPixelDXT5
	currentPixelBump16
	currentPixelBump32
)

func checkCurrentPixelParameterDescriptor(descriptor CurrentPixelDataDescriptor) error {
	switch descriptor {
	case CurrentPixelRGBA32, CurrentPixelBGRA32:
		return nil
	default:
		return unsupportedCurrent("parameter pixels require a qualified physical descriptor")
	}
}

func currentPixelParameterDimensions(width, height uint32) (w, h, bytes uint32, err error) {
	w, h = max(width, uint32(1)), max(height, uint32(1))
	texels := uint64(w) * uint64(h)
	if texels > math.MaxUint32/4 {
		return 0, 0, 0, unsupportedCurrent("parameter pixels exceed qualified DWORD face storage")
	}
	bytes = uint32(texels * 4)

	if uint64(bytes)+16 > math.MaxUint32 {
		return 0, 0, 0, unsupportedCurrent("pixel allocation exceeds the host-qualified32-bit physical extent")
	}
	return w, h, bytes, nil
}

func ConstructCurrentPixelData(width, height uint32, descriptor CurrentPixelDataDescriptor) (*CurrentPixelData, error) {
	if err := checkCurrentPixelParameterDescriptor(descriptor); err != nil {
		return nil, err
	}
	if _, _, _, err := currentPixelParameterDimensions(width, height); err != nil {
		return nil, err
	}
	p := AllocateCurrentPixelData()
	return p, p.Construct(width, height, descriptor)
}

func (p *CurrentPixelData) constructParameterPixels(width, height uint32, descriptor CurrentPixelDataDescriptor) error {
	if err := checkCurrentPixelParameterDescriptor(descriptor); err != nil {
		return err
	}
	p.references = 0
	p.palette = nil
	p.value.Palette = -1
	copyCurrentLegacyPixelDescriptor(&p.value, currentLegacyPixelDescriptors[descriptor])
	p.sourceMipCount = 1
	p.value.Faces = 1
	p.value.BytesPerPixel = uint32(uint8(p.value.BitsPerPixel)) >> 3
	w, h, bytes, err := currentPixelParameterDimensions(width, height)
	if err != nil {
		return err
	}
	storage, err := currentPixelStorageLayout(1, bytes, 1)
	if err != nil {
		return err
	}
	p.sourceStorage = storage
	p.value.BytesPerFace = bytes
	p.value.MipMaps = []NIFMipMap{{Width: w, Height: h}}

	p.sourceRevision = 1
	return nil
}

func constructCurrentRGBAPixelData(width, height uint32) (*CurrentPixelData, error) {
	return ConstructCurrentPixelData(width, height, CurrentPixelRGBA32)
}
