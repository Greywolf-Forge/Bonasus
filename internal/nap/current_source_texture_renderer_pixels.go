// SPDX-License-Identifier: MIT
package nap

func (r CurrentSourceTextureReference) AcquireRendererPixelData() (*CurrentPixelData, error) {
	t, err := r.live()
	if err != nil {
		return nil, err
	}
	if t.pixels != nil {
		if err := t.pixels.Retain(); err != nil {
			return nil, err
		}
		return t.pixels, nil
	}
	if !t.filenameSet {
		return nil, nil
	}
	if !t.paletteKeySet {
		return nil, unsupportedCurrent("renderer texture requires a palette key")
	}

	return t.owner.loadSourceTexturePixels(t.paletteKey, t.deferredReference)
}
