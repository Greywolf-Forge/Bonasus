// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) CurrentEnvironmentEffectObservation(receiver int) (*CurrentEffectObservation, error) {
	return s.currentEnvironmentEffectObservation(receiver, &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)})
}

func (s *CurrentTree) currentEnvironmentEffectObservation(receiver int, memo *currentEffectObservationMemo) (*CurrentEffectObservation, error) {
	state, err := s.CurrentEffectState(receiver)
	if err != nil {
		return nil, err
	}
	ref := s.nodes[receiver].environment.effect
	if ref.node == nil {
		return nil, nil
	}
	if state.IsNull() {
		return nil, unsupportedCurrent("CURRENT environment effect lacks its physical receiver state")
	}
	return memo.observe(ref)
}
