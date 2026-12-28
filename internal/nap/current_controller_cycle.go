// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"
)

func (s *CurrentTree) SetControllerCycle(root int, cycle uint16) error {
	if s == nil || !s.valid(root) || cycle > 3 {
		return errors.New("CURRENT cycle setter has an invalid owner/value")
	}
	copied := make(map[*InlinePlayback]bool)
	physicalChain := func(origin *CurrentImport, head *currentTimeController) error {
		seen := make(map[*currentTimeController]bool)
		for c := head; c != nil; c = c.next {
			if seen[c] {
				return errors.New("CURRENT cycle setter reached a physical controller cycle")
			}
			seen[c] = true
			if c.life.snapshot || c.life.terminal || c.life.retired {
				return unsupportedCurrent("set controller cycle: controller header is missing or immutable")
			}
			if origin != nil && origin.tree != s {
				return errors.New("CURRENT cycle setter reached a foreign controller")
			}

			c.clock.Flags = c.clock.Flags&0xfff9 | cycle<<1
			mirrorCurrentControllerFlags(origin, c, 6, cycle<<1, copied)
		}
		return nil
	}
	store := func(origin *CurrentImport, id int32) error {
		if origin == nil || origin.tree != s {
			return errors.New("CURRENT cycle setter reached a foreign controller")
		}
		if origin.managed != nil {
			return unsupportedCurrent("set controller cycle: managed controller has no writable flags")
		}
		if control := origin.lightControls[id]; control != nil {
			control.channel.clock.Flags = control.channel.clock.Flags&0xfff9 | cycle<<1
			return nil
		}
		p := origin.controls
		if p != nil && p.source != nil {
			for index, channel := range p.source.channels {
				if channel.controller != id {
					continue
				}
				ownCurrentControllerChannels(p, copied)
				clock := &p.source.channels[index].clock
				clock.Flags = clock.Flags&0xfff9 | cycle<<1
				return nil
			}
		}
		return unsupportedCurrent("set controller cycle: controller #%d lost its clock", id)
	}
	chain := func(origin *CurrentImport, record *NIFRecordRange, owner int) error {
		if record == nil {
			return errors.New("CURRENT cycle setter lacks its physical owner header")
		}
		if origin == nil {
			if recordLink(*record, "controller") != -1 {
				return errors.New("generated CURRENT controller lacks its retained owner")
			}
			return nil
		}
		if origin.rig == nil || origin.rig.geometry == nil {
			return errors.New("CURRENT cycle setter lacks its retained source namespace")
		}
		records := origin.rig.geometry.Walk.Records
		seen := make(map[int32]bool)
		for id := recordLink(*record, "controller"); id != -1; {
			if id < 0 || int(id) >= len(records) || seen[id] {
				return errors.New("CURRENT cycle setter reached a broken controller chain")
			}
			seen[id] = true
			clock := currentControllerClock(&records[id])
			if clock == nil || clock.Target != int32(owner) {
				return unsupportedCurrent("set controller cycle: controller #%d has no live header", id)
			}
			if err := store(origin, id); err != nil {
				return err
			}
			id = recordLink(records[id], "next")
		}
		return nil
	}
	active := make(map[int]bool)
	var visit func(int) error
	visit = func(id int) error {
		if !s.valid(id) || active[id] {
			return errors.New("CURRENT cycle setter reached a broken AV graph")
		}
		active[id] = true
		defer delete(active, id)
		n := s.nodes[id]
		if n.replaced {
			return unsupportedCurrent("set controller cycle: replacement has no controller headers")
		}
		for _, child := range n.children {
			if child >= 0 {
				if err := visit(child); err != nil {
					return err
				}
			}
		}
		properties, err := n.unitLocalProperties()
		if err != nil {
			return err
		}
		for _, ref := range properties.local {
			if ref.controllerObserved {
				return unsupportedCurrent("set controller cycle: cannot mutate a snapshot of a property controller")
			}
			if p := ref.physicalProperty(); p != nil {
				if p.terminal || p.retired || (!p.controllerLinked && (p.controller != nil || (p.baseLinked && p.controllerRef != -1))) {
					return unsupportedCurrent("set controller cycle: property has no controller list")
				}
				if err := physicalChain(ref.origin, p.controller); err != nil {
					return err
				}
				continue
			}
			if ref.origin != nil && ref.origin.physicalSource {
				return unsupportedCurrent("set controller cycle: property header is missing")
			}
			if ref.generated != nil {
				continue
			}
			if ref.origin == nil || ref.origin.rig == nil {
				return errors.New("CURRENT cycle setter has a foreign property")
			}
			if _, err := ref.kind(); err != nil {
				return err
			}
			if err := chain(ref.origin, &ref.origin.rig.geometry.Walk.Records[ref.record], int(ref.record)); err != nil {
				return err
			}
		}
		if (n.origin != nil && n.origin.physicalSource) || n.controller != nil || (n.effectLifetime != nil && n.effectLifetime.controllerLinked) {
			life := n.effectLifetime
			if n.effectSnapshot || life == nil || life.terminal || life.retired {
				return unsupportedCurrent("set controller cycle: scene node is missing or retired")
			}
			if !life.controllerLinked && (n.controller != nil || n.record == nil || recordLink(*n.record, "controller") != -1) {
				return unsupportedCurrent("set controller cycle: scene node has no controller list")
			}
			return physicalChain(n.origin, n.controller)
		}
		return chain(n.origin, n.record, n.source)
	}
	return visit(root)
}

func ownCurrentControllerChannels(p *InlinePlayback, copied map[*InlinePlayback]bool) {
	if copied[p] {
		return
	}
	owned := *p.source
	owned.channels = slices.Clone(p.source.channels)
	p.source = &owned
	copied[p] = true
}

func mirrorCurrentControllerFlags(origin *CurrentImport, c *currentTimeController, clear, set uint16, copied map[*InlinePlayback]bool) {
	if origin == nil {
		return
	}
	for _, control := range origin.lightControls {
		if control != nil && control.channel.physicalController == c {
			control.channel.clock.Flags = control.channel.clock.Flags&^clear | set
		}
	}
	if p := origin.controls; p != nil && p.source != nil {
		for index, channel := range p.source.channels {
			if channel.physicalController == c {
				ownCurrentControllerChannels(p, copied)
				clock := &p.source.channels[index].clock
				clock.Flags = clock.Flags&^clear | set
			}
		}
	}
}
