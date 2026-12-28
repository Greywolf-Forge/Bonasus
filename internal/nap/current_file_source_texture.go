// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"strings"
)

func (a *CurrentAssets) AcquireFileSourceTexture(filename string, preferences *SourceTexturePreferences, flags uint32) (CurrentSourceTextureReference, error) {
	if a == nil || a.catalog == nil || a.issuer == nil || a.clock == nil {
		return CurrentSourceTextureReference{}, errors.New("uninitialized CURRENT asset owner")
	}
	filename = shaderCString(filename)
	texture, err := a.sourcePalette.lookup(filename)
	if err != nil {
		return CurrentSourceTextureReference{}, err
	}
	if texture != nil {
		ref := CurrentSourceTextureReference{source: texture}

		if flags&1 != 0 {
			for _, slot := range a.retainedSourceTextures {
				if slot.Borrow() == ref {
					return ref, nil
				}
			}
			a.retainFileSourceTexture(ref)
		}
		return ref, nil
	}
	prefs, err := sourceTexturePreferences(filename, preferences)
	if err != nil {
		return CurrentSourceTextureReference{}, err
	}

	t := a.issuer.constructCurrentSourceTexture(a)
	t.preferences = prefs
	ref := CurrentSourceTextureReference{source: t}
	if err := t.storeConstructedFilename(filename); err != nil {
		return ref, err
	}
	backend, err := a.sourceTextureBackend()
	if err != nil {
		return ref, err
	}
	key, err := backend.SourceTexturePaletteKey(filename)
	if err != nil {
		return ref, err
	}
	t.paletteKey, t.paletteKeySet = strings.Clone(shaderCString(key)), true
	backend, err = a.sourceTextureBackend()
	if err != nil {
		return ref, err
	}
	preload, err := backend.SourceTexturePreloadEnabled()
	if err != nil {
		return ref, err
	}
	if preload {
		accepted, err := ref.Preload()
		if err != nil {
			return ref, err
		}
		if !accepted {
			if err := t.destroy(); err != nil {
				return ref, err
			}
			return CurrentSourceTextureReference{}, nil
		}
	}

	if err := a.issuer.insertCurrentSourceTexture(t.paletteKey, t); err != nil {
		return ref, err
	}

	if flags == 1 {
		a.retainFileSourceTexture(ref)
	}
	return ref, nil
}

func (a *CurrentAssets) retainFileSourceTexture(ref CurrentSourceTextureReference) {
	slot := new(CurrentSourceTextureSlot)
	_ = slot.Set(ref)
	a.retainedSourceTextures = append(a.retainedSourceTextures, slot)
}
