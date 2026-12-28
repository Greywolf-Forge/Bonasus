// SPDX-License-Identifier: MIT
package nap

func (r CurrentAVReference) Update(time float32, controllers bool) error {
	tree, object, err := r.Resolve()
	if err != nil {
		return err
	}
	n := r.node
	if tree.observation || n.effectLifetime == nil || n.effectLifetime.terminal || n.effectLifetime.retired {
		return unsupportedCurrent("full AV Update requires its live physical object")
	}
	return updateCurrentAVFull(tree, object, n, time, controllers)
}

func updateCurrentAVFull(tree *CurrentTree, object int, n *plotCurrentAV, time float32, controllers bool) error {
	if err := tree.Update(object, CurrentUpdate{Time: time, VisitHidden: true, Controllers: controllers}); err != nil {
		return err
	}
	parent, err := currentAVChild(n, n.parent)
	if err != nil {
		return err
	}
	return updateCurrentParentBounds(parent)
}
