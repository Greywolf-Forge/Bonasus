// SPDX-License-Identifier: MIT
package nap

import "errors"

func (p *EffectIssuer) ConstructedEffects() (uint32, error) {
	if p == nil {
		return 0, errors.New("effect construction count has no process issuer")
	}
	next := p.next.Load()
	if next < 1 {
		return 0, errors.New("effect construction count has no initialized issuer")
	}
	return uint32(next - 1), nil
}
