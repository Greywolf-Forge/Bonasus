// SPDX-License-Identifier: MIT
package nap

import (
	"maps"
	"slices"
)

type currentActorGraphCopy struct {
	actor, source *CurrentActor
	origins       map[*CurrentImport]*CurrentImport
	animation     *currentAnimationSnapshot
	banks         map[*currentControllerBank]*currentControllerBank
	controllers   map[*currentManagedController]*currentManagedController
	sequences     map[*currentActorSequence]*currentActorSequence
}

func newCurrentActorGraphCopy(actor, source *CurrentActor, origins map[*CurrentImport]*CurrentImport, animation *currentAnimationSnapshot) *currentActorGraphCopy {
	return &currentActorGraphCopy{
		actor: actor, source: source, origins: origins, animation: animation,
		banks:       make(map[*currentControllerBank]*currentControllerBank),
		controllers: make(map[*currentManagedController]*currentManagedController),
		sequences:   make(map[*currentActorSequence]*currentActorSequence),
	}
}

func (g *currentActorGraphCopy) bankCopy(b *currentControllerBank) *currentControllerBank {
	if b == nil {
		return nil
	}
	if copy := g.banks[b]; copy != nil {
		return copy
	}
	copy := *b
	g.banks[b] = &copy
	if b.actor != nil {
		copy.actor = g.actor
	}
	if origin := g.origins[b.origin]; origin != nil {
		copy.origin = origin
		origin.managed = &copy
		if b.actor != nil && b.origin.actor == b.actor {
			origin.actor = g.actor
		}
	}
	copy.controllers = make(map[int]*currentManagedController, len(b.controllers))
	copy.removed, copy.created = maps.Clone(b.removed), maps.Clone(b.created)
	copy.chains = make(map[int][]int32, len(b.chains))
	for owner, chain := range b.chains {
		copy.chains[owner] = slices.Clone(chain)
	}
	for id, producer := range b.controllers {
		copy.controllers[id] = g.producerCopy(producer)
	}
	copy.cloneSingleCandidates(b, g.origins)
	for id, created := range copy.created {
		created.physical = g.animation.controller(b.created[id].physical)
		copy.created[id] = created
	}
	return &copy
}

func (g *currentActorGraphCopy) producerCopy(p *currentManagedController) *currentManagedController {
	if p == nil {
		return nil
	}
	if copy := g.controllers[p]; copy != nil {
		return copy
	}
	copy := *p
	g.controllers[p] = &copy
	copy.bank = g.bankCopy(p.bank)
	copy.physical = g.animation.controller(p.physical)
	copy.targets = slices.Clone(p.targets)
	for index, target := range p.targets {
		copy.targets[index].blend = g.animation.blend(target.blend)
		copy.targets[index].track = g.animation.track(target.track)
	}
	return &copy
}

func (g *currentActorGraphCopy) managerCopy(m *currentActorManager) *currentActorManager {
	if m == nil {
		return nil
	}
	if copy := g.animation.managers[m]; copy != nil && g.animation.managerGraphs[m] {
		return copy
	}
	if m.actor != nil && m.actor != g.source {
		if m.physical != nil || len(m.sequenceOwners) != 0 || m.pendingAdd != nil || m.pendingRemove != nil {
			if g.animation.issue == nil {
				g.animation.issue = unsupportedCurrent("physical sequence snapshot reached another Actor's native manager")
			}
			return nil
		}
		return m
	}
	copy := g.animation.manager(m)
	g.animation.managerGraphs[m] = true
	if m.actor != nil || !m.authored() {
		copy.actor = g.actor
	}
	copy.currentControllerBank = g.bankCopy(m.currentControllerBank)
	copy.sequences = slices.Clone(m.sequences)
	for index, s := range m.sequences {
		copy.sequences[index] = g.sequenceCopy(s)
	}
	copy.sequenceOwners = slices.Clone(m.sequenceOwners)
	for index, slot := range m.sequenceOwners {
		copy.sequenceOwners[index] = g.animation.sequenceSlot(slot)
	}
	copy.sequenceNames = maps.Clone(m.sequenceNames)
	if m.pendingAdd != nil {
		frame := *m.pendingAdd
		frame.sequence = g.sequenceCopy(m.pendingAdd.sequence)
		frame.temp.slot = g.animation.sourceSlot(m.pendingAdd.temp.slot)
		copy.pendingAdd = &frame
	}
	if m.pendingRemove != nil {
		frame := *m.pendingRemove
		frame.sequence = g.sequenceCopy(m.pendingRemove.sequence)
		frame.temp.slot = g.animation.sourceSlot(m.pendingRemove.temp.slot)
		copy.pendingRemove = &frame
	}
	return copy
}

func (g *currentActorGraphCopy) sequenceCopy(s *currentActorSequence) *currentActorSequence {
	if s == nil {
		return nil
	}
	if copy := g.sequences[s]; copy != nil {
		return copy
	}
	copy := new(currentActorSequence)
	if s.physical != nil {
		copy = &g.animation.sequence(s.physical).currentActorSequence
		if g.animation.sequenceGraphs[s.physical] {
			return copy
		}
		g.animation.sequenceGraphs[s.physical] = true
	} else if g.source != nil && s == &g.source.currentActorSequence {
		copy = &g.actor.currentActorSequence
	}
	*copy = *s
	g.sequences[s] = copy
	copy.physical = g.animation.sequence(s.physical)
	copy.physicalSource = g.animation.kfSource(s.physicalSource)
	if s.physical != nil {
		copy.clip = g.animation.clip(s.clip)
	}
	copy.bindings = slices.Clone(s.bindings)
	for index, binding := range s.bindings {
		copy.bindings[index].producer = g.producerCopy(binding.producer)
		copy.bindings[index].track = g.animation.track(binding.track)
		copy.bindings[index].source = g.animation.track(binding.source)
	}
	copy.attachments = slices.Clone(s.attachments)
	for index, attachment := range s.attachments {
		copy.attachments[index].producer = g.producerCopy(attachment.producer)
		copy.attachments[index].track = g.animation.track(attachment.track)
		copy.attachments[index].source = g.animation.track(attachment.source)
	}
	copy.manager = g.managerCopy(s.manager)
	copy.link = g.sequenceCopy(s.link)
	return copy
}
