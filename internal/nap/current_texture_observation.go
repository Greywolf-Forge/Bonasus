// SPDX-License-Identifier: MIT
package nap

type CurrentTextureObservation struct {
	source      *CurrentSourceTextureObservation
	sourceKnown *CurrentSourceTextureKnownObservation
	rendered    *CurrentRenderedTextureObservation
	direct      *CurrentDirect3DTextureObservation
}

func (o *CurrentTextureObservation) Class() CurrentTextureClass {
	if o == nil {
		return CurrentTextureNull
	}
	if o.rendered != nil {
		return CurrentTextureRendered
	}
	if o.direct != nil {
		return CurrentTextureDirect3D
	}
	if o.source != nil || o.sourceKnown != nil {
		return CurrentTextureSource
	}
	return CurrentTextureNull
}
func (o *CurrentTextureObservation) SourceTexture() (*CurrentSourceTextureObservation, error) {
	if o != nil && o.direct != nil {
		return nil, unsupportedCurrent("direct observation is not SOURCE")
	}
	if o != nil && o.sourceKnown != nil {
		return nil, unsupportedCurrent("known-range SOURCE observation is not a dense SOURCE view")
	}
	if o != nil && o.rendered != nil {
		return nil, unsupportedCurrent("rendered observation is not SOURCE")
	}
	if o == nil {
		return nil, nil
	}
	return o.source, nil
}
func (o *CurrentTextureObservation) RenderedTexture() (*CurrentRenderedTextureObservation, error) {
	if o != nil && o.direct != nil {
		return nil, unsupportedCurrent("direct observation is not rendered")
	}
	if o != nil && (o.source != nil || o.sourceKnown != nil) {
		return nil, unsupportedCurrent("SOURCE observation is not rendered")
	}
	if o == nil {
		return nil, nil
	}
	return o.rendered, nil
}

func (o *CurrentTextureObservation) Direct3DTexture() (*CurrentDirect3DTextureObservation, error) {
	if o == nil {
		return nil, nil
	}
	if o.source != nil || o.sourceKnown != nil || o.rendered != nil {
		return nil, unsupportedCurrent("texture observation is not NiDX9Direct3DTexture")
	}
	return o.direct, nil
}

func (o *CurrentTextureObservation) KnownSourceTexture() (*CurrentSourceTextureKnownObservation, bool) {
	if o == nil || o.sourceKnown == nil {
		return nil, false
	}
	return o.sourceKnown, true
}

type CurrentRenderedTextureObservation struct {
	identity      *currentRenderedTexture
	preferences   SourceTexturePreferences
	width, height uint32
	data          CurrentRenderedTextureData
}

func (o *CurrentRenderedTextureObservation) Preferences() SourceTexturePreferences {
	if o == nil {
		return SourceTexturePreferences{}
	}
	return o.preferences
}
func (o *CurrentRenderedTextureObservation) Dimensions() (uint32, uint32) {
	if o == nil {
		return 0, 0
	}
	return o.width, o.height
}
func (o *CurrentRenderedTextureObservation) RendererData() CurrentRenderedTextureData {
	if o == nil {
		return nil
	}
	return o.data
}
func (o *CurrentRenderedTextureObservation) SameTexture(other *CurrentRenderedTextureObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}
func (r CurrentRenderedTextureReference) Observe() (*CurrentRenderedTextureObservation, error) {
	return new(currentSourceTextureMemo).observeRendered(r)
}
func (m *currentSourceTextureMemo) observeRendered(r CurrentRenderedTextureReference) (*CurrentRenderedTextureObservation, error) {
	if r.IsNull() {
		return nil, nil
	}
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	if prior := m.rendered[t]; prior != nil {
		return prior, nil
	}
	width, height, err := r.Dimensions()
	if err != nil {
		return nil, err
	}
	o := &CurrentRenderedTextureObservation{identity: t, preferences: t.preferences, width: width, height: height, data: t.data}
	if m.rendered == nil {
		m.rendered = make(map[*currentRenderedTexture]*CurrentRenderedTextureObservation)
	}
	m.rendered[t] = o
	return o, nil
}
func (r CurrentTextureReference) Observe() (*CurrentTextureObservation, error) {
	if r.IsNull() {
		return nil, nil
	}
	if err := r.live(); err != nil {
		return nil, err
	}
	if r.source != nil {
		o, err := (CurrentSourceTextureReference{source: r.source}).Observe()
		if err != nil {
			return nil, err
		}
		return &CurrentTextureObservation{source: o}, nil
	}
	if r.direct != nil {
		o, err := (CurrentDirect3DTextureReference{value: r.direct}).Observe()
		if err != nil {
			return nil, err
		}
		return &CurrentTextureObservation{direct: o}, nil
	}
	o, err := (CurrentRenderedTextureReference{value: r.rendered}).Observe()
	if err != nil {
		return nil, err
	}
	return &CurrentTextureObservation{rendered: o}, nil
}

func (d NIFTextureDescriptorRaw) ObserveCurrentTexture() (*CurrentTextureObservation, bool, error) {
	if d.currentMap != nil && d.currentMap.terminal {
		return nil, false, unsupportedCurrent("CURRENT Map is retiring")
	}
	if d.sourceObserved {
		if d.directObservation != nil {
			return &CurrentTextureObservation{direct: d.directObservation}, true, nil
		}
		if d.renderedObservation != nil {
			return &CurrentTextureObservation{rendered: d.renderedObservation}, true, nil
		}
		if d.knownSourceObservation != nil {
			return &CurrentTextureObservation{sourceKnown: d.knownSourceObservation}, true, d.sourcePublicationErr
		}
		if d.sourceObservation == nil {
			return nil, true, d.sourcePublicationErr
		}
		return &CurrentTextureObservation{source: d.sourceObservation}, true, d.sourcePublicationErr
	}
	if d.currentSource == nil {
		return nil, false, nil
	}
	o, err := d.currentSource.Borrow().Observe()
	return o, true, err
}

func (e CurrentGeometryTextureExecution) Texture(slot int) (CurrentTextureReference, error) {
	mapping, present, err := e.readMap(slot)
	if err != nil {
		return CurrentTextureReference{}, err
	}
	if !present || mapping == nil {
		return CurrentTextureReference{}, unsupportedCurrent("texture read has no reached physical Map%d", slot)
	}
	return mapping.CurrentTexture()
}
