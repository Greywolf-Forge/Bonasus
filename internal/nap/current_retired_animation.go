// SPDX-License-Identifier: MIT
package nap

type retiredSet[T any] map[*T]bool

func (s *retiredSet[T]) visit(p *T) bool {
	if p == nil || (*s)[p] {
		return false
	}
	if *s == nil {
		*s = make(retiredSet[T])
	}
	(*s)[p] = true
	return true
}

func (c *retiredClosure) actor(a *CurrentActor) {
	if !c.actors.visit(a) {
		return
	}
	if a.physicalRebind != nil || a.selectStores != nil || a.terminal && !a.retired ||
		a.physicalCtorPhase != 0 && (a.physicalCtorPhase != 3 || a.physicalConstruction != 4) {
		c.interrupted = true
		return
	}
	c.origin(a.physicalKFMOrigin)
	c.member(a.physicalBody.node)
	c.origin(a.reference.origin)
	c.controller(a.reference.physical)
	c.controller(a.physicalManager.controller)
	c.controller(a.physicalReference.controller)
	c.manager(a.currentActorManager)
	c.sequence(&a.currentActorSequence)
	for _, first := range a.loaded.buckets {
		for n := first; n != nil; n = n.next {
			c.sequence(n.sequence)
		}
	}
}

func (c *retiredClosure) manager(m *currentActorManager) {
	if !c.managers.visit(m) {
		return
	}
	if m.pendingAdd != nil || m.pendingRemove != nil || !m.constructTemp.value.isNull() ||
		m.activeVector.pending != nil || m.activeVector.retiring {
		c.interrupted = true
		return
	}
	c.actor(m.actor)
	c.bank(m.currentControllerBank)
	c.controller(m.physical)

	if p := m.palette; p != nil {
		c.member(p.scene)
		for _, head := range p.buckets {
			for e := head; e != nil; e = e.next {
				c.member(e.value)
			}
		}
	}
	for _, s := range m.sequences {
		c.sequence(s)
	}
	for _, slot := range m.activeVector.cells {
		if s := slot.slot.value.sequence; s != nil {
			c.sequence(&s.currentActorSequence)
		}
	}
}

func (c *retiredClosure) sequence(s *currentActorSequence) {
	if !c.sequences.visit(s) {
		return
	}
	c.manager(s.manager)
	c.sequence(s.link)
	for _, b := range s.bindings {
		c.producer(b.producer)
	}
	for _, a := range s.attachments {
		c.producer(a.producer)
	}
	if p := s.physical; p != nil {
		if p.binding != nil && !p.binding.done {
			c.interrupted = true
			return
		}
		if ref := p.reference; ref != nil {
			c.sequence(&ref.currentActorSequence)
		}
		for _, b := range p.blocks {
			c.controller(b.controller.value.controller)
			c.lookAt(b.input.value.interpolator)
		}
	}
}

func (c *retiredClosure) bank(b *currentControllerBank) {
	if !c.banks.visit(b) {
		return
	}
	c.origin(b.origin)
	for _, p := range b.controllers {
		c.producer(p)
	}
	for _, v := range b.created {
		c.controller(v.physical)
	}
}

func (c *retiredClosure) producer(p *currentManagedController) {
	if p == nil {
		return
	}
	c.bank(p.bank)
	c.controller(p.physical)
	if p.bank != nil && p.bank.origin != nil && p.bank.origin.tree == c.tree {
		for _, target := range p.targets {
			c.object(target.object)
		}
	}
}

func (c *retiredClosure) lookAt(input *currentTransformInterpolator) {
	if input != nil && input.lookAt != nil {
		c.member(input.lookAt.aim)
	}
}

func (c *retiredClosure) controller(v *currentTimeController) {
	for ; c.controllers.visit(v); v = v.next {
		c.manager(v.manager)
		c.member(v.target)
		c.lookAt(v.input)
		if a := v.legacyLookAt; a != nil {
			c.member(a.aim)
		}
		if b := v.singleBlend; b != nil {
			c.lookAt(b.cached)
			for _, slot := range b.slots {
				c.lookAt(slot.physicalInput.value.interpolator)
			}
		}
		if v.multi != nil {
			for _, target := range v.multi.targets {
				c.member(target)
			}
		}
		if b := v.boneLOD; b != nil && b.state != nil {
			for _, row := range b.state.nodes.slots {
				for _, node := range row {
					c.member(node)
				}
			}
			for _, row := range b.state.shapes.slots {
				for _, pair := range row {
					c.member(pair.shape)
				}
			}
			for _, node := range b.state.tail {
				c.member(node)
			}
		}
	}
}
