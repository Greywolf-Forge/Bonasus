// SPDX-License-Identifier: MIT
package nap

type CurrentParticleGeometryVertices interface {
	ParticleGeometryVerticesPresent() (bool, error)
}

func (r CurrentAVReference) HasPhysicalGeometryVertices() (bool, error) {
	if r.IsNull() {
		return true, nil
	}
	state, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return false, err
	}
	if state.terminal {
		return false, unsupportedCurrent("physical geometry predicate reached a terminal CURRENT AV")
	}
	node := r.node
	if geometry := node.geometry; geometry != nil {
		if geometry.particleData != nil {
			members, err := geometry.particleData.Borrow().Members()
			if err != nil {
				return false, err
			}
			reader, ok := members.(CurrentParticleGeometryVertices)
			if !ok {
				return false, unsupportedCurrent("physical geometry predicate lacks its typed ParticleData vertex receiver")
			}
			return reader.ParticleGeometryVerticesPresent()
		}
		data := geometry.data
		if data == nil {
			return false, unsupportedCurrent("physical geometry predicate reached NULL Geometry Data")
		}
		if err := data.live(); err != nil {
			return false, err
		}
		if !data.hasValue() {
			return false, unsupportedCurrent("physical geometry predicate lacks its actual Data header")
		}
		return data.Value().Vertices != nil, nil
	}
	tree, object, err := r.Resolve()
	if err != nil {
		return false, err
	}
	if !tree.IsNode(object) {
		return true, nil
	}
	all := true
	for slot := 0; ; slot++ {
		count, err := currentAVChildSlotCount(node)
		if err != nil {
			return false, err
		}
		if slot >= count {
			return all, nil
		}
		child, err := currentAVChild(node, node.children[slot])
		if err != nil {
			return false, err
		}
		if child == nil {
			continue
		}
		has, err := (CurrentAVReference{node: child}).HasPhysicalGeometryVertices()
		if err != nil {
			return false, err
		}
		all = all && has
	}
}
