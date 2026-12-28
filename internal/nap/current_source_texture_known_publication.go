// SPDX-License-Identifier: MIT
package nap

func (r CurrentSourceTextureReference) SynchronizeCurrentKnownSourceTexturePublication() (bool, error) {
	t, err := r.live()
	if err != nil {
		return false, err
	}
	if t.owner == nil || t.owner.geometry == nil {
		return false, unsupportedCurrent("known SOURCE publication has no current renderer transport")
	}
	receiver, ok := t.owner.geometry.(interface {
		PrepareCurrentDrawKnownSourceTexture(CurrentSourceTextureReference) (bool, error)
	})
	if !ok {
		return false, unsupportedCurrent("known SOURCE publication lacks ordered live DRAW preparation")
	}

	return receiver.PrepareCurrentDrawKnownSourceTexture(r)
}

func (d *NIFTextureDescriptorRaw) PrepareCurrentKnownSourceTexturePublication() error {
	if d == nil || !d.Enabled || d.currentMap == nil || d.sourceObserved || d.currentSource == nil {
		return unsupportedCurrent("known SOURCE preparation requires a live physical Map")
	}
	if err := d.checkKnownSourceCapture(); err != nil {
		return err
	}
	texture := d.currentSource.Borrow()
	if texture.IsNull() {
		d.sourcePublicationErr = nil
		return nil
	}
	source, err := texture.SourceTexture()
	if err != nil {
		return err
	}
	accepted, err := source.SynchronizeCurrentKnownSourceTexturePublication()
	if err == nil && !accepted {
		err = unsupportedCurrent("known SOURCE publication update was not accepted")
	}
	d.sourcePublicationErr = err
	return err
}
