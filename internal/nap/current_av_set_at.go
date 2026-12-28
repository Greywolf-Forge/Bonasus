// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) SetChildAt(slot uint16, incoming CurrentAVReference) (CurrentAVReference, error) {
	tree, object, err := r.Resolve()
	if err != nil {
		return CurrentAVReference{}, err
	}
	if !currentPlainNodeBody(r.node.record.Type) {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT v84 requires its qualified plain NiNode dispatch")
	}
	return tree.setCurrentAVChildAt(object, int(slot), incoming)
}
