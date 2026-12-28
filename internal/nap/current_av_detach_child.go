// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) DetachChild(child CurrentAVReference) (CurrentAVReference, error) {
	tree, object, err := r.Resolve()
	if err != nil {
		return CurrentAVReference{}, err
	}
	if !currentPlainNodeBody(r.node.record.Type) {
		return CurrentAVReference{}, unsupportedCurrent("CURRENT v7C requires its qualified plain NiNode dispatch")
	}

	if _, err := tree.ChildSlotCount(object); err != nil {
		return CurrentAVReference{}, err
	}
	output, err := detachCurrentNodeChild(r.node, child.node)
	return CurrentAVReference{node: output}, err
}

func detachCurrentNodeChild(node, target *plotCurrentAV) (*plotCurrentAV, error) {
	if currentAVShadowMaterialPending(node) {
		return nil, unsupportedCurrent("CURRENT child removal must finish the pending Unit shadow material call")
	}
	if _, err := currentAVChildSlotCount(node); err != nil {
		return nil, err
	}
	for index := 0; index < len(node.children); index++ {
		candidate, err := currentAVChild(node, node.children[index])
		if err != nil {
			return nil, err
		}
		if candidate == nil {
			continue
		}
		if err := retainCurrentAV(candidate); err != nil {
			return nil, err
		}
		if candidate == target {
			return detachCurrentAVRetainedChildAt(node, index, candidate, nil)
		}
		if err := releaseCurrentAV(candidate); err != nil {
			return nil, err
		}
	}
	return nil, nil
}
