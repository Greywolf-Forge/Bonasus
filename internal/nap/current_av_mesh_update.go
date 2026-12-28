// SPDX-License-Identifier: MIT
package nap

import "errors"

func (r CurrentAVReference) BorrowMeshUpdateChild(slot uint16) (CurrentAVReference, error) {
	tree, object, err := r.Resolve()
	if err != nil {
		return CurrentAVReference{}, err
	}
	if !tree.IsNode(object) {
		return CurrentAVReference{}, unsupportedCurrent("MeshUpdate Node+68 lacks its physical child header")
	}
	size, err := currentAVChildSlotCount(r.node)
	if err != nil {
		return CurrentAVReference{}, err
	}
	if int(slot) >= size {
		return CurrentAVReference{}, nil
	}
	child := r.node.children[slot]
	if child < 0 {
		return CurrentAVReference{}, nil
	}
	if child >= len(tree.nodes) || tree.nodes[child] == nil {
		return CurrentAVReference{}, errors.New("MeshUpdate child slot lacks its physical pointer mapping")
	}
	return CurrentAVReference{node: tree.nodes[child]}, nil
}

func (r CurrentAVReference) meshUpdateLocalReceiver() (*plotCurrentAV, error) {
	if err := r.live(); err != nil {
		return nil, err
	}
	if r.node.effectLifetime == nil {
		return nil, unsupportedCurrent("MeshUpdate Local store lacks its actual AV allocation")
	}
	return r.node, nil
}

func (r CurrentAVReference) StoreMeshUpdateLocalTranslation(component int, value float32) error {
	node, err := r.meshUpdateLocalReceiver()
	if err != nil {
		return err
	}
	if component < 0 || component >= 3 {
		return errors.New("MeshUpdate translation store has no such DWORD")
	}
	node.local.Translation[component] = value
	return nil
}

func (r CurrentAVReference) StoreMeshUpdateLocalRotation(value [9]float32) error {
	node, err := r.meshUpdateLocalReceiver()
	if err != nil {
		return err
	}
	node.local.Rotation = value
	return nil
}

func (r CurrentAVReference) StoreMeshUpdateLocalScale(value float32) error {
	node, err := r.meshUpdateLocalReceiver()
	if err != nil {
		return err
	}
	node.local.Scale = value
	return nil
}
