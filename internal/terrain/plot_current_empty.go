// SPDX-License-Identifier: MIT
package terrain

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (s *PlotCurrentBuilder) EmptyResetRoot(body *PlotBody) (nap.CurrentAVReference, error) {
	if s == nil || body == nil || s.physicalBody != body || !s.constructed ||
		!s.resetReady || s.resetting || s.resetStep != 14 || s.retiring ||
		s.finished || s.pending != nil || s.parentState != nil || s.groundState != nil ||
		len(s.animations) != 0 || len(s.imports) != 0 ||
		!s.bonusSwitch.IsNull() || !s.improvementSwitch.IsNull() ||
		body.Published != nil || body.Preparing != nil || body.RegionRequest != nil || body.Departure != nil {
		return nap.CurrentAVReference{}, errors.New("Plot empty POSE lacks its completed physical reset")
	}
	if s.tree == nil || s.ground == nil || s.tree == s.ground ||
		s.tree.Root() != s.bodyRoot || s.ground.Root() != s.groundRoot {
		return nap.CurrentAVReference{}, errors.New("Plot empty POSE lost its persistent Parent/Ground trees")
	}
	for _, slot := range []struct {
		ref    nap.CurrentAVReference
		tree   *nap.CurrentTree
		object int
	}{
		{s.bodySlot.Borrow(), s.tree, s.bodyRoot},
		{s.shadowSlot.Borrow(), s.tree, s.shadow},
		{s.buildingsSlot.Borrow(), s.tree, s.buildings},
		{s.groundSlot.Borrow(), s.ground, s.groundRoot},
	} {
		tree, object, err := slot.ref.Resolve()
		if err != nil {
			return nap.CurrentAVReference{}, err
		}
		if tree != slot.tree || object != slot.object {
			return nap.CurrentAVReference{}, errors.New("Plot empty POSE substituted a persistent owning field")
		}
	}
	count, err := s.tree.ChildSlotCount(s.bodyRoot)
	if err != nil {
		return nap.CurrentAVReference{}, err
	}
	if count != 2 {
		return nap.CurrentAVReference{}, errors.New("Plot empty POSE has an unexpected Parent child range")
	}
	for index, want := range []int{s.shadow, s.buildings} {
		child, err := s.tree.Child(s.bodyRoot, index)
		if err != nil {
			return nap.CurrentAVReference{}, err
		}
		if child != want {
			return nap.CurrentAVReference{}, errors.New("Plot empty POSE lost its persistent attachment child")
		}
	}
	for _, node := range []struct {
		tree   *nap.CurrentTree
		object int
	}{{s.tree, s.shadow}, {s.tree, s.buildings}, {s.ground, s.groundRoot}} {
		count, err := node.tree.ChildSlotCount(node.object)
		if err != nil {
			return nap.CurrentAVReference{}, err
		}
		if count != 0 {
			return nap.CurrentAVReference{}, errors.New("Plot empty POSE still owns a nonempty child range")
		}
	}
	return s.bodySlot.Borrow(), nil
}
