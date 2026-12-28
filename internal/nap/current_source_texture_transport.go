// SPDX-License-Identifier: MIT
package nap

func (a *CurrentAssets) PrepareCurrentSourceTexture(source CurrentSourceTextureReference) (bool, error) {
	if a == nil || a.geometry == nil {
		return false, unsupportedCurrent("source texture preparation has no current renderer transport")
	}
	receiver, ok := a.geometry.(interface {
		PrepareCurrentSourceTexture(CurrentSourceTextureReference) (bool, error)
	})
	if !ok {
		return false, unsupportedCurrent("source texture transport lacks live Create/Update preparation")
	}
	return receiver.PrepareCurrentSourceTexture(source)
}
