// SPDX-License-Identifier: MIT
package nap

import "slices"

func (a *CurrentActor) cloneActorGraph(source *CurrentActor, origins map[*CurrentImport]*CurrentImport, animation *currentAnimationSnapshot) {
	animation.prepareActorTracks([]*CurrentActor{source})
	graph := newCurrentActorGraphCopy(a, source, origins, animation)
	bankCopy, managerCopy, sequenceCopy := graph.bankCopy, graph.managerCopy, graph.sequenceCopy

	for original := range origins {
		if original.managed != nil && original.managed.actor == source {
			bankCopy(original.managed)
		}
	}
	sequenceCopy(&source.currentActorSequence)
	a.currentActorManager = managerCopy(source.currentActorManager)
	a.physicalKFM = CurrentKFMSlot{value: animation.kfmTool(source.physicalKFM.value), pendingRetain: source.physicalKFM.pendingRetain}
	a.physicalCtorPhase = source.physicalCtorPhase
	a.physicalKFMOrigin = nil
	if source.physicalKFMOrigin != nil {
		a.physicalKFMOrigin = origins[source.physicalKFMOrigin]
		if a.physicalKFMOrigin != nil && source.physicalKFMOrigin.actor == source {
			a.physicalKFMOrigin.actor = a
		} else if a.physicalKFMOrigin == nil && animation.issue == nil {
			animation.issue = unsupportedCurrent("physical Actor constructor snapshot origin is outside copied imports")
		}
	}
	a.physicalBody = CurrentAVSlot{node: animation.av(source.physicalBody.node), pendingRetain: source.physicalBody.pendingRetain}
	a.physicalManager = CurrentControllerSlot{controller: animation.controller(source.physicalManager.controller)}
	a.physicalReference = CurrentControllerSlot{controller: animation.controller(source.physicalReference.controller)}
	a.reference = source.reference
	a.reference.physical = animation.controller(source.reference.physical)
	if origin := origins[source.reference.origin]; origin != nil {
		a.reference.origin = origin
	} else if source.reference.origin != nil && source.reference.physical != nil && animation.issue == nil {
		animation.issue = unsupportedCurrent("physical Actor reference snapshot origin is outside copied imports")
	}
	a.terminal, a.retired, a.terminalPhase, a.physicalConstruction = source.terminal, source.retired, source.terminalPhase, source.physicalConstruction
	a.loaded = source.loaded.clone(sequenceCopy)
	if source.physicalRebind != nil {
		frame := *source.physicalRebind
		if frame.next != nil {
			frame.next = origins[frame.next]
			if frame.next == nil && animation.issue == nil {
				animation.issue = unsupportedCurrent("physical rebind snapshot replacement is outside copied imports")
			}
		}
		frame.old, frame.manager = managerCopy(source.physicalRebind.old), managerCopy(source.physicalRebind.manager)
		frame.sequence = sequenceCopy(source.physicalRebind.sequence)
		frame.temp.slot = animation.sourceSlot(source.physicalRebind.temp.slot)
		frame.saveTemp = animation.sourceSlot(source.physicalRebind.saveTemp)
		frame.saved = slices.Clone(source.physicalRebind.saved)
		for index, slot := range source.physicalRebind.saved {
			frame.saved[index] = animation.sourceSlot(slot)
		}
		a.physicalRebind = &frame
	}

	for pending := true; pending; {
		pending = false

		for original := range animation.managers {
			if !animation.managerGraphs[original] && original.actor == source {
				managerCopy(original)
				pending = true
			}
		}
		for original := range animation.sequences {
			if original.physical != original {
				if animation.issue == nil {
					animation.issue = unsupportedCurrent("physical sequence snapshot lacks its canonical embedded execution object")
				}
				continue
			}
			if animation.sequenceGraphs[original] || original.manager != nil && original.manager.actor != nil && original.manager.actor != source {
				continue
			}
			sequenceCopy(&original.currentActorSequence)
			pending = true
		}
	}
	a.cloneMorphCandidates(source, graph.banks, animation)

	for original, copy := range animation.blends {
		animation.rebaseBlend(original, copy)
	}
	a.rebasePhysicalInputStates(source, animation)
	if animation.actorGraphs != nil {
		animation.actorGraphs[source] = graph
	}
}

func (a *CurrentActor) rebasePhysicalInputStates(source *CurrentActor, animation *currentAnimationSnapshot) {

	for identity, state := range source.transforms {
		if identity.physical == nil {
			continue
		}
		key := animation.inputIdentity(identity)
		delete(a.transforms, identity)
		if state != identity.physical.sampled {
			if animation.issue == nil {
				animation.issue = unsupportedCurrent("physical transform observation is not its actual input sampler")
			}
			continue
		}
		a.transforms[key] = key.physical.sampled
		if original := identity.physical.data; original != nil && original.xyz != nil {
			copied := key.physical.data
			delete(a.transformXYZ, &original.value)
			if a.transformXYZ == nil {
				a.transformXYZ = make(currentXYZBank)
			}
			a.transformXYZ[&copied.value] = copied.xyz
		}
	}
	for identity, view := range source.transformData {
		if view != nil && view.physical != nil {
			a.transformData[identity] = animation.transformData(view.physical).prepared
		}
	}
	for identity, state := range source.points {
		if identity.point3 == nil {
			continue
		}
		key := animation.inputIdentity(identity)
		delete(a.points, identity)
		if state != identity.point3.sampled {
			if animation.issue == nil {
				animation.issue = unsupportedCurrent("physical Point3 observation is not its actual input sampler")
			}
			continue
		}
		a.points[key] = key.point3.sampled
	}
	for identity, state := range source.floats {
		if identity.scalar == nil {
			continue
		}
		key := animation.inputIdentity(identity)
		delete(a.floats, identity)
		if state != identity.scalar.floating {
			if animation.issue == nil {
				animation.issue = unsupportedCurrent("physical Float observation is not its actual input sampler")
			}
			continue
		}
		a.floats[key] = key.scalar.floating
	}
	for identity, state := range source.bools {
		if identity.scalar == nil {
			continue
		}
		key := animation.inputIdentity(identity)
		delete(a.bools, identity)
		if state != identity.scalar.boolean {
			if animation.issue == nil {
				animation.issue = unsupportedCurrent("physical Bool observation is not its actual input sampler")
			}
			continue
		}
		a.bools[key] = key.scalar.boolean
	}

	transforms := indexCurrentInputStates(source.transforms)
	floats := indexCurrentInputStates(source.floats)
	bools := indexCurrentInputStates(source.bools)
	for original, copy := range animation.inputs {
		if original.sampled == nil {
			continue
		}
		for at := transforms.head[original.sampled]; at != 0; {
			link := transforms.links[at-1]
			a.transforms[animation.inputIdentity(link.identity)] = copy.sampled
			at = link.next
		}
	}
	for original, copy := range animation.scalars {
		if original.floating != nil {
			for at := floats.head[original.floating]; at != 0; {
				link := floats.links[at-1]
				a.floats[animation.inputIdentity(link.identity)] = copy.floating
				at = link.next
			}
		}
		if original.boolean != nil {
			for at := bools.head[original.boolean]; at != 0; {
				link := bools.links[at-1]
				a.bools[animation.inputIdentity(link.identity)] = copy.boolean
				at = link.next
			}
		}
	}
}

type currentInputStateLink struct {
	identity currentKFInputIdentity
	next     int
}

type currentInputStateIndex[S comparable] struct {
	head  map[S]int
	links []currentInputStateLink
}

func indexCurrentInputStates[S comparable](states map[currentKFInputIdentity]S) currentInputStateIndex[S] {
	if len(states) == 0 {
		return currentInputStateIndex[S]{}
	}
	index := currentInputStateIndex[S]{
		head:  make(map[S]int, len(states)),
		links: make([]currentInputStateLink, 0, len(states)),
	}
	for identity, state := range states {
		index.links = append(index.links, currentInputStateLink{identity: identity, next: index.head[state]})
		index.head[state] = len(index.links)
	}
	return index
}
