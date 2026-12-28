// SPDX-License-Identifier: MIT
package terrain

import "bonasusx5/internal/nap"

func (s *Surface) WithFogEffect(effect *nap.CurrentEffectObservation) *Surface {
	if s.fogEffect == effect {
		return s
	}
	out := *s
	out.fogEffect = effect
	return &out
}

func (s *Surface) FogEffect() *nap.CurrentEffectObservation {
	if s == nil {
		return nil
	}
	return s.fogEffect
}

func (s *Surface) IsCaptureFog() bool { return s != nil && s.captureFog }
