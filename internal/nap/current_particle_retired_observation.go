// SPDX-License-Identifier: MIT
package nap

func (i *CurrentImport) ParticleSystemRetired(occurrence int, slot *CurrentParticleDataSlot) bool {
	if i == nil || i.tree == nil || slot == nil || !slot.Borrow().IsNull() {
		return false
	}
	id, err := i.Object(occurrence)
	if err != nil || id < 0 || id >= len(i.tree.nodes) {
		return false
	}
	node := i.tree.nodes[id]
	return node != nil && node.origin == i && node.occurrence == occurrence &&
		node.particleLifetime != nil && node.geometry != nil && node.geometry.particleData == slot &&
		!node.effectSnapshot && node.effectLifetime != nil && node.effectLifetime.retired
}
