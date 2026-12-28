// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentHostControllerInitialization struct {
	emitterCachedFloatNull bool
}

func (p *EffectIssuer) EnableHostEmitterCacheNullInitialization() error {
	if p == nil {
		return errors.New("host controller initialization has no process owner")
	}
	p.profileMu.Lock()
	p.hostControllerInitialization.emitterCachedFloatNull = true
	p.profileMu.Unlock()
	return nil
}

func (p *EffectIssuer) hostControllerInitializationValue() currentHostControllerInitialization {
	if p == nil {
		return currentHostControllerInitialization{}
	}
	p.profileMu.RLock()
	value := p.hostControllerInitialization
	p.profileMu.RUnlock()
	return value
}

func (p currentHostControllerInitialization) applyFresh(c *currentTimeController) {
	if !p.emitterCachedFloatNull || c.life.kind != "NiPSysEmitterCtlr" {
		return
	}
	c.particle.selectedFloat = currentKFInputIdentity{}
	c.particle.selectedKnown = true
}
