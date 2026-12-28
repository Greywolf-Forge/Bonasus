// SPDX-License-Identifier: MIT
package nap

type currentSourceTextureFilenameLocation struct{ texture *currentSourceTexture }

func (l currentSourceTextureFilenameLocation) read() (*currentRawCString, error) {
	if _, err := (CurrentSourceTextureReference{source: l.texture}).live(); err != nil {
		return nil, err
	}
	return l.texture.rawFilename, nil
}
func (l currentSourceTextureFilenameLocation) write(value *currentRawCString) error {
	if _, err := (CurrentSourceTextureReference{source: l.texture}).live(); err != nil {
		return err
	}
	l.texture.rawFilename = value
	return nil
}

func (t *currentSourceTexture) observeFilename(pending bool) {
	p := t.rawFilename
	value := ""
	if p != nil && !p.freed {
		value = shaderCString(string(p.known))
	}
	t.filename, t.filenameSet, t.filenamePending = value, p != nil, pending
}

func (t *currentSourceTexture) storeConstructedFilename(value string) error {
	value = shaderCString(value)
	if uint64(len(value)) >= uint64(1)<<32-1 {
		return unsupportedCurrent("SOURCE texture filename allocation exceeds its DWORD span")
	}
	p := newCurrentRawCString(uint32(len(value)) + 1)
	if err := (currentSourceTextureFilenameLocation{texture: t}).write(p); err != nil {
		return err
	}
	t.observeFilename(true)
	if err := p.writePrefix([]byte(value)); err != nil {
		return err
	}
	if err := p.storeNUL(uint32(len(value))); err != nil {
		return err
	}
	t.observeFilename(false)
	return nil
}
