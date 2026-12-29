// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"sync"
)

type SourceTextureErrorFormat [17]uint32

func SourceTextureErrorBGR565Format() SourceTextureErrorFormat {
	value := SourceTextureErrorFormat(currentLegacyPixelDescriptors[currentPixelBGR565])
	value[4] = 1
	return value
}

type CurrentSourceTextureErrorCallback func(CurrentSourceTextureReference, uint32) (*CurrentPixelData, error)

type sourceTextureErrorState struct {
	mu          sync.Mutex
	initialized bool
	closed      bool
	format      SourceTextureErrorFormat
	callback    CurrentSourceTextureErrorCallback
	gameReport  func(string)
	pixels      [10]*CurrentPixelData
}

func (p *EffectIssuer) initializeSourceTextureErrors() {
	p.textureErrors.initialized = true
	p.textureErrors.format = SourceTextureErrorFormat(currentLegacyPixelDescriptors[CurrentPixelRGBA32])
}

func (p *EffectIssuer) sourceTextureErrorsLive() error {
	if p == nil || !p.textureErrors.initialized || p.textureErrors.closed {
		return errors.New("source texture errors have no live initialized process")
	}
	return nil
}

func sourceTextureErrorFormatValue(format SourceTextureErrorFormat) (NIFPixelData, error) {
	startup := SourceTextureErrorFormat(currentLegacyPixelDescriptors[CurrentPixelRGBA32])
	if format != startup && format != SourceTextureErrorBGR565Format() {
		return NIFPixelData{}, unsupportedCurrent("error texture requires a qualified actual default pixel descriptor")
	}
	value := NIFPixelData{
		Flags: uint8(format[0]), BitsPerPixel: uint32(uint8(format[0] >> 8)),
		Format: format[1], Tiling: format[2], RendererHint: format[3], ExtraData: format[4],
		Palette: -1,
	}
	for i := range value.Channels {
		at := 5 + 3*i
		value.Channels[i] = NIFPixelChannel{Type: format[at], Convention: format[at+1],
			Bits: uint8(format[at+2]), Signed: uint8(format[at+2]>>8) != 0}
	}
	value.BytesPerPixel = value.BitsPerPixel / 8
	return value, nil
}

func (p *EffectIssuer) SourceTextureErrorFormat() (SourceTextureErrorFormat, error) {
	if p == nil {
		return SourceTextureErrorFormat{}, errors.New("source texture errors have no process")
	}
	p.textureErrors.mu.Lock()
	defer p.textureErrors.mu.Unlock()
	if err := p.sourceTextureErrorsLive(); err != nil {
		return SourceTextureErrorFormat{}, err
	}
	return p.textureErrors.format, nil
}

func (p *EffectIssuer) SetSourceTextureErrorFormat(format SourceTextureErrorFormat) error {
	if p == nil {
		return errors.New("source texture error format has no process")
	}
	if _, err := sourceTextureErrorFormatValue(format); err != nil {
		return err
	}
	p.textureErrors.mu.Lock()
	defer p.textureErrors.mu.Unlock()
	if err := p.sourceTextureErrorsLive(); err != nil {
		return err
	}
	p.textureErrors.format = format
	return p.clearSourceTextureErrors(false)
}

func (p *EffectIssuer) clearSourceTextureErrors(reverse bool) error {
	for step := 0; step < len(p.textureErrors.pixels); step++ {
		index := step
		if reverse {
			index = len(p.textureErrors.pixels) - 1 - step
		}
		pixel := p.textureErrors.pixels[index]
		if pixel != nil {
			if err := pixel.Release(); err != nil {
				return fmt.Errorf("error texture cache slot%d terminal: %w", index, err)
			}
			p.textureErrors.pixels[index] = nil
		}
	}
	return nil
}

func (p *EffectIssuer) ClearSourceTextureErrors() error {
	if p == nil {
		return errors.New("source texture error cache has no process")
	}
	p.textureErrors.mu.Lock()
	defer p.textureErrors.mu.Unlock()
	if err := p.sourceTextureErrorsLive(); err != nil {
		return err
	}
	return p.clearSourceTextureErrors(false)
}

func (p *EffectIssuer) CloseSourceTextureErrors() error {
	if p == nil {
		return errors.New("source texture error cache has no process")
	}
	p.textureErrors.mu.Lock()
	defer p.textureErrors.mu.Unlock()
	if p.textureErrors.closed {
		return nil
	}
	if err := p.sourceTextureErrorsLive(); err != nil {
		return err
	}
	if err := p.clearSourceTextureErrors(true); err != nil {
		return err
	}
	p.textureErrors.closed = true
	return nil
}

func (p *EffectIssuer) SetSourceTextureErrorCallback(callback CurrentSourceTextureErrorCallback) error {
	return p.setSourceTextureErrorHandler(callback, nil)
}

func (p *EffectIssuer) setSourceTextureErrorHandler(callback CurrentSourceTextureErrorCallback, report func(string)) error {
	if p == nil {
		return errors.New("source texture error callback has no process")
	}
	p.textureErrors.mu.Lock()
	defer p.textureErrors.mu.Unlock()
	if err := p.sourceTextureErrorsLive(); err != nil {
		return err
	}
	p.textureErrors.callback, p.textureErrors.gameReport = callback, report
	return nil
}

func (p *EffectIssuer) InitializeGameSourceTextureErrors(report func(string)) error {
	if report == nil {
		return errors.New("game texture error callback lacks its diagnostic receiver")
	}
	return p.setSourceTextureErrorHandler(func(source CurrentSourceTextureReference, code uint32) (*CurrentPixelData, error) {
		live, err := source.live()
		if err != nil {
			return nil, err
		}

		reference := p.sourceFileReference(live.deferredReference)
		return p.gameTextureErrorPixels(report, live.filename, reference, code)
	}, report)
}

func (p *EffectIssuer) gameTextureErrorPixels(report func(string), filename, reference string, code uint32) (*CurrentPixelData, error) {
	message := fmt.Sprintf("Texture %s failed to load", filename)
	if reference != "" {
		message += fmt.Sprintf(" (reference %q)", reference)
	}
	report(message)
	return p.defaultTextureErrorPixels(code)
}

func (p *EffectIssuer) MissingModelTexturePixels(stream, filename string) (*CurrentPixelData, error) {
	if _, err := TextureReferences(stream, filename); err != nil {
		return nil, err
	}
	return p.missingFilePixels(stream, filename)
}

func (p *EffectIssuer) MissingBitmapPixels(filename string) (*CurrentPixelData, error) {
	if filename == "" {
		return nil, errors.New("empty bitmap filename")
	}
	return p.missingFilePixels("", filename)
}

func (p *EffectIssuer) missingFilePixels(stream, filename string) (*CurrentPixelData, error) {
	if p == nil {
		return nil, errors.New("texture failure has no renderer process")
	}
	p.textureErrors.mu.Lock()
	report, err := p.textureErrors.gameReport, p.sourceTextureErrorsLive()
	p.textureErrors.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if report == nil {
		return nil, unsupportedCurrent("texture failure requires the installed game error handler")
	}
	return p.gameTextureErrorPixels(report, filename, stream, 0x80000005)
}

func (p *EffectIssuer) DefaultSourceTextureErrorPixels(_ CurrentSourceTextureReference, code uint32) (*CurrentPixelData, error) {
	return p.defaultTextureErrorPixels(code)
}

func (p *EffectIssuer) defaultTextureErrorPixels(code uint32) (*CurrentPixelData, error) {
	if p == nil {
		return nil, errors.New("source texture error pixels have no process")
	}
	p.textureErrors.mu.Lock()
	defer p.textureErrors.mu.Unlock()
	if err := p.sourceTextureErrorsLive(); err != nil {
		return nil, err
	}
	if code&0x80000000 == 0 {
		return nil, nil
	}
	index := code & 0x7fffffff
	if index >= uint32(len(p.textureErrors.pixels)) {
		return nil, unsupportedCurrent("texture error code%08x is outside the physical process cache", code)
	}
	if value := p.textureErrors.pixels[index]; value != nil {
		if err := value.valid(); err != nil {
			return nil, err
		}
		return value, nil
	}
	if index != 5 {
		return nil, unsupportedCurrent("texture error code%08x has no qualified generator", code)
	}
	value, err := sourceTextureErrorFormatValue(p.textureErrors.format)
	if err != nil {
		return nil, err
	}

	value.Faces, value.BytesPerFace = 1, 32*32*value.BytesPerPixel
	value.MipMaps = []NIFMipMap{{Width: 32, Height: 32}}
	value.Pixels = make([]byte, value.BytesPerFace)
	if value.BytesPerPixel == 2 {
		for at := 0; at < len(value.Pixels); at += 2 {
			value.Pixels[at], value.Pixels[at+1] = 0x1f, 0xf8
		}
	} else {
		for at := 0; at < len(value.Pixels); at += 4 {
			copy(value.Pixels[at:at+4], []byte{255, 0, 255, 255})
		}
	}
	pixel, err := NewCurrentPixelData(value)
	if err != nil {
		return nil, err
	}

	p.textureErrors.pixels[index] = pixel
	return pixel, nil
}

func (r CurrentSourceTextureReference) RendererErrorPixelData(code uint32) (*CurrentPixelData, error) {
	live, err := r.live()
	if err != nil {
		return nil, err
	}
	if code&0x80000000 == 0 {
		return nil, nil
	}
	p := live.processIssuer
	if p == nil {
		return nil, errors.New("source texture error dispatch lost its actual process")
	}
	p.textureErrors.mu.Lock()
	if err := p.sourceTextureErrorsLive(); err != nil {
		p.textureErrors.mu.Unlock()
		return nil, err
	}
	if p.textureErrors.callback == nil {
		p.textureErrors.callback = p.DefaultSourceTextureErrorPixels
	}
	callback := p.textureErrors.callback
	p.textureErrors.mu.Unlock()
	return callback(r, code)
}

func (r CurrentSourceTextureReference) SourceTexturePolicyOwner() (*EffectIssuer, error) {
	live, err := r.live()
	if err != nil {
		return nil, err
	}
	if live.processIssuer == nil {
		return nil, errors.New("source texture policy lost its actual process")
	}
	return live.processIssuer, nil
}
