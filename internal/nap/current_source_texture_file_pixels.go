// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"path"
	"strings"
)

func (r CurrentSourceTextureReference) LoadPixelData() (*CurrentPixelData, error) {
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	if !t.filenameSet || t.pixels != nil {
		return t.pixels, nil
	}
	if !t.paletteKeySet {
		return nil, unsupportedCurrent("texture file requires a palette key")
	}
	pixels, err := t.owner.loadSourceTexturePixels(t.paletteKey, t.deferredReference)
	if err != nil || pixels == nil {
		return nil, err
	}

	if err := pixels.Retain(); err != nil {
		_ = pixels.Release()
		return nil, err
	}
	t.pixels = pixels
	_ = pixels.Release()
	return t.pixels, nil
}

func (a *CurrentAssets) loadSourceTexturePixels(key string, saved *string) (*CurrentPixelData, error) {

	if len(key) > 259 {
		key = key[:259]
	}

	parts, err := splitCurrentSourceFileName(key)
	if err != nil {
		return nil, err
	}
	extension := strings.ToLower(parts.extension)
	if extension == "" && parts.base != "" {
		if err := admitCurrentSourceFileName(key); err != nil {
			return nil, err
		}
		return nil, nil
	}

	if extension != ".dds" && extension != ".bmp" && extension != ".tga" && extension != ".targa" && extension != ".nif" {
		return nil, unsupportedCurrent("source image reader selection is qualified only for DDS, BMP, TGA (.tga/.targa) and NIF files: %q", key)
	}
	reader, source, err := a.issuer.openSourceFileAt(a.catalog, textureRequest(key), saved)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	if extension == ".nif" {
		pixels, err := a.readSourceTextureNIF(reader, source.Size)
		if err != nil {
			return nil, fmt.Errorf("read CURRENT source texture %s: %w", key, err)
		}
		return pixels, nil
	}
	var value NIFPixelData
	var palette [][4]byte
	var data []byte
	var header DDSHeader
	var readErr error
	if extension == ".dds" {
		data, header, readErr = readDDS2D(reader, source.Size, true)
	} else {
		value, palette, readErr = readCurrentSourceImage(reader, source.Size, extension)
	}
	closeErr := reader.Close()
	if readErr == errCurrentSourceNoPixels && closeErr == nil {
		return nil, nil
	}
	if err := errors.Join(readErr, closeErr); err != nil {
		return nil, fmt.Errorf("read CURRENT source texture %s: %w", key, err)
	}
	if extension == ".dds" {
		value, err = currentSourceDDSValue(header, data)
		if err != nil {
			return nil, err
		}
	}
	return newCurrentFilePixels(a, value, palette)
}

func readCurrentSourceImage(r io.Reader, size int64, extension string) (NIFPixelData, [][4]byte, error) {
	if extension == ".bmp" {
		return readCurrentSourceBMPFamily(r, size)
	}
	return readCurrentSourceTGA(r, size)
}

func IsTextureImage(name string) bool {
	switch strings.ToLower(path.Ext(strings.ReplaceAll(name, "\\", "/"))) {
	case ".tga", ".targa", ".bmp":
		return true
	}
	return false
}

func ReadTextureImage(r io.Reader, size int64, name string) (NIFPixelData, *NIFPixelPalette, error) {
	if !IsTextureImage(name) {
		return NIFPixelData{}, nil, unsupportedCurrent("source image reader selection for %q", name)
	}
	value, entries, err := readCurrentSourceImage(r, size, strings.ToLower(path.Ext(strings.ReplaceAll(name, "\\", "/"))))
	if err == errCurrentSourceNoPixels {
		return NIFPixelData{}, nil, fmt.Errorf("%s has no readable pixels: %w", name, fs.ErrNotExist)
	}
	if err != nil || entries == nil {
		return value, nil, err
	}
	palette := &NIFPixelPalette{Entries: entries}
	if value.Format == 3 {
		palette.HasAlpha = 1
	}
	return value, palette, nil
}

func currentSourceDDSValue(h DDSHeader, file []byte) (NIFPixelData, error) {
	var format uint32
	switch h.FourCC {
	case "":
		if !h.currentSourceDDSRGB16() && !h.currentSourceDDSRGB24() && !h.currentSourceDDSRGB32() {
			return NIFPixelData{}, unsupportedCurrent("CURRENT DDS source requires its original direct-color converter")
		}
	case "DXT1":
		format = 4
	case "DXT3":
		format = 5
	case "DXT5":
		format = 6
	default:
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS source requires its original pixel-format converter for %q", h.FourCC)
	}
	if h.Flags&0x1007 != 0x1007 || h.Caps&0x401008 == 0 {
		return NIFPixelData{}, unsupportedCurrent("DDS texture has no header or capability flags")
	}
	sourceLevels := h.currentSourceDDSLevels()
	if format != 0 && sourceLevels != h.Levels() {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS source mip selection differs from its validated DDS extent")
	}
	payload := h.Blocks(file)
	if uint64(len(payload)) > math.MaxUint32 {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS source exceeds its physical DWORD face extent")
	}
	if format == 0 {
		if h.currentSourceDDSRGB16() {
			return currentSourceDDSRGB16Value(h, payload, sourceLevels)
		}
		if h.currentSourceDDSRGB32() {
			return currentSourceDDSRGB32Value(h, payload, sourceLevels)
		}
		return currentSourceDDSRGB24Value(h, payload, sourceLevels)
	}

	value := NIFPixelData{
		Format: format, Flags: 1, RendererHint: math.MaxUint32,
		Channels: [4]NIFPixelChannel{
			{Type: 4, Convention: 4, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
		},
		Palette: -1, Faces: 1, BytesPerFace: uint32(len(payload)), Pixels: payload,
	}
	blockBytes := uint64(16)
	if format == 4 {
		blockBytes = 8
	}
	w, height, offset := h.Width, h.Height, uint64(0)
	for level := uint32(0); level < sourceLevels; level++ {
		value.MipMaps = append(value.MipMaps, NIFMipMap{Width: w, Height: height, Offset: uint32(offset)})

		offset += ((uint64(w) + 3) / 4) * ((uint64(height) + 3) / 4) * blockBytes
		w, height = max(1, w/2), max(1, height/2)
	}
	if offset != uint64(len(payload)) {
		return NIFPixelData{}, unsupportedCurrent("CURRENT DDS mip offsets differ from the validated source payload")
	}
	return value, nil
}
