// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
)

type currentMultiBody struct {
	origin *CurrentImport
	root   CurrentAVSlot
}

type currentMultiTarget struct {
	count      uint16
	additional uint16
	blends     []*currentBlend
	targets    []*plotCurrentAV

	reboundBody               *currentMultiBody
	deleting                  bool
	deleteRemaining           int
	blendsFreed, targetsFreed bool
}

func initializeMultiBlend(b *currentBlend) {
	*b = *newCurrentBlendBase(0, 0)
	b.slots = nil
	b.life = &currentAnimationLifetime{kind: "NiBlendTransformInterpolator"}
}

func (m *currentMultiTarget) construct(count uint16) error {
	if m == nil || m.blends != nil || m.targets != nil || m.deleting {
		return errors.New("CURRENT Multi array constructor requires fresh NULL members")
	}
	m.count = count
	if count == 0 {
		return nil
	}
	m.blends = make([]*currentBlend, int(count))

	cells := make([]currentBlend, int(count))
	for j := range m.blends {
		b := &cells[j]
		initializeMultiBlend(b)
		m.blends[j] = b
	}
	for _, b := range m.blends {
		if err := b.life.retain(); err != nil {
			return err
		}
	}
	m.targets = make([]*plotCurrentAV, int(count))
	return nil
}

func (m *currentMultiTarget) destroy() error {
	if m == nil {
		return nil
	}
	if !m.deleting {
		m.deleting, m.deleteRemaining = true, len(m.blends)
	}
	if !m.blendsFreed {
		for m.deleteRemaining > 0 {
			b := m.blends[m.deleteRemaining-1]
			if b == nil || b.life == nil || b.life.snapshot {
				return unsupportedCurrent("CURRENT Multi array delete lacks its physical embedded Blend")
			}
			b.life.terminal = true
			if !b.life.retired {
				if err := b.destroyPhysicalInputs(); err != nil {
					return err
				}
				b.life.retired = true
			}
			m.deleteRemaining--
		}
		m.blendsFreed = true
	}
	m.targetsFreed = true
	if m.reboundBody != nil {
		if err := m.reboundBody.root.Clear(); err != nil {
			return err
		}
		m.reboundBody = nil
	}
	return nil
}

func (s *currentSourceStream) loadMultiTargetController(r *kfReader, c *currentTimeController) (*KFController, error) {
	wire, err := s.loadTimeControllerBase(r, c)
	if err != nil {
		return wire, err
	}
	if r.version >= 0x0a010068 && r.version < 0x0a01006d {
		raw := r.byte()
		if r.err != nil {
			return wire, r.err
		}
		controlled := raw != 0
		wire.ManagerControlled, wire.ManagerControlledByte = &controlled, &raw
		c.clock.Flags, err = currentInterpControllerLoadFlags(r.version, c.clock.Flags, &raw)
		if err != nil {
			return wire, err
		}
	}
	count := r.half()
	if r.err != nil {
		return wire, r.err
	}
	if err = c.multi.construct(count); err != nil {
		return wire, err
	}
	for j := 0; j < int(count); j++ {
		id := r.refRole(fmt.Sprintf("extra-target[%d]", j))
		if r.err != nil {
			return wire, r.err
		}
		if id >= 0 {
			target := s.records[id].av
			if target == nil {
				return wire, unsupportedCurrent("SOURCE Multi target %d has no physical AV receiver", id)
			}
			c.multi.targets[j] = target
		}
	}
	*c.state = newInlineState(c.clock)
	return wire, nil
}

func sampleCurrentMultiBlend(blend *currentBlend, target func() *plotCurrentAV, caller float32, out *KFTransform,
	sample func(*trackBinding, float32, *plotCurrentAV, *KFTransform) (bool, error)) error {
	node := target()
	if node == nil || node.flags&2 == 0 {
		return nil
	}
	if node.effectLifetime != nil && node.effectLifetime.terminal {
		return nil
	}
	if blend == nil || blend.life != nil && blend.life.terminal {
		return unsupportedCurrent("CURRENT Multi Update lacks a live embedded Blend")
	}
	if out == nil || sample == nil {
		return errors.New("CURRENT Multi Update lacks its caller output or sampler")
	}

	valid, err := blend.updateTransform(caller, out, func(track *trackBinding, at float32, out *KFTransform) (bool, error) {
		return sample(track, at, node, out)
	})
	raw := out
	if err != nil || !valid {
		return err
	}

	for component := 0; component < 3; component++ {
		value := currentBlendInvalidTransform()
		switch component {
		case 0:
			if raw.Translation[0] == currentBlendUnset {
				continue
			}
			value.Translation = raw.Translation
		case 1:
			if raw.Rotation[1] == currentBlendUnset {
				continue
			}
			value.Rotation = raw.Rotation
		case 2:
			if raw.Scale == currentBlendUnset {
				continue
			}
			value.Scale = raw.Scale
		}
		node = target()
		if node == nil {
			return unsupportedCurrent("CURRENT Multi target became NULL after Blend Update")
		}
		pose := PoseNode{Local: rawPlotTransform(node.local)}
		if err = applyRawTransform(&pose, value); err != nil {
			return err
		}
		node.local = cityTRS(&pose.Local)
	}
	return nil
}

func (i *CurrentImport) samplePhysicalMultiTarget(id int32, at float32) (bool, error) {
	var c *currentTimeController
	constructed := false
	if i.managed != nil {
		if made, ok := i.managed.created[int(id)]; ok && made.kind == "NiMultiTargetTransformController" {
			c, constructed = made.physical, true
			if c == nil {
				if i.physicalSource {
					return true, unsupportedCurrent("CURRENT created Multi lacks its physical allocation")
				}
				return false, nil
			}
		}
	}
	if c == nil {
		records := i.rig.geometry.Walk.Records
		if id < 0 || int(id) >= len(records) || records[id].Type != "NiMultiTargetTransformController" {
			return false, nil
		}
		ref, err := i.ControllerReference(int(id))
		if err != nil {
			if i.physicalSource {
				return true, err
			}
			return false, nil
		}
		c = ref.controller
	}
	if c.life.terminal || c.life.kind != "NiMultiTargetTransformController" || c.multi == nil ||
		(!constructed && (!c.loaded || !c.linked)) {
		return true, unsupportedCurrent("CURRENT Multi Update requires its live constructed or loaded/linked controller")
	}
	m := c.multi
	if len(m.blends) != int(m.count) || len(m.targets) != int(m.count) {
		return true, errors.New("CURRENT Multi Update lost its fixed physical arrays")
	}

	out := currentLegacyUnsetTransform()
	for j := 0; j < int(m.count); j++ {
		if err := sampleCurrentMultiBlend(m.blends[j], func() *plotCurrentAV { return m.targets[j] }, at, &out,
			samplePhysicalSequenceTransformAtOwnerInto); err != nil {
			return true, err
		}
	}
	return true, nil
}
