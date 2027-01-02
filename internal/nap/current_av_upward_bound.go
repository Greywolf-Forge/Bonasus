// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/lsystem"

func updateCurrentParentBounds(first *plotCurrentAV) error {
	seen := make(map[*plotCurrentAV]bool)
	for n := first; n != nil; {
		if _, _, err := currentCameraSearchAV(n); err != nil {
			return err
		}
		if seen[n] {
			return unsupportedCurrent("CURRENT upward bounds reached a Parent cycle")
		}
		seen[n] = true
		next, nextErr := currentAVChild(n, n.parent)
		if err := updateCurrentParentBound(n); err != nil {
			return err
		}
		if nextErr != nil {
			return nextErr
		}
		n = next
	}
	return nil
}

func updateCurrentParentBound(n *plotCurrentAV) error {
	switch n.record.Type {
	case "NiNode", "NiSortAdjustNode", "FxWidget", "FxButton", "FxRadioButton":
		return updateCurrentPlainNodeBound(n)
	case "NiSwitchNode", "NiLODNode":
		if n.switchState == nil {
			return unsupportedCurrent("CURRENT upward Switch bound lacks its physical D0/D4")
		}
		if n.switchState.flags&1 == 0 {
			return updateCurrentPlainNodeBound(n)
		}
		selected := n.switchState.selected
		if selected < 0 {
			n.bound.Radius = 0
			return nil
		}

		if !n.childStorageKnown || len(n.children) > int(n.childCapacity) ||
			cap(n.children) < int(n.childCapacity) || selected >= int(n.childCapacity) {
			return unsupportedCurrent("CURRENT upward Switch bound reached unavailable selected storage")
		}
		child, err := currentAVChild(n, n.children[:n.childCapacity][selected])
		if err != nil {
			return err
		}
		if child == nil {
			n.bound.Radius = 0
			return nil
		}
		if _, _, err := currentCameraSearchAV(child); err != nil {
			return err
		}
		n.bound = child.bound
		return nil
	case "NiBillboardNode":
		if n.childCount == 0 {
			return nil
		}
		bound, err := lsystem.BillboardSceneBound(n.bound, n.world.Translation, lsystem.DefinitionPrecision24)
		if err != nil {
			return err
		}
		n.bound = bound
		return nil
	default:
		return unsupportedCurrent("CURRENT upward bound has unqualified Parent RTTI %s", n.record.Type)
	}
}

func updateCurrentPlainNodeBound(n *plotCurrentAV) error {
	size, err := currentAVChildSlotCount(n)
	if err != nil {
		return err
	}
	n.bound.Radius = 0
	for slot := 0; slot < size; slot++ {
		child, err := currentAVChild(n, n.children[slot])
		if err != nil {
			return err
		}
		if child != nil {
			if _, _, err := currentCameraSearchAV(child); err != nil {
				return err
			}
			if child.bound.Radius != 0 {
				if n.bound.Radius == 0 {
					n.bound = child.bound
				} else {
					bound, err := lsystem.MergeSceneBounds(n.bound, child.bound, lsystem.DefinitionPrecision24)
					if err != nil {
						return err
					}
					n.bound = bound
				}
			}
		}
		size, err = currentAVChildSlotCount(n)
		if err != nil {
			return err
		}
	}
	return nil
}
