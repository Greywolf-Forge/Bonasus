// SPDX-License-Identifier: MIT
package nap

func (r CurrentParticleDataReference) ConsistencyWord() (uint16, error) {
	p := r.object
	if p == nil {
		return 0, unsupportedCurrent("ParticleData WORD32 has no physical allocation")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	return p.consistency, nil
}

func (r CurrentParticleDataReference) MaskConsistency(keep, set uint16) error {
	p := r.object
	if p == nil || p.terminal || p.retired {
		return unsupportedCurrent("ParticleData WORD32 write requires its live allocation")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if p.rendererClosed {
		return unsupportedCurrent("ParticleData WORD32 write passed renderer retirement")
	}
	p.consistency = (p.consistency & keep) | set
	return nil
}
