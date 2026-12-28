// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

func (r CurrentPlotParticleSystem) CollapsedModifierFrames(origin *CurrentImport, object, system int, worldSpace bool) (a, b lsystem.DefinitionTransform, err error) {
	if _, _, err = r.Borrow(origin); err != nil {
		return
	}
	source, err := origin.Object(object)
	if err != nil {
		return a, b, err
	}
	return origin.collapsedModifierFrames(source, system, worldSpace)
}

func (origin *CurrentImport) CollapsedModifierFrames(object CurrentAVReference, system int, worldSpace bool) (a, b lsystem.DefinitionTransform, err error) {
	tree, source, err := object.Resolve()
	if err != nil {
		return a, b, err
	}
	if origin == nil || tree != origin.tree {
		return a, b, errors.New("particle modifier Object and System have different trees")
	}
	return origin.collapsedModifierFrames(source, system, worldSpace)
}

func (origin *CurrentImport) collapsedModifierFrames(source, system int, worldSpace bool) (a, b lsystem.DefinitionTransform, err error) {
	target, err := origin.Object(system)
	if err != nil {
		return a, b, err
	}
	tree := origin.tree
	if !tree.valid(source) || !tree.valid(target) || !tree.nodes[target].particle() {
		return a, b, errors.New("invalid particle frame operands")
	}

	shared := tree.nodes[target].parent
	for depth := 0; tree.valid(shared) && depth < len(tree.nodes); depth++ {
		if tree.nodes[shared].local.Scale == 0 {
			break
		}
		shared = tree.nodes[shared].parent
	}
	if !tree.valid(shared) || tree.nodes[shared].local.Scale != 0 || tree.nodes[shared].world.Scale != 0 {
		return a, b, errors.New("singular particle target without a collapsed placement")
	}
	pivot := tree.nodes[shared].world
	if err = lsystem.ValidateInstanceTransform(pivot); err != nil {
		return
	}
	frame := func(id int) (lsystem.DefinitionTransform, error) {
		path := make([]int, 0, 8)
		for id != shared {
			if !tree.valid(id) || len(path) >= len(tree.nodes) {
				return lsystem.DefinitionTransform{}, errors.New("particle frames do not share the collapsed placement")
			}
			n := tree.nodes[id]
			if n.world.Scale != 0 || n.world.Translation != pivot.Translation && !(worldSpace && id == target) {
				return lsystem.DefinitionTransform{}, errors.New("particle world does not match the collapsed placement")
			}
			if err := lsystem.ValidateInstanceTransform(n.world); err != nil {
				return lsystem.DefinitionTransform{}, err
			}
			path = append(path, id)
			id = n.parent
		}
		out := plotIdentity()
		for j := len(path) - 1; j >= 0; j-- {
			parent := out
			updateCurrentAVWorld(&out, &parent, tree.nodes[path[j]].local)
		}
		return out, lsystem.ValidateInstanceTransform(out)
	}
	if a, err = frame(source); err != nil {
		return
	}
	if b, err = frame(target); err != nil {
		return
	}
	if worldSpace {

		aw, bw := tree.nodes[source].world, tree.nodes[target].world
		aw.Scale, bw.Scale = a.Scale, b.Scale
		return aw, bw, nil
	}
	return
}
