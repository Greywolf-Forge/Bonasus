// SPDX-License-Identifier: MIT
package nap

import "errors"

var ErrCurrentParticleDrawRetired = errors.New("CURRENT Particle draw passed its renderer retirement")

type CurrentParticleDataDrawBorrow struct{ object *currentParticleDataLifetime }

func (r CurrentParticleDataReference) DrawBorrow() (CurrentParticleDataDrawBorrow, error) {
	p := r.object
	if p == nil || p.terminal || p.retired || p.members == nil {
		return CurrentParticleDataDrawBorrow{}, unsupportedCurrent("Particle draw requires its live bound physical Data")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if p.rendererClosed {
		return CurrentParticleDataDrawBorrow{}, ErrCurrentParticleDrawRetired
	}
	return CurrentParticleDataDrawBorrow{p}, nil
}

func (r CurrentParticleDataDrawBorrow) IsNull() bool { return r.object == nil }

func (r CurrentParticleDataDrawBorrow) RendererData() (GeometryResident, error) {
	p := r.object
	if p == nil {
		return nil, unsupportedCurrent("Particle draw has no physical Data allocation")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if p.rendererClosed {
		return nil, ErrCurrentParticleDrawRetired
	}
	return p.rendererData, nil
}

func (r CurrentParticleDataDrawBorrow) AttachRendererData(resident GeometryResident) error {
	p := r.object
	if p == nil || resident == nil {
		return unsupportedCurrent("Particle renderer attach requires its actual Data and descriptor")
	}
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if p.rendererClosed {
		return ErrCurrentParticleDrawRetired
	}
	if p.rendererData != nil {
		return unsupportedCurrent("Particle renderer attach requires its cold +3C slot")
	}
	p.rendererData = resident
	return nil
}

func (r CurrentParticleDataReference) RendererDataForRetirement() (GeometryResident, error) {
	if err := r.CheckRendererRetirement(); err != nil {
		return nil, err
	}
	p := r.object
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	p.rendererClosed = true
	return p.rendererData, nil
}

func (r CurrentParticleDataReference) ClearRendererDataAfterRetirement() error {
	if err := r.CheckRendererRetirement(); err != nil {
		return err
	}
	p := r.object
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if !p.rendererClosed {
		return unsupportedCurrent("Particle renderer clear has not reached its actual +9C receiver")
	}
	p.rendererData = nil
	return nil
}

func (r CurrentParticleDataReference) finishRendererRetirement(err error) error {
	if err != nil {
		return err
	}
	p := r.object
	p.rendererMu.Lock()
	defer p.rendererMu.Unlock()
	if p.rendererData != nil {
		return unsupportedCurrent("Particle renderer +9C returned with its warm descriptor still attached")
	}
	p.rendererClosed = true
	return nil
}
