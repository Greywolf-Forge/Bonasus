// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
)

type currentSourcePixelStorage struct {
	bytesPerFace                         uint32
	bytes, pixelBytes, alignedFacesBytes uint64
	widthOffset, heightOffset, mipOffset uint64
	known                                []currentKnownPixelBytes
}

func newStreamCurrentPixelData() *CurrentPixelData {
	return &CurrentPixelData{phase: currentPixelConstructed, value: NIFPixelData{
		Format: 2, BitsPerPixel: 8, RendererHint: math.MaxUint32,
		Flags: 1, Palette: -1,
		Channels: [4]NIFPixelChannel{
			{Type: 0x10, Convention: 3, Bits: 8, Signed: true},
			{Type: 0x13, Convention: 5, Signed: true},
			{Type: 0x13, Convention: 5, Signed: true},
			{Type: 0x13, Convention: 5, Signed: true},
		},
	}, sourceRevision: 1}
}

func (p *CurrentPixelData) loadSourceField(store func(*NIFPixelData)) error {
	if err := p.valid(); err != nil {
		return err
	}
	if store == nil {
		return errors.New("SOURCE pixel field lacks its reached store")
	}
	p.invalidatePixelSnapshot()
	store(&p.value)
	return nil
}

func (p *CurrentPixelData) loadSourceMipCount(count uint32) error {
	if err := p.valid(); err != nil {
		return err
	}
	p.sourceMipCount = count
	return nil
}

func (p *CurrentPixelData) allocateSourceStorage(mips []NIFMipMap, bytesPerFace uint32) error {
	if err := p.valid(); err != nil {
		return err
	}
	if uint64(len(mips)) != uint64(p.sourceMipCount) {
		return errors.New("SOURCE pixel allocation lacks its complete temporary mip headers")
	}
	storage, err := currentPixelStorageLayout(p.sourceMipCount, bytesPerFace, p.value.Faces)
	if err != nil {
		return err
	}
	p.invalidatePixelSnapshot()
	p.sourceStorage = storage

	p.value.MipMaps = slices.Clone(mips)
	p.value.BytesPerFace = bytesPerFace
	p.value.Pixels = nil
	return nil
}

func (p *CurrentPixelData) loadSourcePixels(value []byte) error {
	if err := p.valid(); err != nil {
		return err
	}
	if p.sourceStorage == nil {
		return errors.New("SOURCE pixel read lacks its physical allocation")
	}
	if uint64(len(value)) > p.sourceStorage.pixelBytes {
		return errors.New("SOURCE pixel read exceeds its physical allocation")
	}
	p.invalidatePixelSnapshot()
	p.value.Pixels = slices.Clone(value)
	p.sourceStorage.known = nil
	if uint64(len(value)) != p.sourceStorage.pixelBytes {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (p *CurrentPixelData) sourcePixelsKnown() bool {
	return p.sourceStorage == nil || uint64(len(p.value.Pixels)) == p.sourceStorage.pixelBytes
}

func (p *CurrentPixelData) setPalette(value *CurrentPixelPalette) error {
	if err := p.valid(); err != nil {
		return err
	}
	if value != nil {
		if err := value.valid(); err != nil {
			return err
		}
	}
	if p.palette == value {
		return nil
	}
	if p.palette != nil {
		if err := p.palette.release(); err != nil {
			return err
		}
	}
	p.palette = value
	if value != nil {
		return value.retain()
	}
	return nil
}

func (p *CurrentPixelData) Palette() (*CurrentPixelPalette, error) {
	if err := p.valid(); err != nil {
		return nil, err
	}
	return p.palette, nil
}

func (p *CurrentPixelData) destroySource() error {
	if p.palette != nil {
		if err := p.palette.release(); err != nil {
			return fmt.Errorf("CURRENT pixel palette retirement: %w", err)
		}
		p.palette = nil
	}
	p.invalidatePixelSnapshot()
	p.sourceStorage = nil
	p.value.MipMaps, p.value.Pixels = nil, nil
	p.retirementComplete = true
	return nil
}

func currentPixelStorageLayout(mipCount, bytesPerFace, faces uint32) (*currentSourcePixelStorage, error) {
	aligned := (uint64(bytesPerFace) + 3) &^ uint64(3)
	faceBytes := aligned * uint64(faces)
	extent := faceBytes + 12*uint64(mipCount) + 4
	if aligned > math.MaxUint32 || faceBytes > math.MaxUint32 || extent > math.MaxUint32 {
		return nil, unsupportedCurrent("pixel allocation exceeds the host-qualified32-bit physical extent")
	}
	return &currentSourcePixelStorage{bytesPerFace: bytesPerFace, bytes: extent, pixelBytes: uint64(bytesPerFace) * uint64(faces), alignedFacesBytes: faceBytes,
		widthOffset: faceBytes, heightOffset: faceBytes + 4*uint64(mipCount), mipOffset: faceBytes + 8*uint64(mipCount)}, nil
}
