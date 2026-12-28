// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

type CurrentActorView struct {
	identity CurrentImportIdentity
	index    int
	body     int
}

func (s *CurrentTree) ActorView(actor *CurrentActor) (CurrentActorView, error) {
	if s == nil || actor == nil || actor.currentActorManager == nil || actor.currentControllerBank == nil || actor.origin == nil {
		return CurrentActorView{}, errors.New("CURRENT Actor view lacks its tree/import")
	}
	view := CurrentActorView{identity: actor.origin.Identity(), index: slices.Index(s.actors, actor), body: actor.body}
	if _, err := view.Resolve(s); err != nil {
		return CurrentActorView{}, err
	}
	return view, nil
}

func (v CurrentActorView) Resolve(tree *CurrentTree) (*CurrentActor, error) {
	if tree == nil || v.identity.IsNull() || v.index < 0 || v.index >= len(tree.actors) {
		return nil, errors.New("CURRENT Actor view has no matching registry entry")
	}
	actor := tree.actors[v.index]
	if actor == nil || actor.currentActorManager == nil || actor.currentControllerBank == nil ||
		actor.origin == nil || actor.origin.tree != tree || actor.origin.Identity() != v.identity ||
		!slices.Contains(tree.imports, actor.origin) || actor.body != v.body ||
		!tree.valid(v.body) || actor.physicalBody.node != tree.nodes[v.body] {
		return nil, errors.New("CURRENT Actor view reached a foreign tree/import/body")
	}
	if actor.terminal || actor.retired {
		return nil, unsupportedCurrent("CURRENT Actor view reached a terminal Actor")
	}
	if !actor.origin.physicalSource || actor.physicalConstruction != 4 || actor.physicalRebind != nil ||
		actor.currentActorManager.physical == nil || actor.currentActorManager.physical.manager != actor.currentActorManager {
		return nil, unsupportedCurrent("CURRENT Actor view requires its completed physical body")
	}
	if err := actor.requirePhysicalKFMBody(); err != nil {
		return nil, err
	}
	return actor, nil
}
