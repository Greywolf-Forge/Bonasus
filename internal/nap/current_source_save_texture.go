// SPDX-License-Identifier: MIT
package nap

func currentSourceTextureObjectNETExtras(t *currentSourceTexture) error {
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return err
	}
	v := &t.extras
	if !v.physical || v.legacyHeadMode || v.legacyConverting || v.retiring || v.retired || v.issue != "" {
		return unsupportedCurrent("SOURCE Texture ObjectNET needs its actual reached extra array")
	}
	return nil
}

func (s *currentSourceStream) registerSaveSourceTexture(t *currentSourceTexture) (bool, error) {
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return false, err
	}
	if err := s.registerSaveObjectNETMembers(&t.extras, &t.controller,
		func() error { return currentSourceTextureObjectNETHeader(t) },
		func() error { return currentSourceTextureObjectNETExtras(t) }); err != nil {
		return false, err
	}
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return false, err
	}
	if pixels := t.pixels; pixels != nil {
		return s.registerSaveObject(currentSourceRootReference{pixels: pixels})
	}
	return true, nil
}

func (s *currentSourceStream) saveSourceTexture(t *currentSourceTexture) error {
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return err
	}
	if err := s.saveInternedName(t.nameOwner, t.nameOwner.key != nil); err != nil {
		return err
	}
	if err := s.saveObjectNETMembers(&t.extras, &t.controller,
		func() error { return currentSourceTextureObjectNETHeader(t) },
		func() error { return currentSourceTextureObjectNETExtras(t) }); err != nil {
		return err
	}
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return err
	}
	external := byte(0)
	if t.pixels == nil {
		external = 1
	}
	if err := s.saveByte(external); err != nil {
		return err
	}
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return err
	}
	if err := s.saveRawCString(t.rawFilename); err != nil {
		return err
	}
	if err := currentSourceTextureObjectNETHeader(t); err != nil {
		return err
	}
	if err := s.saveLink(currentSourceRootReference{pixels: t.pixels}); err != nil {
		return err
	}
	for _, word := range []func() uint32{
		func() uint32 { return t.preferences.PixelLayout },
		func() uint32 { return t.preferences.MipMapFormat },
		func() uint32 { return t.preferences.AlphaFormat },
	} {
		if err := currentSourceTextureObjectNETHeader(t); err != nil {
			return err
		}
		if err := s.saveU32(word()); err != nil {
			return err
		}
	}
	for _, flag := range []func() bool{func() bool { return t.static }, func() bool { return t.direct }} {
		if err := currentSourceTextureObjectNETHeader(t); err != nil {
			return err
		}
		value := byte(0)
		if flag() {
			value = 1
		}
		if err := s.saveByte(value); err != nil {
			return err
		}
	}
	return nil
}
