// SPDX-License-Identifier: MIT
package nap

type CurrentDirect3DTextureObservation struct {
	identity                *currentDirect3DTexture
	preferences             SourceTexturePreferences
	width, height           uint32
	widthKnown, heightKnown bool
	data                    CurrentDirect3DTextureData
}

func (o *CurrentDirect3DTextureObservation) Preferences() SourceTexturePreferences {
	if o == nil {
		return SourceTexturePreferences{}
	}
	return o.preferences
}
func (o *CurrentDirect3DTextureObservation) Dimensions() (uint32, uint32, error) {
	if o == nil || !o.widthKnown || !o.heightKnown {
		return 0, 0, unsupportedCurrent("direct texture observation has unknown dimensions")
	}
	return o.width, o.height, nil
}
func (o *CurrentDirect3DTextureObservation) RendererData() CurrentDirect3DTextureData {
	if o == nil {
		return nil
	}
	return o.data
}
func (o *CurrentDirect3DTextureObservation) SameTexture(other *CurrentDirect3DTextureObservation) bool {
	return o != nil && other != nil && o.identity == other.identity
}
func (r CurrentDirect3DTextureReference) Observe() (*CurrentDirect3DTextureObservation, error) {
	return new(currentSourceTextureMemo).observeDirect3D(r)
}
func (m *currentSourceTextureMemo) observeDirect3D(r CurrentDirect3DTextureReference) (*CurrentDirect3DTextureObservation, error) {
	if r.IsNull() {
		return nil, nil
	}
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	if prior := m.directTextures[t]; prior != nil {
		return prior, nil
	}

	o := &CurrentDirect3DTextureObservation{identity: t, preferences: t.preferences,
		width: t.width, height: t.height, widthKnown: t.widthKnown, heightKnown: t.heightKnown, data: t.data}
	if m.directTextures == nil {
		m.directTextures = make(map[*currentDirect3DTexture]*CurrentDirect3DTextureObservation)
	}
	m.directTextures[t] = o
	return o, nil
}
