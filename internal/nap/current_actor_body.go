// SPDX-License-Identifier: MIT
package nap

func (a *CurrentActor) BorrowBody() (CurrentAVReference, error) {
	if a == nil || !a.physicalActor || a.physicalCtorPhase != 3 ||
		a.terminal || a.retired || a.lastRelease || a.allocationRetired {
		return CurrentAVReference{}, unsupportedCurrent("Actor BODY borrow requires its live completed physical allocation")
	}
	if a.physicalBody.pendingRetain {
		return CurrentAVReference{}, unsupportedCurrent("Actor BODY borrow reached an unfinished owning store")
	}
	ref := a.physicalBody.Borrow()
	if ref.IsNull() {
		return ref, nil
	}
	life, err := currentAVLifetimeOf(ref.node)
	if err != nil {
		return CurrentAVReference{}, err
	}
	if life.terminal {
		return CurrentAVReference{}, unsupportedCurrent("Actor BODY borrow reached a terminal AV prefix")
	}
	return ref, nil
}
