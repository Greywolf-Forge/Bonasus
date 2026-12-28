// SPDX-License-Identifier: MIT
package nap

import "errors"

func (d *NIFTextureDescriptorRaw) SetCurrentSourceTexture(ref CurrentSourceTextureReference) error {
	if !ref.IsNull() {
		if _, err := ref.live(); err != nil {
			return err
		}
	}
	return d.SetCurrentTexture(ref.Texture())
}
func (d *NIFTextureDescriptorRaw) SetCurrentTexture(ref CurrentTextureReference) error {
	if d == nil {
		return errors.New("texture assignment has no Map receiver")
	}
	if d.currentMap != nil && d.currentMap.terminal {
		return unsupportedCurrent("CURRENT Map assignment reached a terminal allocation")
	}
	if d.sourceObserved {
		return unsupportedCurrent("immutable Map observation cannot become a live texture owner")
	}
	if d.currentSource == nil {
		d.currentSource = new(CurrentTextureSlot)
	}
	return d.currentSource.set(ref, func() {
		d.unitSource = nil
		d.sourcePublicationErr = nil
		d.markDeferredFile()
	})
}
func (d NIFTextureDescriptorRaw) CurrentTexture() (CurrentTextureReference, error) {
	if d.currentMap != nil && d.currentMap.terminal {
		return CurrentTextureReference{}, unsupportedCurrent("CURRENT Map is retiring")
	}
	if d.sourceObserved {
		return CurrentTextureReference{}, unsupportedCurrent("immutable Map observation cannot export a live texture")
	}
	if d.currentSource == nil {
		return CurrentTextureReference{}, unsupportedCurrent("Map texture has not reached its actual constructor/Link")
	}
	ref := d.currentSource.Borrow()
	if err := ref.live(); err != nil {
		return CurrentTextureReference{}, err
	}
	return ref, nil
}
func (d NIFTextureDescriptorRaw) CurrentSourceTexture() (CurrentSourceTextureReference, error) {
	ref, err := d.CurrentTexture()
	if err != nil {
		return CurrentSourceTextureReference{}, err
	}
	return ref.SourceTexture()
}

func (d *NIFTextureDescriptorRaw) ObserveCurrentSourceTexture() (*CurrentSourceTextureObservation, bool, error) {
	if d.currentMap != nil && d.currentMap.terminal {
		return nil, false, unsupportedCurrent("CURRENT Map is retiring")
	}
	if d.sourceObserved {
		if d.directObservation != nil {
			return nil, true, unsupportedCurrent("direct Map observation is not SOURCE")
		}
		if d.renderedObservation != nil {
			return nil, true, unsupportedCurrent("rendered Map observation is not SOURCE")
		}
		if d.knownSourceObservation != nil {
			if d.sourcePublicationErr != nil {
				return nil, true, d.sourcePublicationErr
			}
			return nil, true, unsupportedCurrent("known-range Map observation is not dense SOURCE")
		}
		return d.sourceObservation, true, d.sourcePublicationErr
	}
	if d.currentSource == nil {
		return nil, false, nil
	}
	ref, err := d.currentSource.Borrow().SourceTexture()
	if err != nil {
		return nil, true, err
	}
	value, err := ref.Observe()
	return value, true, err
}
func (d *NIFTextureDescriptorRaw) releaseCurrentSourceTexture() error {
	if d == nil || d.currentSource == nil {
		return nil
	}
	return d.currentSource.set(CurrentTextureReference{}, func() {
		d.currentSource = nil
		if d.currentMap != nil {
			d.currentMap.sourceCleared = true
		}
	})
}
func (d *NIFTextureDescriptorRaw) cloneNativeSourceTexture() error {
	if d.currentMap != nil {
		if d.currentMap.terminal || d.currentMap.incomingFor != nil {
			return unsupportedCurrent("native Map copy reached a terminal or uninstalled pending allocation")
		}
		copy := *d.currentMap
		copy.property, copy.propertySlot, copy.shaderSlot = nil, 0, false
		copy.incomingFor = nil
		copy.transformStorePending = true
		d.currentMap = &copy
	}
	if d.sourceObserved {
		return unsupportedCurrent("native Map copy requires a live texture, not a publication")
	}
	if d.currentSource == nil {
		return nil
	}

	ref := d.currentSource.Borrow()
	d.currentSource = new(CurrentTextureSlot)
	return d.currentSource.Set(ref)
}

func (d *NIFTextureDescriptorRaw) forgetReleasedSource() {
	if d.currentMap != nil && d.currentMap.sourceReleased {
		d.currentSource = nil
	}
}
func (d *NIFTextureDescriptorRaw) snapshotSourceTexture(memo *currentSourceTextureMemo) error {
	if d == nil {
		return nil
	}
	if err := d.checkCurrentTextureTransformPointer(); err != nil {
		return err
	}
	if memo.knownMapPixels {
		if err := d.checkKnownSourceCapture(); err != nil {
			return err
		}
	}
	if d.currentMap != nil {
		d.mapFlags, d.mapFlagsKnown, d.mapFlagsObserved = d.currentMap.flags, d.currentMap.flagsKnown, true
	}
	d.currentMap = nil
	d.Transform = d.Transform.snapshotCurrentTextureTransform()
	if d.sourceObserved {
		if d.knownSourceObservation != nil {
			d.knownSourceObservation = memo.captureKnownSource(d.knownSourceObservation)
		} else if d.renderedObservation == nil && d.directObservation == nil {
			d.sourceObservation = memo.capture(d.sourceObservation)
		}
		return nil
	}
	if d.currentSource == nil {
		return nil
	}
	ref := d.currentSource.Borrow()
	if ref.direct != nil {
		value, err := memo.observeDirect3D(CurrentDirect3DTextureReference{value: ref.direct})
		if err != nil {
			return err
		}
		d.currentSource = nil
		d.sourceObservation, d.knownSourceObservation, d.renderedObservation = nil, nil, nil
		d.directObservation, d.sourceObserved = value, true
		return nil
	}
	if ref.rendered != nil {
		value, err := memo.observeRendered(CurrentRenderedTextureReference{value: ref.rendered})
		if err != nil {
			return err
		}
		d.currentSource = nil
		d.sourceObservation, d.knownSourceObservation, d.directObservation = nil, nil, nil
		d.renderedObservation, d.sourceObserved = value, true
		return nil
	}
	source, err := ref.SourceTexture()
	if err != nil {
		return err
	}
	if memo.knownMapPixels {
		value, err := memo.observeKnownSource(source)
		if err != nil {
			return err
		}
		d.currentSource = nil
		d.sourceObservation, d.renderedObservation, d.directObservation = nil, nil, nil
		d.knownSourceObservation, d.sourceObserved = value, true
		return nil
	}
	value, err := memo.observe(source)
	if err != nil {
		return err
	}
	d.currentSource = nil
	d.renderedObservation, d.knownSourceObservation, d.directObservation = nil, nil, nil
	d.sourceObservation, d.sourceObserved = value, true
	return nil
}
func snapshotTexturePropertySources(p *NIFTexturingPropertyRaw, memo *currentSourceTextureMemo) error {
	if p == nil {
		return nil
	}
	p.current = nil
	for i := range p.Textures {
		if err := p.Textures[i].snapshotSourceTexture(memo); err != nil {
			return err
		}
	}
	return snapshotShaderTextureSources(p, memo)
}

func snapshotShaderTextureSources(p *NIFTexturingPropertyRaw, memo *currentSourceTextureMemo) error {
	for i := range p.ShaderTextures {
		if err := p.ShaderTextures[i].Texture.snapshotSourceTexture(memo); err != nil {
			return err
		}
	}
	return nil
}
func releaseTexturePropertySources(p *NIFTexturingPropertyRaw) error {
	if p == nil {
		return nil
	}
	for i := range p.Textures {
		if err := p.Textures[i].releaseCurrentSourceTexture(); err != nil {
			return err
		}
	}
	for i := range p.ShaderTextures {
		if err := p.ShaderTextures[i].Texture.releaseCurrentSourceTexture(); err != nil {
			return err
		}
	}
	return nil
}

func (s *CurrentTree) snapshotCurrentPropertySources(memo *currentSourceTextureMemo) error {
	seen := make(map[*NIFTexturingPropertyRaw]bool)
	capture := func(p *NIFTexturingPropertyRaw) error {
		if p == nil || seen[p] {
			return nil
		}
		seen[p] = true
		return snapshotTexturePropertySources(p, memo)
	}
	for _, origin := range s.imports {
		if origin.controls != nil {
			for _, p := range origin.controls.Pose.textures {
				if err := capture(p); err != nil {
					return err
				}
			}
		}
	}
	for _, node := range s.nodes {
		if node == nil || node.unitProperties == nil {
			continue
		}
		for _, ref := range node.unitProperties.local {
			if ref.generated != nil {
				if err := capture(ref.generated.texturing); err != nil {
					return err
				}
			}
		}
		for slot := range unitPropertyCount {
			ref := node.unitProperties.reached(slot)
			if ref.generated != nil {
				if err := capture(ref.generated.texturing); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
