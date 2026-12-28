// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type CurrentPixelKnownRange struct {
	Offset uint32
	Bytes  []byte
}

type CurrentPixelDataKnownObservation struct {
	identity       *CurrentPixelData
	layout         NIFPixelData
	palette        *CurrentPixelPaletteObservation
	uploadRevision uint64
	faceStride     uint64
	ranges         []CurrentPixelKnownRange
}

func (o *CurrentPixelDataKnownObservation) Layout() NIFPixelData {
	if o == nil {
		return NIFPixelData{}
	}
	return cloneCurrentPixelValue(o.layout)
}

func (o *CurrentPixelDataKnownObservation) FaceStride() uint64 {
	if o == nil {
		return 0
	}
	return o.faceStride
}

func (o *CurrentPixelDataKnownObservation) LinearRowStride(mip uint32) (uint64, error) {
	if o == nil || uint64(mip) >= uint64(len(o.layout.MipMaps)) {
		return 0, errors.New("CURRENT known pixel observation has no requested mip")
	}
	v := &o.layout
	if v.Tiling != 0 || (v.Format != 0 && v.Format != 1) || v.BytesPerPixel == 0 ||
		uint64(v.BitsPerPixel) != uint64(v.BytesPerPixel)*8 {
		return 0, unsupportedCurrent("known pixel row stride requires linear RGB/RGBA byte layout")
	}
	m := v.MipMaps[mip]
	row := uint64(m.Width) * uint64(v.BytesPerPixel)
	if m.Offset > v.BytesPerFace || row > 0xffffffff ||
		(row != 0 && uint64(m.Height) > (uint64(v.BytesPerFace)-uint64(m.Offset))/row) {
		return 0, unsupportedCurrent("known pixel linear mip exceeds its actual face storage")
	}
	return row, nil
}

func (o *CurrentPixelDataKnownObservation) KnownRanges() []CurrentPixelKnownRange {
	if o == nil {
		return nil
	}
	value := slices.Clone(o.ranges)
	for i := range value {
		value[i].Bytes = slices.Clone(value[i].Bytes)
	}
	return value
}
func (o *CurrentPixelDataKnownObservation) UploadRevision() uint64 {
	if o == nil {
		return 0
	}
	return o.uploadRevision
}
func (o *CurrentPixelDataKnownObservation) SamePixelData(other *CurrentPixelDataKnownObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}
func (o *CurrentPixelDataKnownObservation) IsPixelData(p *CurrentPixelData) bool {
	return o != nil && o.identity == p
}
func (o *CurrentPixelDataKnownObservation) Palette() *CurrentPixelPaletteObservation {
	if o == nil {
		return nil
	}
	return o.palette
}

func (p *CurrentPixelData) ObserveKnownRanges() (*CurrentPixelDataKnownObservation, error) {
	return new(currentSourceTextureMemo).observeKnownPixels(p)
}

func (m *currentSourceTextureMemo) observeKnownPixels(p *CurrentPixelData) (*CurrentPixelDataKnownObservation, error) {
	if err := p.valid(); err != nil {
		return nil, err
	}
	key := currentKnownPixelDataSnapshotKey{live: p}
	if prior := m.knownPixels[key]; prior != nil {
		return prior, nil
	}
	s := p.sourceStorage
	if s == nil || uint64(len(p.value.MipMaps)) != uint64(p.sourceMipCount) {
		return nil, unsupportedCurrent("known pixel observation lacks its actual allocation and mip headers")
	}
	faceBytes := uint64(p.value.BytesPerFace)
	stride := (faceBytes + 3) &^ uint64(3)
	if faceBytes*uint64(p.value.Faces) != s.pixelBytes || stride*uint64(p.value.Faces) != s.alignedFacesBytes {
		return nil, errors.New("CURRENT known pixel observation has inconsistent physical face storage")
	}
	palette, err := m.observePalette(p.palette)
	if err != nil {
		return nil, err
	}
	layout := p.value
	layout.Pixels = nil
	layout.MipMaps = slices.Clone(layout.MipMaps)
	o := &CurrentPixelDataKnownObservation{identity: p, layout: layout,
		palette: palette, uploadRevision: p.uploadRevision, faceStride: stride}
	appendPacked := func(offset uint64, data []byte) error {
		if offset > s.pixelBytes || uint64(len(data)) > s.pixelBytes-offset {
			return errors.New("CURRENT known pixel range exceeds its physical payload")
		}
		for len(data) != 0 {
			if faceBytes == 0 {
				return errors.New("CURRENT known pixel payload has no face size")
			}
			face, within := offset/faceBytes, offset%faceBytes
			n := min(uint64(len(data)), faceBytes-within)
			o.ranges = append(o.ranges, CurrentPixelKnownRange{
				Offset: uint32(face*stride + within), Bytes: slices.Clone(data[:n]),
			})
			offset += n
			data = data[n:]
		}
		return nil
	}
	if err := appendPacked(0, p.value.Pixels); err != nil {
		return nil, err
	}
	for _, span := range s.known {
		if err := appendPacked(span.offset, span.data); err != nil {
			return nil, err
		}
	}
	if m.knownPixels == nil {
		m.knownPixels = make(map[currentKnownPixelDataSnapshotKey]*CurrentPixelDataKnownObservation)
	}
	m.knownPixels[key] = o
	return o, nil
}
