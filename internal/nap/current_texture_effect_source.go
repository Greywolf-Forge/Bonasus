// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) SetTextureEffectSourceTexture(object int, ref CurrentSourceTextureReference) error {
	t, err := s.liveTextureEffectSource(object)
	if err != nil {
		return err
	}
	if !t.sourceTextureObserved {
		return unsupportedCurrent("texture effect requires its actual authored source owner before replacing +13C")
	}
	return t.sourceTexture.Set(ref)
}

func (s *CurrentTree) TextureEffectSourceTexture(object int) (CurrentSourceTextureReference, error) {
	t, err := s.liveTextureEffectSource(object)
	if err != nil {
		return CurrentSourceTextureReference{}, err
	}
	if !t.sourceTextureObserved {
		return CurrentSourceTextureReference{}, unsupportedCurrent("texture effect source owner is authored but unbound")
	}
	ref := t.sourceTexture.Borrow()
	if !ref.IsNull() {
		if _, err := ref.live(); err != nil {
			return CurrentSourceTextureReference{}, err
		}
	}
	return ref, nil
}

func (s *CurrentTree) liveTextureEffectSource(object int) (*currentTextureEffect, error) {
	t, err := s.textureEffectPayload(object)
	if err != nil {
		return nil, err
	}
	if s.nodes[object].effectSnapshot || t.sourceTextureObservation != nil {
		return nil, unsupportedCurrent("texture effect observation is not a live +13C owner")
	}
	return t, nil
}

func (t *currentTextureEffect) observeSourceTexture(memo *currentSourceTextureMemo) (*CurrentSourceTextureObservation, error) {
	if !t.sourceTextureObserved {
		return nil, nil
	}
	if t.sourceTextureObservation != nil {
		return memo.capture(t.sourceTextureObservation), nil
	}
	return memo.observe(t.sourceTexture.Borrow())
}

func (t *currentTextureEffect) observeState(node *plotCurrentAV, memo *currentSourceTextureMemo) (CurrentTextureEffectState, error) {
	texture, err := t.observeSourceTexture(memo)
	if err != nil {
		return CurrentTextureEffectState{}, err
	}
	return CurrentTextureEffectState{
		Value: t.sourceValue(node.effectEnabled), TextureRecord: t.textureRecord,
		State: node.effectState, Revision: t.revision,
		DerivedProjection: t.derivedProjection, DerivedTranslation: t.derivedTranslation,
		DerivedPlaneNormal: t.derivedPlaneNormal, DerivedPlaneConstant: t.derivedPlaneConstant,
		DerivedObserved: t.derivedObserved, RevisionObserved: t.revisionObserved,
		SourceTexture: texture, SourceTextureObserved: t.sourceTextureObserved,
	}, nil
}

func (t *currentTextureEffect) snapshot(memo *currentSourceTextureMemo) (*currentTextureEffect, error) {
	texture, err := t.observeSourceTexture(memo)
	if err != nil {
		return nil, err
	}
	copy := *t

	copy.sourceTexture = CurrentSourceTextureSlot{}
	copy.sourceTextureObservation = texture
	return &copy, nil
}
