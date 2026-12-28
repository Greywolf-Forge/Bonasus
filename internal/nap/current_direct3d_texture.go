// SPDX-License-Identifier: MIT
package nap

type CurrentDirect3DTextureData interface {
	DeleteCurrentDirect3DTextureData() error
	CurrentDirect3DTextureHeight() uint32
	CurrentDirect3DTextureWidth() uint32
	BorrowCurrentShaderTextureObject() (CurrentShaderTextureObject, error)
}

type CurrentDirect3DTextureReference struct{ value *currentDirect3DTexture }
type currentDirect3DTexture struct {
	currentTextureProcessLinks
	life                    currentAnimationLifetime
	preferences             SourceTexturePreferences
	width, height           uint32
	widthKnown, heightKnown bool
	data                    CurrentDirect3DTextureData
	terminalData            CurrentDirect3DTextureData
	terminalCall            currentTextureCallback
}

func (p *EffectIssuer) NewCurrentDirect3DTexture() (CurrentDirect3DTextureReference, error) {
	if p == nil || !p.geometryDataIDReady {
		return CurrentDirect3DTextureReference{}, unsupportedCurrent("direct texture requires its initialized process")
	}
	t := &currentDirect3DTexture{life: currentAnimationLifetime{kind: "NiTexture"},
		preferences: SourceTexturePreferences{PixelLayout: 6, AlphaFormat: 3, MipMapFormat: 2}}
	p.registerCurrentTexture(CurrentTextureReference{direct: t})
	t.life.kind = "NiDX9Direct3DTexture"
	return CurrentDirect3DTextureReference{value: t}, nil
}
func (r CurrentDirect3DTextureReference) IsNull() bool { return r.value == nil }
func (r CurrentDirect3DTextureReference) physical() (*currentDirect3DTexture, error) {
	if r.value == nil || r.value.life.retired {
		return nil, unsupportedCurrent("NiDX9Direct3DTexture has no physical receiver")
	}
	return r.value, nil
}
func (r CurrentDirect3DTextureReference) live() (*currentDirect3DTexture, error) {
	t, err := r.physical()
	if err != nil {
		return nil, err
	}
	if t.life.terminal {
		return nil, unsupportedCurrent("NiDX9Direct3DTexture is retiring")
	}
	return t, nil
}
func (r CurrentDirect3DTextureReference) ReferenceCount() (uint32, error) {
	if r.value == nil {
		return 0, unsupportedCurrent("NULL NiDX9Direct3DTexture")
	}
	return r.value.life.references, nil
}
func (r CurrentDirect3DTextureReference) Retain() error {
	if r.value == nil {
		return nil
	}
	return r.value.life.retain()
}
func (r CurrentDirect3DTextureReference) Release() error {
	if r.value == nil {
		return nil
	}
	return textureCallError("NiDX9Direct3DTexture release", r.value.release(), r.Release)
}
func (t *currentDirect3DTexture) release() error { return t.life.release(t.destroy) }

func (r CurrentDirect3DTextureReference) DeleteUnowned() error {
	if r.value == nil {
		return nil
	}
	t := r.value
	if t.life.references != 0 {
		return unsupportedCurrent("direct texture deletion requires its unowned result")
	}
	t.life.terminal = true
	return textureCallError("NiDX9Direct3DTexture deletion", t.destroy(), r.DeleteUnowned)
}
func (r CurrentDirect3DTextureReference) Preferences() (SourceTexturePreferences, error) {
	t, err := r.physical()
	if err != nil {
		return SourceTexturePreferences{}, err
	}
	return t.preferences, nil
}
func (r CurrentDirect3DTextureReference) Dimensions() (uint32, uint32, error) {
	t, err := r.live()
	if err != nil {
		return 0, 0, err
	}
	if !t.widthKnown || !t.heightKnown {
		return 0, 0, unsupportedCurrent("direct texture dimensions have not reached their physical stores")
	}
	return t.width, t.height, nil
}
func (r CurrentDirect3DTextureReference) RendererData() (CurrentDirect3DTextureData, error) {
	t, err := r.physical()
	if err != nil {
		return nil, err
	}
	return t.data, nil
}

func (r CurrentDirect3DTextureReference) PublishRendererData(data CurrentDirect3DTextureData) error {
	t, err := r.physical()
	if err != nil {
		return err
	}
	if !currentShaderTexturePointer(data) {
		return unsupportedCurrent("direct texture publication requires its actual nonNULL data pointer")
	}
	t.height = data.CurrentDirect3DTextureHeight()
	t.heightKnown = true
	t.width = data.CurrentDirect3DTextureWidth()
	t.widthKnown = true
	t.data = data
	return nil
}
func (r CurrentDirect3DTextureReference) ShaderTextureObject() (CurrentShaderTextureObject, error) {
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	if t.data == nil {
		return nil, nil
	}
	object, err := t.data.BorrowCurrentShaderTextureObject()
	if err != nil {
		return nil, err
	}
	if object != nil && !currentShaderTexturePointer(object) {
		return nil, unsupportedCurrent("direct shader object is not a physical pointer")
	}
	return object, nil
}
func (t *currentDirect3DTexture) destroy() error {
	if t.life.retired {
		return nil
	}
	if t.life.phase == 0 {
		t.terminalData = t.data
		t.life.kind = "NiTexture"
		t.life.phase = 1
	}
	if t.life.phase == 1 {
		if t.terminalData != nil {
			if err := t.terminalCall.call(t.terminalData.DeleteCurrentDirect3DTextureData); err != nil {
				return err
			}
		}
		t.life.phase = 2
	}
	if t.life.phase == 2 {
		(CurrentTextureReference{direct: t}).unregisterProcess()
		t.life.phase = 3
	}

	t.life.kind = "NiRefObject"
	t.life.retired = true
	return nil
}
