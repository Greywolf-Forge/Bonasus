// SPDX-License-Identifier: MIT
package nap

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
)

func readCurrentSourceBMP(r io.Reader, size int64) (NIFPixelData, error) {
	return readRGBBitmap(r, size, false)
}

func DecodeCanvasBMP(r io.Reader, size int64) (NIFPixelData, error) {
	return readRGBBitmap(r, size, true)
}

func readRGBBitmap(r io.Reader, size int64, canvas bool) (NIFPixelData, error) {
	var header [54]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return NIFPixelData{}, err
	}
	u16 := func(at int) uint16 { return binary.LittleEndian.Uint16(header[at:]) }
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(header[at:]) }
	if string(header[:2]) != "BM" {
		return NIFPixelData{}, fmt.Errorf("CURRENT BMP has no BITMAPFILEHEADER signature")
	}
	if size < int64(len(header)) || size > math.MaxUint32 || uint64(u32(2)) != uint64(size) {
		return NIFPixelData{}, fmt.Errorf("CURRENT BMP file extent differs from its actual source size")
	}
	if u16(6) != 0 || u16(8) != 0 || u32(14) != 40 || u16(26) != 1 ||
		u16(28) != 24 || u32(30) != 0 || u32(46) != 0 || u32(50) != 0 {
		return NIFPixelData{}, unsupportedCurrent("CURRENT BMP requires DIB40/planes1/BI_RGB24 without palette metadata")
	}
	width, signedHeight := int32(u32(18)), int32(u32(22))
	if width <= 0 || signedHeight == 0 || signedHeight == math.MinInt32 {
		return NIFPixelData{}, fmt.Errorf("CURRENT BMP has invalid signed dimensions")
	}
	height := int64(signedHeight)
	if height < 0 {
		height = -height
	}
	rowBytes := uint64(width) * 3
	stride := (rowBytes + 3) &^ uint64(3)
	stored, decoded := stride*uint64(height), rowBytes*uint64(height)
	begin := uint64(u32(10))
	if decoded > math.MaxUint32 || decoded > uint64(math.MaxInt) {
		return NIFPixelData{}, unsupportedCurrent("CURRENT BMP exceeds its physical DWORD pixel extent")
	}
	if begin < uint64(len(header)) || begin > uint64(size) || stored > uint64(size)-begin {
		return NIFPixelData{}, fmt.Errorf("CURRENT BMP pixel rows are truncated or overlap the header")
	}
	if declared := u32(34); declared != 0 && uint64(declared) != stored && !(canvas && begin+uint64(declared) == uint64(size) && uint64(size) == (begin+stored+3)&^3) {
		return NIFPixelData{}, fmt.Errorf("CURRENT BMP declared image extent differs from its padded rows")
	}

	if _, err := io.CopyN(io.Discard, r, int64(begin)-int64(len(header))); err != nil {
		return NIFPixelData{}, err
	}
	pixels := make([]byte, int(decoded))
	var padding [3]byte
	for fileY := int64(0); fileY < height; fileY++ {
		y := fileY
		if signedHeight > 0 {
			y = height - 1 - fileY
		}
		at := uint64(y) * rowBytes
		row := pixels[at : at+rowBytes]
		if _, err := io.ReadFull(r, row); err != nil {
			return NIFPixelData{}, err
		}
		if _, err := io.ReadFull(r, padding[:stride-rowBytes]); err != nil {
			return NIFPixelData{}, err
		}
		for x := 0; x < len(row); x += 3 {
			row[x], row[x+2] = row[x+2], row[x]
		}
	}

	return NIFPixelData{
		Format: 0, Flags: 1, BitsPerPixel: 24, RendererHint: math.MaxUint32,
		Channels: [4]NIFPixelChannel{
			{Type: 0, Convention: 0, Bits: 8, Signed: true},
			{Type: 1, Convention: 0, Bits: 8, Signed: true},
			{Type: 2, Convention: 0, Bits: 8, Signed: true},
			{Type: 19, Convention: 5, Signed: true},
		},
		Palette: -1, BytesPerPixel: 3, BytesPerFace: uint32(decoded), Faces: 1,
		MipMaps: []NIFMipMap{{Width: uint32(width), Height: uint32(height)}},
		Pixels:  pixels,
	}, nil
}
