// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/lsystem"
)

func (r CurrentAVReference) ExtractNamedChild(name string, output *CurrentAVSlot) (bool, error) {
	return r.extractPlotChild(name, output)
}

func (r CurrentAVReference) extractPlotChild(name string, output *CurrentAVSlot) (bool, error) {
	tree, object, err := r.Resolve()
	if err != nil {
		return false, err
	}
	if !tree.IsNode(object) {
		return false, nil
	}
	count, err := currentAVChildSlotCount(r.node)
	if err != nil {
		return false, err
	}
	for slot := 0; slot < count; slot++ {
		tree, _, err := r.Resolve()
		if err != nil {
			return false, err
		}
		childID := r.node.children[slot]
		if childID >= 0 {
			child, err := tree.AVReference(childID)
			if err != nil {
				return false, err
			}
			found := child.node.namePresent && avASCIIName(child.node.record.Name) == avASCIIName(name)
			if found {

				if err := output.Set(child); err != nil {
					return false, err
				}
				temporary, err := r.DetachChildAt(uint16(slot))
				if err != nil {
					return false, err
				}
				if !temporary.IsNull() {
					if err := temporary.Release(); err != nil {
						return false, err
					}
				}
			} else {

				count, err = currentAVChildSlotCount(r.node)
				if err != nil {
					return false, err
				}
				if slot < count && r.node.children[slot] >= 0 {
					tree, _, err := r.Resolve()
					if err != nil {
						return false, err
					}
					child, err := tree.AVReference(r.node.children[slot])
					if err != nil {
						return false, err
					}
					found, err = child.extractPlotChild(name, output)
					if err != nil {
						return false, err
					}
				}
			}
			if found {
				held := output.Borrow()
				if err := held.live(); err != nil {
					return false, err
				}
				value, err := lsystem.ComposeInstanceTransform(r.node.local, held.node.local, lsystem.DefinitionPrecision24)
				if err != nil {
					return false, err
				}
				value.Scale = math.Float32frombits(math.Float32bits(value.Scale) & 0x7fffffff)
				held.node.local = value
				return true, nil
			}
		}
		count, err = currentAVChildSlotCount(r.node)
		if err != nil {
			return false, err
		}
	}
	return false, nil
}
