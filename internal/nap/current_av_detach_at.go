// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) DetachChildAt(slot uint16) (CurrentAVReference, error) {
	if _, _, err := r.Resolve(); err != nil {
		return CurrentAVReference{}, err
	}
	return detachCurrentPlainNodeChildAt(r.node, slot)
}

func detachCurrentPlainNodeChildAt(node *plotCurrentAV, slot uint16) (CurrentAVReference, error) {
	if _, err := currentAVLifetimeOf(node); err != nil {
		return CurrentAVReference{}, err
	}
	if !currentPlainNodeBody(node.record.Type) {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT v80 requires its qualified plain NiNode dispatch")
	}
	if _, err := currentAVChildSlotCount(node); err != nil {
		return CurrentAVReference{}, err
	}
	child, err := detachCurrentAVChildAt(node, int(slot))
	return CurrentAVReference{node: child}, err
}
