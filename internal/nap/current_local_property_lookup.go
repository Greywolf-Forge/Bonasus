// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) BorrowLocalPropertyByType(target uint32) (CurrentPropertyReference, error) {
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return CurrentPropertyReference{}, err
	}
	if life.terminal {
		return CurrentPropertyReference{}, unsupportedCurrent("local property lookup reached a terminal AV")
	}
	return currentEntityAlphaLocalProperty(r.node, target)
}
