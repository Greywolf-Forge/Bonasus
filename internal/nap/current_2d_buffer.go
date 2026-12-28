// SPDX-License-Identifier: MIT
package nap

type Current2DBufferRendererData interface {
	RetainCurrentBufferData() error
	ReleaseCurrentBufferData() error
}
type Current2DBufferReference struct{ value *current2DBuffer }
type current2DBuffer struct {
	life          currentAnimationLifetime
	width, height uint32
	data          Current2DBufferRendererData
	pending       *currentBufferDataStore
	terminalData  Current2DBufferRendererData
	terminalCall  currentTextureCallback
}
type currentBufferDataStore struct {
	old, incoming   Current2DBufferRendererData
	phase           uint8
	executing       bool
	release, retain currentTextureCallback
}

func NewCurrent2DBuffer(width, height uint32) Current2DBufferReference {
	return Current2DBufferReference{value: &current2DBuffer{
		life: currentAnimationLifetime{kind: "Ni2DBuffer"}, width: width, height: height}}
}
func (r Current2DBufferReference) IsNull() bool { return r.value == nil }
func (r Current2DBufferReference) physical() (*current2DBuffer, error) {
	if r.value == nil || r.value.life.retired {
		return nil, unsupportedCurrent("Ni2DBuffer has no physical receiver")
	}
	return r.value, nil
}
func (r Current2DBufferReference) Dimensions() (uint32, uint32, error) {
	b, err := r.physical()
	if err != nil {
		return 0, 0, err
	}
	return b.width, b.height, nil
}
func (r Current2DBufferReference) ReferenceCount() (uint32, error) {
	if r.value == nil {
		return 0, unsupportedCurrent("NULL Ni2DBuffer")
	}
	return r.value.life.references, nil
}
func (r Current2DBufferReference) Retain() error {
	if r.value == nil {
		return nil
	}
	return r.value.life.retain()
}
func (r Current2DBufferReference) Release() error {
	if r.value == nil {
		return nil
	}
	return textureCallError("Ni2DBuffer release", r.value.release(), r.Release)
}
func (b *current2DBuffer) release() error { return b.life.release(b.destroy) }
func (r Current2DBufferReference) RendererData() (Current2DBufferRendererData, error) {
	b, err := r.physical()
	if err != nil {
		return nil, err
	}
	return b.data, nil
}

func (r Current2DBufferReference) SetRendererData(data Current2DBufferRendererData) error {
	b, err := r.physical()
	if err != nil {
		return err
	}
	if b.life.terminal {
		return unsupportedCurrent("buffer data assignment reached a retiring receiver")
	}
	if data != nil && !currentShaderTexturePointer(data) {
		return unsupportedCurrent("buffer data is not a physical pointer")
	}
	if b.pending != nil {
		if b.pending.incoming != data {
			return unsupportedCurrent("buffer data assignment must finish its captured incoming first")
		}
		return b.resumeData(b.pending)
	}
	if b.data == data {
		return nil
	}
	f := &currentBufferDataStore{old: b.data, incoming: data}
	b.pending = f
	return b.resumeData(f)
}
func (b *current2DBuffer) resumeData(f *currentBufferDataStore) error {
	if f.phase == 3 {
		return nil
	}
	if b.pending != f || f.executing {
		return unsupportedCurrent("buffer data assignment has no resumable frame at this call site")
	}
	f.executing = true
	err := b.finishData()
	f.executing = false
	return textureCallError("Ni2DBuffer data assignment", err, func() error { return b.resumeData(f) })
}
func (b *current2DBuffer) finishData() error {
	f := b.pending
	if f == nil {
		return nil
	}
	if f.phase == 0 {
		if f.old != nil {
			if err := f.release.call(f.old.ReleaseCurrentBufferData); err != nil {
				return err
			}
		}
		f.phase = 1
	}
	if f.phase == 1 {
		if b.life.retired {
			return unsupportedCurrent("buffer data store reached a deleted receiver")
		}
		b.data = f.incoming
		f.phase = 2
	}
	if f.phase == 2 {
		if f.incoming != nil {
			if err := f.retain.call(f.incoming.RetainCurrentBufferData); err != nil {
				return err
			}
		}
		f.phase = 3
	}
	b.pending = nil
	return nil
}
func (b *current2DBuffer) destroy() error {
	if b.life.retired {
		return nil
	}
	if b.pending != nil {
		return unsupportedCurrent("Ni2DBuffer terminal has an unfinished data assignment")
	}
	if b.life.phase == 0 {
		b.life.kind = "Ni2DBuffer"
		b.terminalData = b.data
		b.life.phase = 1
	}
	if b.life.phase == 1 {
		if b.terminalData != nil {
			if err := b.terminalCall.call(b.terminalData.ReleaseCurrentBufferData); err != nil {
				return err
			}
			b.data = nil
		}
		b.life.phase = 2
	}
	if b.life.phase == 2 {
		b.terminalData = b.data
		b.terminalCall = currentTextureCallback{}
		b.life.phase = 3
	}
	if b.life.phase == 3 {
		if b.terminalData != nil {
			if err := b.terminalCall.call(b.terminalData.ReleaseCurrentBufferData); err != nil {
				return err
			}
		}
		b.life.phase = 4
	}
	b.life.kind = "NiRefObject"
	b.life.retired = true
	return nil
}
