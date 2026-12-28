// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/pc24"
)

func (p *ParticleProcess) CurrentPathBankScale() (float32, error) {
	if p == nil {
		return 0, errors.New("CURRENT Path banking lacks its existing process")
	}
	p.pathBankMu.Lock()
	defer p.pathBankMu.Unlock()
	if p.pathBankFlags&1 == 0 {
		p.pathBankFlags |= 1
		globals, known := p.Globals()
		if !known {
			return p.pathBankScale, errors.New("CURRENT Path banking lacks the reached process Pi")
		}
		p.pathBankScale = float32(pc24.X87Div(4, float64(globals.Pi)))
	}
	return p.pathBankScale, nil
}
