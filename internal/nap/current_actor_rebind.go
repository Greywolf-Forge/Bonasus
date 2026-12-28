// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentActorReference struct {
	origin     *CurrentImport
	controller int32
	physical   *currentTimeController
}

func (r currentActorReference) isNull() bool { return r.origin == nil && r.physical == nil }

func (r currentActorReference) borrowPhysical() (CurrentControllerReference, error) {
	if r.physical != nil {
		return CurrentControllerReference{controller: r.physical}, nil
	}
	if r.origin == nil {
		return CurrentControllerReference{}, nil
	}
	return r.origin.ControllerReference(int(r.controller))
}

func (a *CurrentActor) RebindBody(next *CurrentImport, root int) (bool, error) {
	if a != nil && a.terminal {
		return false, unsupportedCurrent("terminal Actor cannot execute RebindBody")
	}
	if a == nil {
		return false, errors.New("nil CURRENT actor")
	}
	if next == nil || root == -1 {
		return false, nil
	}
	masterName := ""
	if a.physicalCtorPhase != 0 {
		if a.physicalCtorPhase != 3 || a.physicalKFM.pendingRetain {
			return false, unsupportedCurrent("physical Actor Rebind precedes its completed constructor")
		}
		name, present, err := a.physicalKFM.Borrow().MasterName()
		if err != nil {
			return false, err
		}
		if !present {
			return false, nil
		}
		masterName = name
	} else {
		if a.definition == nil || a.definition.Master == "" {
			return false, nil
		}
		masterName = a.definition.Master
	}
	origin := a.physicalKFMOrigin
	if a.currentActorManager != nil {
		origin = a.origin
	}
	if next.tree == nil || origin != nil && next.tree != origin.tree || a.physicalCtorPhase == 0 && origin == nil {
		return false, unsupportedCurrent("CURRENT body rebind requires the same owned tree")
	}
	if next.physicalSource {
		if err := validatePhysicalActorBodyRoot(next, root); err != nil {
			return false, err
		}
	} else if !next.tree.valid(root) || next.tree.nodes[root].origin != next || next.tree.nodes[root].replaced {
		return false, errors.New("CURRENT body rebind has no actual replacement body")
	}
	if next.actor != nil && next.actor != a {
		return false, unsupportedCurrent("CURRENT body rebind cannot adopt another actor's physical bank")
	}
	master := next.tree.Find(root, masterName)
	if master < 0 {
		return false, nil
	}
	if next.tree.nodes[master].origin != next {
		return false, unsupportedCurrent("CURRENT body rebind master crosses the replacement import")
	}
	if a.physicalCtorPhase != 0 && a.physicalConstruction != 4 {
		return a.firstPhysicalKFMRebind(next, root, master)
	}
	if a.origin.physicalSource || next.physicalSource {
		return a.rebindPhysicalBody(next, root, master)
	}
	if err := a.Reset(); err != nil {
		return false, err
	}

	if next.runtime != nil {
		return false, unsupportedCurrent("CURRENT body rebind manager requires joined physical controllers")
	}
	old := a.currentActorManager
	manager := a.newCurrentManager(next, root, master)
	next.actor, next.managed = a, manager.currentControllerBank

	for index := 0; index < len(old.sequences); index++ {
		sequence := old.sequences[index]
		if sequence == nil {
			continue
		}
		saved := make([]*currentManagedController, len(sequence.bindings))
		for i, binding := range sequence.bindings {
			saved[i] = binding.producer
		}
		if _, err := old.removeSequence(sequence); err != nil {
			return false, err
		}
		for i, producer := range saved {
			sequence.bindings[i].producer = producer
		}

		if _, err := manager.addSequence(sequence, manager.bindSequence); err != nil {
			return false, err
		}
	}

	a.currentActorManager = manager
	reference, err := manager.bodyReference()
	if err != nil {
		return false, err
	}
	a.reference = reference
	return true, nil
}

func (m *currentActorManager) bodyReference() (currentActorReference, error) {
	tree := m.origin.tree
	visiting := make(map[int]bool)
	var visit func(int) (currentActorReference, error)
	visit = func(object int) (currentActorReference, error) {
		if !tree.valid(object) || tree.nodes[object].replaced {
			return currentActorReference{}, errors.New("CURRENT BoneLOD reference reached an absent physical object")
		}
		if visiting[object] {
			return currentActorReference{}, errors.New("CURRENT BoneLOD reference reached a child cycle")
		}
		node := tree.nodes[object]
		origin := node.origin
		if origin == nil {

			if object != m.body {
				return currentActorReference{}, unsupportedCurrent("CURRENT BoneLOD lookup reached another constructed object")
			}
			if err := validatePhysicalActorBodyRoot(m.origin, object); err != nil {
				return currentActorReference{}, err
			}
			if node.controller != nil {
				return currentActorReference{}, unsupportedCurrent("constructed Actor BODY requires its physical controller RTTI receiver")
			}
		} else if origin.physicalSource || node.controller != nil || node.effectLifetime != nil && node.effectLifetime.controllerLinked {

			reference, err := currentPhysicalBoneLODReference(origin, node)
			if err != nil || !reference.isNull() {
				return reference, err
			}
		} else {
			check := func(id int32) (currentActorReference, error) {
				kind := ""
				if origin.managed != nil {
					kind = origin.managed.controllerKind(id)
				} else if id >= 0 && int(id) < len(origin.rig.geometry.Walk.Records) {
					kind = origin.rig.geometry.Walk.Records[id].Type
				}

				if kind == "NiKeyframeController" {
					kind = "NiTransformController"
				}
				match, err := currentControllerIsKindOf(kind, "NiBoneLODController")
				if err != nil {
					return currentActorReference{}, err
				}
				if match {
					return currentActorReference{origin: origin, controller: id}, nil
				}
				return currentActorReference{}, nil
			}
			var chain []int32
			cached := false
			if origin.managed != nil {
				chain, cached = origin.managed.chains[node.source]
			}
			if cached {
				for _, id := range chain {
					reference, err := check(id)
					if err != nil || !reference.isNull() {
						return reference, err
					}
				}
			} else {
				records := origin.rig.geometry.Walk.Records
				seen := make(map[int32]bool)
				for id := recordLink(records[node.source], "controller"); id != -1; {
					if id < 0 || int(id) >= len(records) || seen[id] {
						return currentActorReference{}, errors.New("CURRENT BoneLOD lookup reached an invalid controller chain")
					}
					seen[id] = true
					reference, err := check(id)
					if err != nil || !reference.isNull() {
						return reference, err
					}
					id = recordLink(records[id], "next")
				}
			}
		}
		if !tree.IsNode(object) {
			return currentActorReference{}, nil
		}
		visiting[object] = true
		defer delete(visiting, object)
		for _, child := range node.children {
			if child == -1 {
				continue
			}
			reference, err := visit(child)
			if err != nil || !reference.isNull() {
				return reference, err
			}
		}
		return currentActorReference{}, nil
	}
	return visit(m.body)
}

func currentPhysicalBoneLODReference(origin *CurrentImport, node *plotCurrentAV) (currentActorReference, error) {
	if node.effectSnapshot {
		if node.controller == nil && recordLink(*node.record, "controller") != -1 {
			return currentActorReference{}, unsupportedCurrent("CURRENT BoneLOD snapshot lacks its observed NULL controller head")
		}
	} else {
		life := node.effectLifetime
		if life == nil || life.terminal || life.retired {
			return currentActorReference{}, unsupportedCurrent("CURRENT BoneLOD lookup requires a live physical AV header")
		}
		if !life.controllerLinked && (node.controller != nil || recordLink(*node.record, "controller") != -1) {
			return currentActorReference{}, unsupportedCurrent("CURRENT BoneLOD lookup requires the AV's actual owning controller head")
		}
	}
	seen := make(map[*currentTimeController]bool)
	for controller := node.controller; controller != nil; controller = controller.next {
		if seen[controller] {
			return currentActorReference{}, errors.New("CURRENT BoneLOD lookup reached a physical controller cycle")
		}
		seen[controller] = true
		if controller.life.terminal || controller.life.retired {
			return currentActorReference{}, unsupportedCurrent("CURRENT BoneLOD lookup reached a terminal controller header")
		}
		match, err := currentControllerIsKindOf(controller.life.kind, "NiBoneLODController")
		if err != nil {
			return currentActorReference{}, err
		}
		if match {

			return currentActorReference{origin: origin, controller: int32(controller.record), physical: controller}, nil
		}
	}
	return currentActorReference{}, nil
}
