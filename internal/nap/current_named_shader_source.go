// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) CurrentNamedShaderSource(mode uint32) (CurrentAVReference, error) {
	if mode < 1 || mode > 9 || r.IsNull() {
		return CurrentAVReference{}, nil
	}
	tree, object, err := r.Resolve()
	if err != nil {
		return CurrentAVReference{}, err
	}
	if mode == 1 || mode == 2 {
		return r, nil
	}
	isLight := func(node *plotCurrentAV) bool {
		if node == nil || node.record == nil || node.replaced {
			return false
		}
		switch node.record.Type {
		case "NiLight", "NiAmbientLight", "NiDirectionalLight", "NiPointLight", "NiSpotLight":
			return true
		}
		return false
	}
	if isLight(r.node) {
		return r, nil
	}
	if !tree.IsNode(object) {
		return CurrentAVReference{}, nil
	}
	count, err := tree.ChildSlotCount(object)
	if err != nil {
		return CurrentAVReference{}, err
	}
	if count != 1 {
		return CurrentAVReference{}, nil
	}
	child, err := tree.Child(object, 0)
	if err != nil {
		return CurrentAVReference{}, err
	}
	if child < 0 {
		return CurrentAVReference{}, nil
	}
	ref, err := tree.AVReference(child)
	if err != nil {
		return CurrentAVReference{}, err
	}
	if _, _, err = ref.Resolve(); err != nil {
		return CurrentAVReference{}, err
	}
	if !isLight(ref.node) {
		return CurrentAVReference{}, nil
	}
	if mode == 3 && ref.node.record.Type != "NiDirectionalLight" {
		return CurrentAVReference{}, nil
	}
	return ref, nil
}
