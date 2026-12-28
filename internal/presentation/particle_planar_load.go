// SPDX-License-Identifier: MIT
package presentation

import "bonasusx5/internal/nap"

func loadPlanarColliderState(s *planarColliderState, source nap.NIFPlanarCollider) {
	s.parameters.Bounce = source.Bounce
	s.parameters.SpawnOnCollide, s.parameters.DieOnCollide = 0, 0
	if source.SpawnOnCollide != 0 {
		s.parameters.SpawnOnCollide = 1
	}
	if source.DieOnCollide != 0 {
		s.parameters.DieOnCollide = 1
	}
	s.parameters.Width, s.parameters.Height = source.Width, source.Height
	s.parameters.XAxis, s.parameters.YAxis = source.XAxis, source.YAxis
}
