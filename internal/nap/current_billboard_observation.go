// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) IsBillboardNode() (bool, error) {
	life, err := currentAVLifetimeOf(r.node)
	if err != nil {
		return false, err
	}
	if life.terminal {
		return false, unsupportedCurrent("Billboard type read reached a terminal AV")
	}
	if tree := currentAVNamespace(r.node); tree != nil && tree.observation {
		return false, unsupportedCurrent("Billboard read requires its physical namespace")
	}
	return r.node.record.Type == "NiBillboardNode", nil
}

func (r CurrentAVReference) BillboardMode() (uint16, error) {
	matches, err := r.IsBillboardNode()
	if err != nil {
		return 0, err
	}
	if !matches || !r.node.billboard.modeKnown {
		return 0, unsupportedCurrent("Billboard mode read requires its known physical D0")
	}
	return r.node.billboard.mode, nil
}
