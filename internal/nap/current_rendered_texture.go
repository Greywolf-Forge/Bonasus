// SPDX-License-Identifier: MIT
package nap

type CurrentRenderedTextureData interface {
	DeleteCurrentRenderedTextureData() error
	BorrowCurrentShaderTextureObject() (CurrentShaderTextureObject, error)
}
type CurrentRenderedTextureReference struct{ value *currentRenderedTexture }
type currentRenderedTexture struct {
	currentTextureProcessLinks
	life           currentAnimationLifetime
	preferences    SourceTexturePreferences
	buffer         *current2DBuffer
	data           CurrentRenderedTextureData
	bufferPending  *currentRenderedBufferStore
	terminalBuffer *current2DBuffer
	terminalData   CurrentRenderedTextureData
	terminalCall   currentTextureCallback
}
type currentRenderedBufferStore struct {
	old, incoming *current2DBuffer
	phase         uint8
	executing     bool
}

func (p *EffectIssuer) NewCurrentRenderedTexture() (CurrentRenderedTextureReference, error) {
	if p == nil || !p.geometryDataIDReady {
		return CurrentRenderedTextureReference{}, unsupportedCurrent("rendered texture requires its initialized process")
	}
	t := &currentRenderedTexture{life: currentAnimationLifetime{kind: "NiTexture"},
		preferences: SourceTexturePreferences{PixelLayout: 6, AlphaFormat: 3, MipMapFormat: 2}}
	p.registerCurrentTexture(CurrentTextureReference{rendered: t})
	t.life.kind = "NiRenderedTexture"
	return CurrentRenderedTextureReference{value: t}, nil
}
func (r CurrentRenderedTextureReference) IsNull() bool { return r.value == nil }
func (r CurrentRenderedTextureReference) physical() (*currentRenderedTexture, error) {
	if r.value == nil || r.value.life.retired {
		return nil, unsupportedCurrent("NiRenderedTexture has no physical receiver")
	}
	return r.value, nil
}
func (r CurrentRenderedTextureReference) live() (*currentRenderedTexture, error) {
	t, err := r.physical()
	if err != nil {
		return nil, err
	}
	if t.life.terminal {
		return nil, unsupportedCurrent("NiRenderedTexture is retiring")
	}
	return t, nil
}
func (r CurrentRenderedTextureReference) ReferenceCount() (uint32, error) {
	if r.value == nil {
		return 0, unsupportedCurrent("NULL NiRenderedTexture")
	}
	return r.value.life.references, nil
}
func (r CurrentRenderedTextureReference) Retain() error {
	if r.value == nil {
		return nil
	}
	return r.value.life.retain()
}
func (r CurrentRenderedTextureReference) Release() error {
	if r.value == nil {
		return nil
	}
	return textureCallError("NiRenderedTexture release", r.value.release(), r.Release)
}
func (t *currentRenderedTexture) release() error { return t.life.release(t.destroy) }

func (r CurrentRenderedTextureReference) DeleteUnowned() error {
	if r.value == nil {
		return nil
	}
	t := r.value
	if t.life.references != 0 {
		return unsupportedCurrent("rendered factory deletion requires its unowned result")
	}
	t.life.terminal = true
	return textureCallError("NiRenderedTexture factory deletion", t.destroy(), r.DeleteUnowned)
}
func (r CurrentRenderedTextureReference) Preferences() (SourceTexturePreferences, error) {
	t, err := r.physical()
	if err != nil {
		return SourceTexturePreferences{}, err
	}
	return t.preferences, nil
}
func (r CurrentRenderedTextureReference) SetPreferences(v SourceTexturePreferences) error {
	t, err := r.live()
	if err != nil {
		return err
	}
	t.preferences = v
	return nil
}

func (r CurrentRenderedTextureReference) Buffer() (Current2DBufferReference, error) {
	t, err := r.physical()
	if err != nil {
		return Current2DBufferReference{}, err
	}
	return Current2DBufferReference{value: t.buffer}, nil
}
func (r CurrentRenderedTextureReference) Dimensions() (uint32, uint32, error) {
	t, err := r.live()
	if err != nil {
		return 0, 0, err
	}
	if t.buffer == nil {
		return 0, 0, nil
	}
	return (Current2DBufferReference{value: t.buffer}).Dimensions()
}
func (r CurrentRenderedTextureReference) SetBuffer(value Current2DBufferReference) error {
	t, err := r.physical()
	if err != nil {
		return err
	}
	if t.life.terminal {
		return unsupportedCurrent("rendered buffer assignment reached a retiring receiver")
	}
	if t.bufferPending != nil {
		if t.bufferPending.incoming != value.value {
			return unsupportedCurrent("rendered buffer assignment must finish its captured incoming first")
		}
		return t.resumeBuffer(t.bufferPending)
	}
	if t.buffer == value.value {
		return nil
	}
	f := &currentRenderedBufferStore{old: t.buffer, incoming: value.value}
	t.bufferPending = f
	return t.resumeBuffer(f)
}
func (t *currentRenderedTexture) resumeBuffer(f *currentRenderedBufferStore) error {
	if f.phase == 3 {
		return nil
	}
	if t.bufferPending != f || f.executing {
		return unsupportedCurrent("rendered buffer assignment has no resumable frame at this call site")
	}
	f.executing = true
	err := t.finishBuffer()
	f.executing = false
	return textureCallError("rendered buffer assignment", err, func() error { return t.resumeBuffer(f) })
}
func (t *currentRenderedTexture) finishBuffer() error {
	f := t.bufferPending
	if f == nil {
		return nil
	}
	if f.phase == 0 {
		if f.old != nil {
			if err := f.old.release(); err != nil {
				return err
			}
		}
		f.phase = 1
	}
	if f.phase == 1 {
		if t.life.retired {
			return unsupportedCurrent("rendered buffer store reached a deleted receiver")
		}
		t.buffer = f.incoming
		f.phase = 2
	}
	if f.phase == 2 {
		if f.incoming != nil {
			if err := f.incoming.life.retain(); err != nil {
				return err
			}
		}
		f.phase = 3
	}
	t.bufferPending = nil
	return nil
}

func (r CurrentRenderedTextureReference) SetRendererData(data CurrentRenderedTextureData) error {
	t, err := r.physical()
	if err != nil {
		return err
	}
	if data != nil && !currentShaderTexturePointer(data) {
		return unsupportedCurrent("rendered data is not a physical pointer")
	}
	t.data = data
	return nil
}
func (r CurrentRenderedTextureReference) RendererData() (CurrentRenderedTextureData, error) {
	t, err := r.physical()
	if err != nil {
		return nil, err
	}
	return t.data, nil
}
func (r CurrentRenderedTextureReference) ShaderTextureObject() (CurrentShaderTextureObject, error) {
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
		return nil, unsupportedCurrent("rendered shader object is not a physical pointer")
	}
	return object, nil
}
func (t *currentRenderedTexture) destroy() error {
	if t.life.retired {
		return nil
	}
	if t.bufferPending != nil {
		return unsupportedCurrent("rendered texture terminal has an unfinished buffer assignment")
	}
	if t.life.phase == 0 {
		t.terminalBuffer = t.buffer
		t.life.phase = 1
	}
	if t.life.phase == 1 {
		if t.terminalBuffer != nil {
			if err := t.terminalBuffer.release(); err != nil {
				return err
			}
		}
		t.life.phase = 2
	}
	if t.life.phase == 2 {
		t.terminalData = t.data
		t.life.kind = "NiTexture"
		t.life.phase = 3
	}
	if t.life.phase == 3 {
		if t.terminalData != nil {
			if err := t.terminalCall.call(t.terminalData.DeleteCurrentRenderedTextureData); err != nil {
				return err
			}
		}
		t.life.phase = 4
	}
	if t.life.phase == 4 {
		(CurrentTextureReference{rendered: t}).unregisterProcess()
		t.life.phase = 5
	}

	t.life.kind = "NiRefObject"
	t.life.retired = true
	return nil
}
