// SPDX-License-Identifier: MIT
package nap

func (p *EffectIssuer) constructCurrentSourceTexture(owner *CurrentAssets) *currentSourceTexture {
	t := &currentSourceTexture{owner: owner, static: true,
		preferences: SourceTexturePreferences{PixelLayout: 6, AlphaFormat: 3, MipMapFormat: 2}}
	t.nameOwner = currentNameOwner{manager: p.currentNames()}
	t.extras.physical = true
	p.registerCurrentSourceTexture(t)
	return t
}

func (p *EffectIssuer) registerCurrentSourceTexture(t *currentSourceTexture) {
	p.registerCurrentTexture(CurrentTextureReference{source: t})
}

func (t *currentSourceTexture) unregisterProcess() {
	(CurrentTextureReference{source: t}).unregisterProcess()
}
