// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (g *cityLSystemGraph) clearForRegeneration() error {
	if g == nil || !g.ready || g.retiring || g.retired {
		return errors.New("City regeneration lacks its live physical groups")
	}
	resolve := func(group cityLSystemGroup) (*nap.CurrentTree, int, error) {
		tree, object, err := g.groups[group].Borrow().Resolve()
		if err != nil {
			return nil, -1, err
		}
		if tree != g.tree {
			return nil, -1, errors.New("City group belongs to another CURRENT namespace")
		}
		return tree, object, nil
	}
	clearGroup := func(group cityLSystemGroup) error {
		tree, object, err := resolve(group)
		if err != nil {
			return err
		}
		return tree.ClearNodeChildren(object)
	}
	growGroup := func(group cityLSystemGroup) error {
		tree, object, err := resolve(group)
		if err != nil {
			return err
		}
		return tree.SetNodeChildGrow(object, 16)
	}
	if err := clearGroup(cityLSystemBuildings); err != nil {
		return err
	}
	for _, pair := range [][2]cityLSystemGroup{
		{cityLSystemGeneric0, cityLSystemGenericShadow0},
		{cityLSystemGeneric1, cityLSystemGenericShadow1},
	} {
		for _, group := range pair {
			if err := clearGroup(group); err != nil {
				return err
			}
		}
		for _, group := range pair {
			if err := growGroup(group); err != nil {
				return err
			}
		}
	}
	for _, group := range []cityLSystemGroup{
		cityLSystemGround, cityLSystemBuildingShadows, cityLSystemDebug,
	} {
		if err := clearGroup(group); err != nil {
			return err
		}
	}
	for _, group := range []cityLSystemGroup{cityLSystemGround, cityLSystemBuildingShadows} {
		if err := growGroup(group); err != nil {
			return err
		}
	}
	g.tree.ReleaseRetired()
	return nil
}
