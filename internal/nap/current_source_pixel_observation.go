// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentPixelPaletteSnapshotKey struct {
	live     *CurrentPixelPalette
	captured *CurrentPixelPaletteObservation
}

func (m *currentSourceTextureMemo) observePalette(p *CurrentPixelPalette) (*CurrentPixelPaletteObservation, error) {
	if p == nil {
		return nil, nil
	}
	key := currentPixelPaletteSnapshotKey{live: p}
	if previous := m.palettes[key]; previous != nil {
		return previous, nil
	}
	value, err := p.Observe()
	if err != nil {
		return nil, err
	}
	if m.palettes == nil {
		m.palettes = make(map[currentPixelPaletteSnapshotKey]*CurrentPixelPaletteObservation)
	}
	m.palettes[key] = value
	return value, nil
}

func (m *currentSourceTextureMemo) capturePalette(value *CurrentPixelPaletteObservation) {
	if value == nil {
		return
	}
	if m.palettes == nil {
		m.palettes = make(map[currentPixelPaletteSnapshotKey]*CurrentPixelPaletteObservation)
	}
	m.palettes[currentPixelPaletteSnapshotKey{captured: value}] = value
}

func (m *currentSourceTextureMemo) observePixels(p *CurrentPixelData) (*CurrentPixelDataObservation, error) {
	if err := p.valid(); err != nil {
		return nil, err
	}
	key := currentPixelDataSnapshotKey{live: p}
	if previous := m.pixels[key]; previous != nil {
		return previous, nil
	}
	if !p.sourcePixelsKnown() {
		return nil, errors.New("CURRENT pixel observation reached unknown SOURCE allocation bytes")
	}
	palette, err := m.observePalette(p.palette)
	if err != nil {
		return nil, err
	}
	header, chunks := p.snapshotValue()
	value := &CurrentPixelDataObservation{identity: p, value: header, chunks: chunks,
		palette: palette, uploadRevision: p.uploadRevision}
	if m.pixels == nil {
		m.pixels = make(map[currentPixelDataSnapshotKey]*CurrentPixelDataObservation)
	}
	m.pixels[key] = value
	return value, nil
}

func (m *currentSourceTextureMemo) capturePixels(value *CurrentPixelDataObservation) {
	if value == nil {
		return
	}

	m.capturePalette(value.palette)
	if m.pixels == nil {
		m.pixels = make(map[currentPixelDataSnapshotKey]*CurrentPixelDataObservation)
	}
	m.pixels[currentPixelDataSnapshotKey{captured: value}] = value
}
