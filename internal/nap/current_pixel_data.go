// SPDX-License-Identifier: MIT
package nap

import (
	"bytes"
	"errors"
	"slices"
)

type CurrentPixelData struct {
	phase                          currentPixelPhase
	parameterInitEntered           bool
	parameterInitError             error
	value                          NIFPixelData
	uploadRevision                 uint64
	references                     uint32
	retired                        bool
	retirementComplete             bool
	palette                        *CurrentPixelPalette
	sourceStorage                  *currentSourcePixelStorage
	sourceMipCount, sourceRevision uint32
	snapshotPixels                 []byte
	snapshotChunks                 pixelChunks
	snapshotPixelsValid            bool
}

func NewCurrentPixelData(value NIFPixelData) (*CurrentPixelData, error) {
	if value.Palette != -1 {
		return nil, unsupportedCurrent("generated pixel data requires its actual palette owner, not an authored record index")
	}
	if value.Faces == 0 || value.BytesPerFace == 0 || len(value.MipMaps) == 0 ||
		uint64(value.Faces)*uint64(value.BytesPerFace) != uint64(len(value.Pixels)) {
		return nil, errors.New("CURRENT pixel data requires complete face storage and mip headers")
	}
	for _, mip := range value.MipMaps {
		if mip.Width == 0 || mip.Height == 0 || mip.Offset >= value.BytesPerFace {
			return nil, errors.New("CURRENT pixel mip is outside its actual face storage")
		}
	}
	if uint64(len(value.MipMaps)) > 0xffffffff {
		return nil, unsupportedCurrent("pixel mip count exceeds physical DWORD")
	}
	storage, err := currentPixelStorageLayout(uint32(len(value.MipMaps)), value.BytesPerFace, value.Faces)
	if err != nil {
		return nil, err
	}
	return &CurrentPixelData{phase: currentPixelConstructed, value: cloneCurrentPixelValue(value), references: 1, sourceStorage: storage, sourceMipCount: uint32(len(value.MipMaps))}, nil
}

func cloneCurrentPixelValue(value NIFPixelData) NIFPixelData {
	value.MipMaps = slices.Clone(value.MipMaps)
	value.Pixels = slices.Clone(value.Pixels)
	return value
}

func (p *CurrentPixelData) snapshotValue() (NIFPixelData, pixelChunks) {
	value := p.value
	value.MipMaps = slices.Clone(value.MipMaps)
	if !p.snapshotPixelsValid {
		if p.snapshotChunks != nil {
			p.snapshotChunks = p.snapshotChunks.freeze(value.Pixels)
		} else {
			p.snapshotPixels = slices.Clone(value.Pixels)
		}
		p.snapshotPixelsValid = true
	}
	value.Pixels = p.snapshotPixels
	return value, p.snapshotChunks
}

func (p *CurrentPixelData) dirtyPixelSnapshot() {
	if !p.snapshotPixelsValid {
		return
	}
	if len(p.snapshotPixels) >= 2*pixelChunkSize {
		p.snapshotChunks = pixelChunks{}
	}
	p.snapshotPixels = nil
	p.snapshotPixelsValid = false
}

func (p *CurrentPixelData) invalidatePixelSnapshot() {
	p.snapshotPixels = nil
	p.snapshotChunks = nil
	p.snapshotPixelsValid = false
}

const pixelChunkSize = 2048

type pixelChunks [][]byte

func (previous pixelChunks) freeze(src []byte) pixelChunks {
	count := (len(src) + pixelChunkSize - 1) / pixelChunkSize
	next := previous
	private := len(previous) != count
	if private {
		next = make(pixelChunks, count)
	}
	for i := range count {
		from := i * pixelChunkSize
		part := src[from:min(from+pixelChunkSize, len(src))]
		if bytes.Equal(next[i], part) {
			continue
		}
		if !private {
			next = slices.Clone(previous)
			private = true
		}
		next[i] = slices.Clone(part)
	}
	return next
}

func (c pixelChunks) size() int {
	if len(c) == 0 {
		return 0
	}
	return (len(c)-1)*pixelChunkSize + len(c[len(c)-1])
}

func (p *CurrentPixelData) valid() error {
	if p == nil || p.phase != currentPixelConstructed || p.retired {
		return errors.New("CURRENT pixel reference has no live physical owner")
	}
	return nil
}

func (p *CurrentPixelData) Retain() error {
	if err := p.valid(); err != nil {
		return err
	}
	p.references++
	return nil
}

func (p *CurrentPixelData) Release() error {
	if p != nil && p.phase == currentPixelTerminal && p.retired && !p.retirementComplete {
		return p.destroySource()
	}
	if err := p.valid(); err != nil {
		return err
	}
	if p.references == 0 {
		return errors.New("CURRENT pixel reference is not owned")
	}
	p.references--
	if p.references == 0 {
		return p.retireSource()
	}
	return nil
}

func (p *CurrentPixelData) ReplacePixels(value []byte) error {
	if err := p.valid(); err != nil {
		return err
	}
	want := uint64(len(p.value.Pixels))
	if p.sourceStorage != nil {
		want = p.sourceStorage.pixelBytes
	}
	if uint64(len(value)) != want {
		return errors.New("CURRENT pixel update changes the retained storage size")
	}
	p.dirtyPixelSnapshot()
	if len(p.value.Pixels) != len(value) {
		p.value.Pixels = slices.Clone(value)
	} else {
		copy(p.value.Pixels, value)
	}
	if p.sourceStorage != nil {
		p.sourceStorage.known = nil
	}
	p.uploadRevision++
	return nil
}

type CurrentPixelDataObservation struct {
	identity       *CurrentPixelData
	value          NIFPixelData
	chunks         pixelChunks
	palette        *CurrentPixelPaletteObservation
	uploadRevision uint64
}

func (o *CurrentPixelDataObservation) Value() NIFPixelData {
	return o.ValueInto(nil)
}

func (o *CurrentPixelDataObservation) ValueInto(dst []byte) NIFPixelData {
	if o == nil {
		return NIFPixelData{}
	}
	value := o.value
	value.MipMaps = slices.Clone(value.MipMaps)
	if o.chunks == nil {
		if dst == nil {
			value.Pixels = slices.Clone(value.Pixels)
		} else {
			value.Pixels = append(dst[:0], value.Pixels...)
		}
		return value
	}
	size := o.chunks.size()
	if cap(dst) < size {
		dst = make([]byte, size)
	}
	value.Pixels = dst[:size]
	for i, part := range o.chunks {
		copy(value.Pixels[i*pixelChunkSize:], part)
	}
	return value
}

func (o *CurrentPixelDataObservation) Layout() (NIFPixelData, int) {
	if o == nil {
		return NIFPixelData{}, 0
	}
	value := o.value
	value.MipMaps = slices.Clone(value.MipMaps)
	n := len(value.Pixels)
	value.Pixels = nil
	if o.chunks != nil {
		n = o.chunks.size()
	}
	return value, n
}

func (o *CurrentPixelDataObservation) PixelsEqual(src []byte) bool {
	if o == nil {
		return false
	}
	if o.chunks == nil {
		return bytes.Equal(o.value.Pixels, src)
	}
	if len(src) != o.chunks.size() {
		return false
	}
	for _, part := range o.chunks {
		if !bytes.Equal(part, src[:len(part)]) {
			return false
		}
		src = src[len(part):]
	}
	return true
}

func (o *CurrentPixelDataObservation) UploadRevision() uint64 {
	if o == nil {
		return 0
	}
	return o.uploadRevision
}
func (o *CurrentPixelDataObservation) SamePixelData(other *CurrentPixelDataObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}

func (o *CurrentPixelDataObservation) IsPixelData(p *CurrentPixelData) bool {
	return o != nil && o.identity == p
}

func (o *CurrentPixelDataObservation) Palette() *CurrentPixelPaletteObservation {
	if o == nil {
		return nil
	}
	return o.palette
}

func (p *CurrentPixelData) Observe() (*CurrentPixelDataObservation, error) {
	return new(currentSourceTextureMemo).observePixels(p)
}
