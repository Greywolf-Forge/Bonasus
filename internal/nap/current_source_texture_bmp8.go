// SPDX-License-Identifier: MIT
package nap

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"slices"
)

func readCurrentSourceBMPFamily(r io.Reader, size int64) (NIFPixelData, [][4]byte, error) {
	buffered := bufio.NewReader(r)
	header, err := buffered.Peek(30)
	if err == nil && binary.LittleEndian.Uint16(header[28:]) == 8 {
		return readCurrentSourceBMP8(buffered, size)
	}
	value, err := readCurrentSourceBMP(buffered, size)
	return value, nil, err
}

func readCurrentSourceBMP8(r io.Reader, size int64) (NIFPixelData, [][4]byte, error) {
	var header [54]byte
	fail := func(err error) (NIFPixelData, [][4]byte, error) { return NIFPixelData{}, nil, err }
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return fail(err)
	}
	u16 := func(at int) uint16 { return binary.LittleEndian.Uint16(header[at:]) }
	u32 := func(at int) uint32 { return binary.LittleEndian.Uint32(header[at:]) }
	if string(header[:2]) != "BM" || size < int64(len(header)) || size > math.MaxUint32 || uint64(u32(2)) != uint64(size) {
		return fail(fmt.Errorf("CURRENT BMP8 has an invalid signature or actual file extent"))
	}
	if u16(6) != 0 || u16(8) != 0 || u32(14) != 40 || u16(26) != 1 || u16(28) != 8 || u32(30) != 0 ||
		(u32(46) != 0 && u32(46) != 256) || u32(50) != 0 {
		return fail(unsupportedCurrent("CURRENT BMP8 requires DIB40/planes1/BI_RGB8 and its reached256-entry palette"))
	}
	width, signedHeight := int32(u32(18)), int32(u32(22))
	if width <= 0 || signedHeight == 0 || signedHeight == math.MinInt32 {
		return fail(fmt.Errorf("CURRENT BMP8 has invalid signed dimensions"))
	}
	height := int64(signedHeight)
	if height < 0 {
		height = -height
	}
	row := uint64(width)
	stride := (row + 3) &^ uint64(3)
	stored, decoded := stride*uint64(height), row*uint64(height)
	begin := uint64(u32(10))
	const afterPalette = 54 + 256*4
	if decoded > math.MaxUint32 || decoded > uint64(math.MaxInt) || begin < afterPalette || begin > uint64(size) || stored > uint64(size)-begin {
		return fail(fmt.Errorf("CURRENT BMP8 rows or palette exceed the physical file extent"))
	}
	if declared := u32(34); declared != 0 && uint64(declared) != stored {
		return fail(fmt.Errorf("CURRENT BMP8 declared image extent differs from padded rows"))
	}
	var wire [256 * 4]byte
	if _, err := io.ReadFull(r, wire[:]); err != nil {
		return fail(err)
	}
	entries := make([][4]byte, 256)
	for i := range entries {
		entries[i] = [4]byte{wire[i*4+2], wire[i*4+1], wire[i*4], 255}
	}
	if _, err := io.CopyN(io.Discard, r, int64(begin-afterPalette)); err != nil {
		return fail(err)
	}
	pixels := make([]byte, int(decoded))
	var padding [3]byte
	for fileY := int64(0); fileY < height; fileY++ {
		y := fileY
		if signedHeight > 0 {
			y = height - 1 - fileY
		}
		at := uint64(y) * row
		if _, err := io.ReadFull(r, pixels[at:at+row]); err != nil {
			return fail(err)
		}
		if _, err := io.ReadFull(r, padding[:stride-row]); err != nil {
			return fail(err)
		}
	}
	value := newStreamCurrentPixelData().value
	value.BytesPerPixel, value.BytesPerFace, value.Faces = 1, uint32(decoded), 1
	value.MipMaps = []NIFMipMap{{Width: uint32(width), Height: uint32(height)}}
	value.Pixels = pixels
	return value, entries, nil
}

func newCurrentFilePixelPalette(a *CurrentAssets, entries [][4]byte, alpha bool) (*CurrentPixelPalette, error) {
	if a == nil || a.issuer == nil || len(entries) == 0 {
		return nil, unsupportedCurrent("file palette lacks its physical process/entries")
	}
	p := &CurrentPixelPalette{assets: a, issuer: a.issuer, revision: 1, constructing: true, count: uint32(len(entries))}
	p.value = NIFPixelPalette{Entries: slices.Clone(entries)}
	if alpha {
		p.value.HasAlpha = 1
	}
	bytes := make([]byte, len(entries)*4)
	for i, entry := range entries {
		copy(bytes[i*4:], entry[:])
	}
	p.allocation = &currentPaletteAllocation{bytes: uint64(len(bytes)), known: bytes}
	if err := p.finishSourceLoad(); err != nil {
		return p, err
	}
	p.constructing = false
	p.registerProcess()
	return p, nil
}

func newCurrentFilePixels(a *CurrentAssets, value NIFPixelData, entries [][4]byte) (*CurrentPixelData, error) {
	pixels, err := NewCurrentPixelData(value)
	if err != nil || entries == nil {
		return pixels, err
	}
	palette, err := newCurrentFilePixelPalette(a, entries, value.Format == 3)
	if err != nil {
		return nil, &CurrentPixelOperationCleanupError{cause: err, pixels: []*CurrentPixelData{pixels}, palette: palette}
	}
	if err = pixels.setPalette(palette); err != nil {
		return nil, &CurrentPixelOperationCleanupError{cause: err, pixels: []*CurrentPixelData{pixels}, palette: palette}
	}
	return pixels, nil
}
