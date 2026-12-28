// SPDX-License-Identifier: MIT
package nap

func (r CurrentParticleDataReference) Maximum() (uint16, error) {
	p := r.object
	if p == nil {
		return 0, unsupportedCurrent("ParticleData Max has no physical allocation")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	return p.maximum, nil
}

func (r CurrentParticleDataReference) storeMaximum(value uint16) error {
	p := r.object
	if p == nil || p.terminal || p.retired {
		return unsupportedCurrent("ParticleData Max write requires its live allocation")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if p.rendererClosed {
		return unsupportedCurrent("ParticleData Max write passed renderer retirement")
	}
	p.maximum = value
	return nil
}

func (r CurrentParticleDataReference) CopyNativeMaximum(source CurrentParticleDataReference) error {
	s := source.object
	if s == nil || s.terminal || s.retired {
		return unsupportedCurrent("native Max copy requires its live physical source")
	}
	s.rendererMu.Lock()
	value := s.maximum
	s.rendererMu.Unlock()
	p := r.object
	if p == nil || p == s || p.terminal || p.retired || p.members != nil || p.references != 0 {
		return unsupportedCurrent("native Max copy requires its unbound fresh destination")
	}

	return r.storeMaximum(value)
}
