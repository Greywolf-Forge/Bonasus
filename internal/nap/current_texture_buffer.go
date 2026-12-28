// SPDX-License-Identifier: MIT
package nap

import (
	"bonasusx5/internal/pc24"
	"errors"
)

type CurrentTextureBuffer struct {
	width, height, powWidth, powHeight uint32
	source                             CurrentSourceTextureSlot
	pixels                             *CurrentPixelData
	initialized, retiring, retired     bool
	initCall                           *currentTextureBufferInitCall
	mapCall                            *currentTextureBufferMapCall
}
type currentTextureBufferInitCall struct {
	incoming    *CurrentPixelData
	constructed bool
	cause       error
}
type currentTextureBufferMapCall struct {
	uv, clamp, filter                                   uint32
	factory                                             CurrentSourceTextureReference
	returned, rejected, sourceStored, transformPrepared bool
	transform                                           *NIFTextureTransformRaw
	cause                                               error
}

func NewCurrentTextureBuffer(width, height uint32) (*CurrentTextureBuffer, error) {
	b := &CurrentTextureBuffer{width: 0, height: 0, powWidth: 0, powHeight: 0,
		source: CurrentSourceTextureSlot{}, pixels: nil, initialized: true}
	return b, b.InitSize(width, height)
}
func (b *CurrentTextureBuffer) live() error {
	if b == nil || !b.initialized || b.retiring || b.retired {
		return errors.New("texture buffer has no live constructed receiver")
	}
	return nil
}
func (b *CurrentTextureBuffer) idle() error {
	if err := b.live(); err != nil {
		return err
	}
	if b.initCall != nil || b.mapCall != nil {
		return unsupportedCurrent("texture buffer must preserve its unfinished call")
	}
	return nil
}
func textureBufferPowerOfTwo(value uint32) uint32 {
	value--
	value |= value >> 1
	value |= value >> 2
	value |= value >> 4
	value |= value >> 8
	value |= value >> 16
	return value + 1
}

func (b *CurrentTextureBuffer) InitSize(width, height uint32) error {
	if err := b.idle(); err != nil {
		return err
	}
	call := &currentTextureBufferInitCall{}
	b.initCall = call
	b.width = width
	pw := textureBufferPowerOfTwo(width)
	b.height = height
	b.powWidth = pw
	b.powHeight = textureBufferPowerOfTwo(height)
	p, err := constructCurrentRGBAPixelData(b.powWidth, b.powHeight)
	call.incoming, call.cause = p, err
	if err != nil {
		return err
	}
	call.constructed = true
	return b.FinishInitSize()
}

func (b *CurrentTextureBuffer) FinishInitSize() error {
	if err := b.live(); err != nil {
		return err
	}
	call := b.initCall
	if call == nil {
		return nil
	}
	if !call.constructed {
		return errors.Join(unsupportedCurrent("texture buffer Pixel constructor has no observed return"), call.cause)
	}
	if b.pixels != call.incoming {
		if b.pixels != nil {
			if err := b.pixels.Release(); err != nil {
				return err
			}
		}
		b.pixels = call.incoming
		if b.pixels != nil {
			b.pixels.references++
		}
	}
	b.initCall = nil
	return nil
}

func (b *CurrentTextureBuffer) Dimensions() (width, height, powWidth, powHeight uint32, err error) {
	if err = b.live(); err != nil {
		return
	}
	return b.width, b.height, b.powWidth, b.powHeight, nil
}

func (b *CurrentTextureBuffer) PixelData() (*CurrentPixelData, error) {
	if err := b.live(); err != nil {
		return nil, err
	}
	if err := b.pixels.valid(); err != nil {
		return nil, err
	}
	return b.pixels, nil
}

func (b *CurrentTextureBuffer) NewMap(assets *CurrentAssets, uv, clamp, filter uint32) (NIFTextureDescriptorRaw, error) {
	if err := b.idle(); err != nil {
		return NIFTextureDescriptorRaw{}, err
	}
	call := &currentTextureBufferMapCall{uv: uv, clamp: clamp, filter: filter, returned: true, sourceStored: true}
	b.mapCall = call
	if b.source.Borrow().IsNull() {
		if err := b.pixels.valid(); err != nil {
			call.returned = false
			call.cause = err
			return NIFTextureDescriptorRaw{}, err
		}
		b.pixels.sourceRevision++
		if b.source.Borrow().IsNull() {
			call.returned, call.sourceStored = false, false
			ref, err := assets.NewAnonymousSourceTexture(b.pixels, SourceTexturePreferences{6, 3, 2})
			call.factory, call.cause = ref, err
			if err != nil {

				call.rejected = ref.source != nil && ref.source.retired && ref.source.references == 0
				return NIFTextureDescriptorRaw{}, err
			}
			call.returned = true
		}
	}
	return b.FinishMap()
}

func (b *CurrentTextureBuffer) FinishMap() (NIFTextureDescriptorRaw, error) {
	if err := b.live(); err != nil {
		return NIFTextureDescriptorRaw{}, err
	}
	call := b.mapCall
	if call == nil {
		return NIFTextureDescriptorRaw{}, errors.New("texture buffer has no pending Map call")
	}
	if !call.returned {
		if !call.rejected {
			return NIFTextureDescriptorRaw{}, errors.Join(unsupportedCurrent("texture buffer factory has no observed return"), call.cause)
		}
		if err := call.factory.FinishRelease(); err != nil {
			return NIFTextureDescriptorRaw{}, err
		}
		call.factory = CurrentSourceTextureReference{}
		call.returned = true
	}
	if !call.sourceStored {
		if err := b.source.Set(call.factory); err != nil {
			return NIFTextureDescriptorRaw{}, err
		}
		call.sourceStored = true
	}
	if !call.transformPrepared {
		if b.width != b.powWidth || b.height != b.powHeight {
			fresh := b.newTransform()
			call.transform = &fresh
		}
		call.transformPrepared = true
	}

	result, err := NewCurrentTextureMap(b.source.Borrow(), call.uv, call.clamp, call.filter, call.transform)
	if err != nil {
		return NIFTextureDescriptorRaw{}, err
	}
	b.mapCall = nil
	return result, nil
}

func (b *CurrentTextureBuffer) newTransform() NIFTextureTransformRaw {
	fresh := newDefaultCurrentTextureTransform()
	if b.width != b.powWidth || b.height != b.powWidth {
		fresh.setCurrentTextureScale(NIFVec2{
			X: pc24.DivUint32(b.width, b.powWidth),
			Y: pc24.DivUint32(b.height, b.powHeight),
		})
	}
	return fresh
}

func (b *CurrentTextureBuffer) Retire() error {
	if b == nil || !b.initialized {
		return errors.New("texture buffer has no constructed receiver")
	}
	if b.retired {
		return nil
	}
	if b.initCall != nil || b.mapCall != nil {
		return unsupportedCurrent("texture buffer cleanup cannot overtake its unfinished call")
	}
	b.retiring = true
	if err := b.source.Clear(); err != nil {
		return err
	}
	if b.pixels != nil {
		if err := b.pixels.Release(); err != nil {
			return err
		}
		b.pixels = nil
	}
	b.powHeight = 0
	b.height = 0
	b.powWidth = 0
	b.width = 0
	b.retired = true
	return nil
}
