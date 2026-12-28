// SPDX-License-Identifier: MIT
package nap

type CurrentSourceTextureObservation struct {
	identity                   *currentSourceTexture
	preferences                SourceTexturePreferences
	filename, paletteKey       string
	filenameSet, paletteKeySet bool
	static                     bool
	direct                     bool
	resident                   CurrentSourceTextureResident
	pixels                     *CurrentPixelDataObservation
}

func (o *CurrentSourceTextureObservation) Preferences() SourceTexturePreferences {
	if o == nil {
		return SourceTexturePreferences{}
	}
	return o.preferences
}
func (o *CurrentSourceTextureObservation) Filename() (string, bool) {
	if o == nil {
		return "", false
	}
	return o.filename, o.filenameSet
}
func (o *CurrentSourceTextureObservation) Static() bool       { return o != nil && o.static }
func (o *CurrentSourceTextureObservation) DirectRender() bool { return o != nil && o.direct }
func (o *CurrentSourceTextureObservation) PixelData() *CurrentPixelDataObservation {
	if o == nil {
		return nil
	}
	return o.pixels
}

func (o *CurrentSourceTextureObservation) Resident() CurrentSourceTextureResident {
	if o == nil {
		return nil
	}
	return o.resident
}

func (o *CurrentSourceTextureObservation) SameSource(other *CurrentSourceTextureObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}

type currentSourceTextureSnapshotKey struct {
	live     *currentSourceTexture
	captured *CurrentSourceTextureObservation
}
type currentPixelDataSnapshotKey struct {
	live     *CurrentPixelData
	captured *CurrentPixelDataObservation
}
type currentSourceTextureMemo struct {
	previousDraw *CurrentSourceTextureObservation

	knownMapPixels bool
	knownSources   map[currentKnownSourceTextureSnapshotKey]*CurrentSourceTextureKnownObservation
	knownPixels    map[currentKnownPixelDataSnapshotKey]*CurrentPixelDataKnownObservation
	rendered       map[*currentRenderedTexture]*CurrentRenderedTextureObservation
	directTextures map[*currentDirect3DTexture]*CurrentDirect3DTextureObservation
	sources        map[currentSourceTextureSnapshotKey]*CurrentSourceTextureObservation
	pixels         map[currentPixelDataSnapshotKey]*CurrentPixelDataObservation
	palettes       map[currentPixelPaletteSnapshotKey]*CurrentPixelPaletteObservation
}

func (m *currentSourceTextureMemo) capture(value *CurrentSourceTextureObservation) *CurrentSourceTextureObservation {
	if value == nil {
		return nil
	}
	key := currentSourceTextureSnapshotKey{captured: value}
	if previous := m.sources[key]; previous != nil {
		return previous
	}

	m.capturePixels(value.pixels)
	if m.sources == nil {
		m.sources = make(map[currentSourceTextureSnapshotKey]*CurrentSourceTextureObservation)
	}
	m.sources[key] = value
	return value
}

func (m *currentSourceTextureMemo) observe(ref CurrentSourceTextureReference) (*CurrentSourceTextureObservation, error) {
	if ref.IsNull() {
		return nil, nil
	}
	t, err := ref.live()
	if err != nil {
		return nil, err
	}
	if t.filenamePending {
		return nil, unsupportedCurrent("SOURCE filename buffer has an unobserved read suffix")
	}
	key := currentSourceTextureSnapshotKey{live: t}
	if prior := m.sources[key]; prior != nil {
		return prior, nil
	}
	value := CurrentSourceTextureObservation{identity: t, preferences: t.preferences,
		filename: t.filename, filenameSet: t.filenameSet, paletteKey: t.paletteKey,
		paletteKeySet: t.paletteKeySet, static: t.static, direct: t.direct, resident: t.resident}
	if t.pixels != nil {
		value.pixels, err = m.observePixels(t.pixels)
		if err != nil {
			return nil, err
		}
	}
	o := m.previousDraw
	if o == nil || !sameDrawSource(o, &value) {
		o = new(CurrentSourceTextureObservation)
		*o = value
	}
	if m.sources == nil {
		m.sources = make(map[currentSourceTextureSnapshotKey]*CurrentSourceTextureObservation)
	}
	m.sources[key] = o
	return o, nil
}

func (r CurrentSourceTextureReference) Observe() (*CurrentSourceTextureObservation, error) {
	return new(currentSourceTextureMemo).observe(r)
}
