// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/lsystem"

func (p *Pose) CurrentRigidAreaCollapsed(object uint32) (bool, error) {
	if p == nil || p.current == nil || !p.current.tree.valid(int(object)) || int(object) >= len(p.current.corrected) {
		return false, unsupportedCurrent("rigid area requires an observed CURRENT object")
	}
	c := p.current
	if c.corrected[object] {
		return false, nil
	}
	tree := c.tree
	for id, depth := int(object), 0; id >= 0; depth++ {
		if depth >= len(tree.nodes) || !tree.valid(id) {
			return false, unsupportedCurrent("invalid CURRENT rigid ancestry")
		}
		n := tree.nodes[id]
		if n.local.Scale == 0 || rotationCollapsesArea(n.local.Rotation) {
			return tree.rigidWorldDescendsFrom(int(object), id)
		}
		id = n.parent
	}
	return false, nil
}

func rotationCollapsesArea(r [9]float32) bool {
	for a := 0; a < 6; a += 3 {
		for b := a + 3; b < 9; b += 3 {
			for i := 0; i < 2; i++ {
				for j := i + 1; j < 3; j++ {
					if float64(r[a+i])*float64(r[b+j]) != float64(r[a+j])*float64(r[b+i]) {
						return false
					}
				}
			}
		}
	}
	return true
}

func (s *CurrentTree) rigidWorldDescendsFrom(id, ancestor int) (bool, error) {
	for {
		n := s.nodes[id]
		if err := lsystem.ValidateInstanceTransform(n.local); err != nil {
			return false, err
		}
		if err := lsystem.ValidateInstanceTransform(n.world); err != nil {
			return false, err
		}
		var parent *lsystem.DefinitionTransform
		if n.parent >= 0 {
			if !s.valid(n.parent) {
				return false, unsupportedCurrent("collapsed rigid object lost its parent")
			}
			parent = &s.nodes[n.parent].world
		} else if s.ownerSet && id == s.root {
			parent = &s.owner
		}
		var reached lsystem.DefinitionTransform
		updateCurrentAVWorld(&reached, parent, n.local)
		if reached != n.world {
			return false, nil
		}
		if id == ancestor {
			return true, nil
		}
		id = n.parent
	}
}
