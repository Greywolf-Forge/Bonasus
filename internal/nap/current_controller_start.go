// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

func (c *currentTimeController) startCurrentController(at float32) error {
	if c == nil || c.life.snapshot || c.life.terminal || c.life.retired {
		return unsupportedCurrent("start controllers: controller is missing or retired")
	}
	if c.life.kind != "NiTransformController" {
		return unsupportedCurrent("start controllers: unsupported start callback for %s", c.life.kind)
	}
	if c.state == nil {
		return unsupportedCurrent("start controllers: controller has no clock")
	}
	c.clock.Flags |= 8
	c.state.last = -math.MaxFloat32
	if c.clock.Flags&1 != 0 {
		c.state.first = at
	}
	return nil
}

func (r CurrentAVReference) StartControllers(at float32) error {
	copied := make(map[*InlinePlayback]bool)
	chain := func(tree *CurrentTree, origin *CurrentImport, head *currentTimeController) error {
		seen := make(map[*currentTimeController]bool)
		for c := head; c != nil; c = c.next {
			if seen[c] {
				return errors.New("start controllers: cycle in controller list")
			}
			seen[c] = true
			if err := c.startCurrentController(at); err != nil {
				return err
			}

			mirrorCurrentControllerFlags(origin, c, 0, 8, copied)
			if tree != nil {
				for _, candidate := range tree.imports {
					if candidate != origin {
						mirrorCurrentControllerFlags(candidate, c, 0, 8, copied)
					}
				}
			}
		}
		return nil
	}
	active := make(map[*plotCurrentAV]bool)
	var visit func(*plotCurrentAV) error
	visit = func(node *plotCurrentAV) error {
		life, err := currentAVLifetimeOf(node)
		if err != nil {
			return err
		}
		if life.terminal || life.retired {
			return unsupportedCurrent("start controllers: scene node is missing or retired")
		}
		if active[node] {
			return errors.New("start controllers: cycle in scene graph")
		}
		active[node] = true
		defer delete(active, node)
		if node.controller != nil && !life.controllerLinked {
			return unsupportedCurrent("start controllers: scene node has no controller list")
		}
		tree := currentAVNamespace(node)
		if err := chain(tree, node.origin, node.controller); err != nil {
			return err
		}

		switch node.record.Type {
		case "NiNode", "NiTriShape":
		default:
			return unsupportedCurrent("start controllers: unsupported node type %s", node.record.Type)
		}
		properties := node.unitProperties
		if properties == nil || !properties.physical || properties.retired {
			return unsupportedCurrent("start controllers: property list is missing")
		}
		for index := 0; index < len(properties.local); index++ {
			ref := properties.local[index]
			if ref.controllerObserved || ref.observation != nil {
				return unsupportedCurrent("start controllers: cannot start from a property snapshot")
			}
			property := ref.physicalProperty()
			if property == nil {
				if !ref.present() {
					continue
				}
				return unsupportedCurrent("start controllers: property header is missing")
			}
			if property.terminal || property.retired {
				return unsupportedCurrent("start controllers: property is retired")
			}
			if property.controller != nil && !property.controllerLinked {
				return unsupportedCurrent("start controllers: property has no controller list")
			}
			if property.controller == nil {
				continue
			}

			if err := chain(tree, ref.origin, property.controller); err != nil {
				return err
			}
		}

		if node.record.Type == "NiTriShape" {
			return nil
		}
		if !node.childStorageKnown || len(node.children) > int(node.childCapacity) || cap(node.children) < int(node.childCapacity) {
			return unsupportedCurrent("start controllers: child array is missing")
		}
		for index := 0; index < len(node.children); index++ {

			child, err := currentAVChild(node, node.children[index])
			if err != nil {
				return err
			}
			if child != nil {
				if err := visit(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return visit(r.node)
}
