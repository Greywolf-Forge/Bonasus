// SPDX-License-Identifier: MIT
package nap

type CurrentSourceTextureResident interface {
	SourceTextureReady() bool
	ReleaseSourceTexture() error
}

type CurrentSourceTextureReleaseTransport interface {
	ReleaseSourceTexture(CurrentSourceTextureResident) error
}

type CurrentSourceTextureRenderer interface {
	CreateSourceTexture(CurrentSourceTextureReference) (CurrentSourceTextureResident, bool, error)
}

type CurrentSourceTextureUpdater interface {
	UpdateSourceTexture(CurrentSourceTextureReference) (CurrentSourceTextureResident, bool, error)
}

type CurrentSourceTextureBackend interface {
	SourceTexturePreloadEnabled() (bool, error)
	SourceTextureRenderer() (CurrentSourceTextureRenderer, error)
	SourceTextureDropPixelsEnabled() (bool, error)
	SourceTexturePaletteKey(filename string) (string, error)
}

func (a *CurrentAssets) sourceTextureBackend() (CurrentSourceTextureBackend, error) {
	if a == nil || a.geometry == nil {
		return nil, unsupportedCurrent("source texture requires its current renderer transport")
	}
	backend, ok := a.geometry.(CurrentSourceTextureBackend)
	if !ok {
		return nil, unsupportedCurrent("source texture transport lacks the reached policy receiver")
	}
	return backend, nil
}
