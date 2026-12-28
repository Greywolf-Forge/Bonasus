// SPDX-License-Identifier: MIT
package nap

import "math"

func (h DDSHeader) currentSourceDDSRGB32() bool {
	return h.FourCC == "" && h.FourCCRaw == 0 && h.directColor32()
}

func currentSourceDDSRGB32Value(h DDSHeader, payload []byte, levels uint32) (NIFPixelData, error) {
	if !h.currentSourceDDSRGB32() {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS RGB32 requires its qualified byte-channel descriptor")
	}
	value, err := currentSourceDDSColorLayout(h, len(payload), levels, true)
	if err != nil {
		return NIFPixelData{}, err
	}

	if h.PixelFormatFlags&1 == 0 {
		h.AMask = 0
	}
	value.Pixels = make([]byte, len(payload))

	h.CopyRGBA32(value.Pixels, payload)
	return value, nil
}

func currentSourceDDSColorLayout(h DDSHeader, payloadBytes int, levels uint32, alpha bool) (NIFPixelData, error) {
	if levels == 0 || h.Width == 0 || h.Height == 0 {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS direct-color requires explicit nonempty mip dimensions")
	}
	value := currentRGBPixelValue(alpha)
	value.Faces = 1
	stride := uint64(value.BytesPerPixel)
	sourceStride := uint64(h.RGBBitCount / 8)
	if sourceStride == 0 || h.RGBBitCount%8 != 0 {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS direct-color requires whole-byte source pixels")
	}
	w, height, offset, sourceOffset := h.Width, h.Height, uint64(0), uint64(0)
	for level := uint32(0); level < levels; level++ {
		texels := uint64(w) * uint64(height)
		if texels > math.MaxUint32/stride || offset > math.MaxUint32-texels*stride {
			return NIFPixelData{}, unsupportedCurrent("CURRENT DDS direct-color exceeds its physical DWORD face extent")
		}
		if texels > math.MaxUint32/sourceStride || sourceOffset > math.MaxUint32-texels*sourceStride {
			return NIFPixelData{}, unsupportedCurrent("CURRENT DDS direct-color exceeds its source DWORD extent")
		}
		value.MipMaps = append(value.MipMaps, NIFMipMap{Width: w, Height: height, Offset: uint32(offset)})
		offset += texels * stride
		sourceOffset += texels * sourceStride
		w, height = max(1, w/2), max(1, height/2)
	}
	if sourceOffset != uint64(payloadBytes) {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS direct-color source mip extents differ from its validated payload")
	}
	value.BytesPerFace = uint32(offset)
	return value, nil
}
