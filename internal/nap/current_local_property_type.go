// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) LocalPropertyTypeReference(target uint32) (CurrentPropertyReference, error) {
	if err := r.live(); err != nil {
		return CurrentPropertyReference{}, err
	}
	state, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return CurrentPropertyReference{}, err
	}
	if state.terminal {
		return CurrentPropertyReference{}, unsupportedCurrent("numeric local property lookup reached a terminal CURRENT AV")
	}
	return currentEntityAlphaLocalProperty(r.node, target)
}
