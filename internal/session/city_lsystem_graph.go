// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type cityLSystemGroup uint8

const (
	cityLSystemBuildings cityLSystemGroup = iota
	cityLSystemGeneric0
	cityLSystemGeneric1
	cityLSystemGround
	cityLSystemGenericShadow0
	cityLSystemGenericShadow1
	cityLSystemBuildingShadows
	cityLSystemDebug
	cityLSystemGroupCount
)

type cityLSystemGraph struct {
	tree                              *nap.CurrentTree
	node                              nap.CurrentAVSlot
	groups                            [cityLSystemGroupCount]nap.CurrentAVSlot
	started, ready, retiring, retired bool
	failure                           error
	releaseIndex                      int
}

func (g *cityLSystemGraph) initialize(tree *nap.CurrentTree, attachSun func(*nap.CurrentTree, int) error) error {
	if g.failure != nil {
		return g.failure
	}
	if g.started || g.retiring || g.retired {
		return errors.New("City LSystem graph constructor already entered")
	}
	if tree == nil {
		return errors.New("City LSystem graph lacks its actual CURRENT namespace")
	}
	g.started, g.tree = true, tree
	g.failure = g.construct(attachSun)
	if g.failure != nil {
		return g.failure
	}
	g.ready = true
	return nil
}

func (g *cityLSystemGraph) construct(attachSun func(*nap.CurrentTree, int) error) error {
	makeNode := func(slot *nap.CurrentAVSlot, capacity uint16, name string) (int, error) {
		id := g.tree.NewNodeWithCapacity("", capacity)
		ref, err := g.tree.AVReference(id)
		if err != nil {
			return -1, err
		}
		if err := slot.Set(ref); err != nil {
			return -1, err
		}

		if err := g.tree.SetName(id, name); err != nil {
			return -1, err
		}
		return id, nil
	}
	root, err := makeNode(&g.node, 8, "Node")
	if err != nil {
		return err
	}
	names := [cityLSystemGroupCount]string{
		"Buildings", "Generic Groups 0", "Generic Groups 1", "Ground",
		"Generic Shadow Groups 0", "Generic Shadow Groups 1", "Building Shadows", "Debugging Node",
	}
	var ids [cityLSystemGroupCount]int

	for _, group := range []cityLSystemGroup{
		cityLSystemBuildings, cityLSystemGeneric0, cityLSystemGenericShadow0,
		cityLSystemGeneric1, cityLSystemGenericShadow1, cityLSystemGround,
		cityLSystemBuildingShadows, cityLSystemDebug,
	} {
		ids[group], err = makeNode(&g.groups[group], 0, names[group])
		if err != nil {
			return err
		}
	}

	for _, group := range []cityLSystemGroup{
		cityLSystemGround, cityLSystemBuildingShadows, cityLSystemGenericShadow0,
		cityLSystemGenericShadow1, cityLSystemDebug, cityLSystemGeneric0,
		cityLSystemGeneric1, cityLSystemBuildings,
	} {
		if err := g.tree.Attach(root, ids[group], false); err != nil {
			return err
		}
	}

	if attachSun == nil {
		return errors.New("City LSystem graph reached unavailable Engine Sun")
	}
	if err := attachSun(g.tree, root); err != nil {
		return err
	}
	return g.tree.RefreshLightScopes(root)
}

func (g *cityLSystemGraph) retireOwners() error {
	if g.retired {
		return nil
	}
	g.retiring = true
	for g.releaseIndex < int(cityLSystemGroupCount) {
		member := int(cityLSystemGroupCount) - 1 - g.releaseIndex
		if err := g.groups[member].Clear(); err != nil {
			return err
		}
		g.releaseIndex++
	}
	if err := g.node.Clear(); err != nil {
		return err
	}
	g.ready, g.retired = false, true
	return nil
}
