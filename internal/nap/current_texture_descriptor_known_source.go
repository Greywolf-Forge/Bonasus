// SPDX-License-Identifier: MIT
package nap

func (d NIFTextureDescriptorRaw) SnapshotWithKnownSourcePixels() (NIFTextureDescriptorRaw, error) {
	if err := d.checkKnownSourceCapture(); err != nil {
		return NIFTextureDescriptorRaw{}, err
	}
	out := d
	if err := out.snapshotSourceTexture(&currentSourceTextureMemo{knownMapPixels: true}); err != nil {
		return NIFTextureDescriptorRaw{}, err
	}
	return out, nil
}

func (d NIFTextureDescriptorRaw) ObserveCurrentSourceTextureKnownPixels() (*CurrentSourceTextureKnownObservation, bool, error) {
	if err := d.checkKnownSourceCapture(); err != nil {
		return nil, false, err
	}
	if d.sourceObserved {
		if d.directObservation != nil {
			return nil, true, unsupportedCurrent("direct Map observation is not known-range SOURCE")
		}
		if d.renderedObservation != nil {
			return nil, true, unsupportedCurrent("rendered Map observation is not known-range SOURCE")
		}
		if d.knownSourceObservation != nil {
			return d.knownSourceObservation, true, d.sourcePublicationErr
		}
		if d.sourceObservation != nil {
			if d.sourcePublicationErr != nil {
				return nil, true, d.sourcePublicationErr
			}
			return nil, true, unsupportedCurrent("dense Map observation retains its dense SOURCE variant")
		}
		return nil, true, d.sourcePublicationErr
	}
	if d.currentSource == nil {
		return nil, false, nil
	}
	ref, err := d.currentSource.Borrow().SourceTexture()
	if err != nil {
		return nil, true, err
	}
	value, err := ref.ObserveKnownPixels()
	return value, true, err
}

func (d NIFTextureDescriptorRaw) checkKnownSourceCapture() error {
	m := d.currentMap
	if m == nil {
		return nil
	}
	if m.terminal || m.incomingFor != nil {
		return unsupportedCurrent("known Map capture reached a terminal or pending allocation")
	}
	if p := m.property; p != nil && (p.terminal || p.retired || p.mapReplacement != nil || p.pendingMap != nil) {
		return unsupportedCurrent("known Map capture cannot overtake an unfinished property call")
	}
	return nil
}
