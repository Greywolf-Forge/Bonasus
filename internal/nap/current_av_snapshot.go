// SPDX-License-Identifier: MIT
package nap

type CurrentAVSnapshot struct{ snapshot *currentAnimationSnapshot }

func (s CurrentAVSnapshot) IsZero() bool { return s.snapshot == nil }

func (s CurrentAVSnapshot) Observe(source CurrentAVReference) (CurrentAVReference, error) {
	if source.IsNull() {
		return CurrentAVReference{}, nil
	}
	if s.snapshot == nil {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT AV observation lacks its Clone view")
	}
	observed := s.snapshot.avs[source.node]
	if observed == nil {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT AV observation is outside its Clone graph")
	}
	if !observed.effectSnapshot || observed.effectLifetime != nil {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT AV observation resolved to a physical owner")
	}
	return CurrentAVReference{node: observed}, nil
}
