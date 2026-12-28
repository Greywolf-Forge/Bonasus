// SPDX-License-Identifier: MIT
package nap

type CurrentSourceTextureKnownObservation struct {
	identity                   *currentSourceTexture
	preferences                SourceTexturePreferences
	filename, paletteKey       string
	filenameSet, paletteKeySet bool
	static, direct             bool
	resident                   CurrentSourceTextureResident
	pixels                     *CurrentPixelDataKnownObservation
}

func (o *CurrentSourceTextureKnownObservation) Preferences() SourceTexturePreferences {
	if o == nil {
		return SourceTexturePreferences{}
	}
	return o.preferences
}
func (o *CurrentSourceTextureKnownObservation) Filename() (string, bool) {
	if o == nil {
		return "", false
	}
	return o.filename, o.filenameSet
}
func (o *CurrentSourceTextureKnownObservation) Static() bool       { return o != nil && o.static }
func (o *CurrentSourceTextureKnownObservation) DirectRender() bool { return o != nil && o.direct }
func (o *CurrentSourceTextureKnownObservation) Resident() CurrentSourceTextureResident {
	if o == nil {
		return nil
	}
	return o.resident
}
func (o *CurrentSourceTextureKnownObservation) PixelData() *CurrentPixelDataKnownObservation {
	if o == nil {
		return nil
	}
	return o.pixels
}
func (o *CurrentSourceTextureKnownObservation) SameSource(other *CurrentSourceTextureKnownObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}

func (o *CurrentSourceTextureKnownObservation) IsSourceTexture(ref CurrentSourceTextureReference) bool {
	return o != nil && o.identity == ref.source
}

type currentKnownSourceTextureSnapshotKey struct {
	live     *currentSourceTexture
	captured *CurrentSourceTextureKnownObservation
}
type currentKnownPixelDataSnapshotKey struct {
	live     *CurrentPixelData
	captured *CurrentPixelDataKnownObservation
}

func (r CurrentSourceTextureReference) ObserveKnownPixels() (*CurrentSourceTextureKnownObservation, error) {
	return new(currentSourceTextureMemo).observeKnownSource(r)
}

func (m *currentSourceTextureMemo) observeKnownSource(ref CurrentSourceTextureReference) (*CurrentSourceTextureKnownObservation, error) {
	if ref.IsNull() {
		return nil, nil
	}
	t, err := ref.live()
	if err != nil {
		return nil, err
	}
	if t.filenamePending {
		return nil, unsupportedCurrent("known SOURCE observation reached an unobserved filename suffix")
	}
	key := currentKnownSourceTextureSnapshotKey{live: t}
	if prior := m.knownSources[key]; prior != nil {
		return prior, nil
	}
	o := &CurrentSourceTextureKnownObservation{identity: t, preferences: t.preferences,
		filename: t.filename, filenameSet: t.filenameSet, paletteKey: t.paletteKey,
		paletteKeySet: t.paletteKeySet, static: t.static, direct: t.direct, resident: t.resident}
	if t.pixels != nil {
		o.pixels, err = m.observeKnownPixels(t.pixels)
		if err != nil {
			return nil, err
		}
	}
	if m.knownSources == nil {
		m.knownSources = make(map[currentKnownSourceTextureSnapshotKey]*CurrentSourceTextureKnownObservation)
	}
	m.knownSources[key] = o
	return o, nil
}

func (m *currentSourceTextureMemo) captureKnownPixels(value *CurrentPixelDataKnownObservation) {
	if value == nil {
		return
	}
	m.capturePalette(value.palette)
	if m.knownPixels == nil {
		m.knownPixels = make(map[currentKnownPixelDataSnapshotKey]*CurrentPixelDataKnownObservation)
	}
	m.knownPixels[currentKnownPixelDataSnapshotKey{captured: value}] = value
}

func (m *currentSourceTextureMemo) captureKnownSource(value *CurrentSourceTextureKnownObservation) *CurrentSourceTextureKnownObservation {
	if value == nil {
		return nil
	}
	key := currentKnownSourceTextureSnapshotKey{captured: value}
	if prior := m.knownSources[key]; prior != nil {
		return prior
	}

	m.captureKnownPixels(value.pixels)
	if m.knownSources == nil {
		m.knownSources = make(map[currentKnownSourceTextureSnapshotKey]*CurrentSourceTextureKnownObservation)
	}
	m.knownSources[key] = value
	return value
}
