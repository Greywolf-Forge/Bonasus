// SPDX-License-Identifier: MIT
package nap

func (c *currentTimeController) singleReady() bool {
	if !c.kfSingle {
		return c.loaded && c.linked
	}
	if c.record >= 0 || c.state == nil || c.life.retired {
		return false
	}
	switch c.life.kind {
	case "NiVisController":
		return c.propertyTarget == nil && c.target != nil && !c.target.replaced
	case "NiAlphaController":
		if c.target != nil {
			return false
		}
		if c.life.snapshot {
			return c.propertySnapshot != nil
		}
		return c.propertyTarget != nil && !c.propertyTarget.terminal && c.propertyTarget.material != nil
	}
	return false
}

func (m *currentActorManager) canConstructSingle(node *plotCurrentAV, ref currentUnitPropertyRef, names [5]string, input currentSequenceReference) bool {
	if node.record == nil || node.source < 0 || node == m.origin.tree.nodes[m.master] || node.effectSnapshot || node.effectLifetime == nil || node.effectLifetime.terminal {
		return false
	}
	switch names[2] {
	case "NiVisController":
		if names[1] != "" || ref.present() || input.scalar == nil || input.scalar.boolean == nil {
			return false
		}
	case "NiAlphaController":
		p := ref.physicalProperty()
		if names[1] != "NiMaterialProperty" || input.scalar == nil || input.scalar.floating == nil ||
			p == nil || p.material == nil || ref.origin != m.origin || ref.record < 0 ||
			m.origin.controls == nil || m.origin.controls.Pose == nil || m.origin.controls.Pose.materials[ref.record] != p.material {
			return false
		}
		if node.record.Type != "NiTriShape" && node.record.Type != "NiTriStrips" {
			return false
		}
		count := 0
		for _, n := range m.origin.tree.nodes {
			if n == nil || n.replaced || n.unitProperties == nil {
				continue
			}
			for _, r := range n.unitProperties.local {
				local := r.physicalProperty()
				if local == nil || local.material == nil {
					continue
				}
				if n == node {
					count++
				}
				if local.material == p.material && n != node {
					return false
				}
			}
		}
		if count != 1 {
			return false
		}
	default:
		return false
	}
	return m.uniqueSequenceObject(node, names[0], false) >= 0
}

func (m *currentActorManager) caseAlphaTarget(p *currentControllerSequence, j int, read func(*currentSequenceDescriptor, int) (string, bool, error)) (int, error) {
	d := &p.descriptors[j]
	block := &p.blocks[j]
	if d.offsets[1] == 0xffff || d.offsets[3] != 0xffff || d.offsets[4] != 0xffff ||
		block.input.value.scalar == nil || block.input.value.scalar.floating == nil {
		return -1, nil
	}
	kind, _, err := read(d, 2)
	if err != nil || kind != "NiAlphaController" {
		return -1, err
	}
	if c := block.controller.value.controller; !block.controller.value.isNull() && (c == nil || c.life.kind != kind) {
		return -1, nil
	}
	property, _, err := read(d, 1)
	if err != nil || property != "NiMaterialProperty" {
		return -1, err
	}
	text, present, err := read(d, 0)
	if err != nil || !present {
		return -1, err
	}
	id := m.uniqueSequenceName(text, true)
	if id < 0 {
		return -1, nil
	}
	node := m.origin.tree.nodes[id]
	if node.record.Name == text || node.origin != m.origin || node.unitProperties == nil {
		return -1, nil
	}

	for _, ref := range node.unitProperties.local {
		names := [5]string{node.record.Name, property, kind}
		if m.canConstructSingle(node, ref, names, block.input.value) {
			only, err := p.uniqueInput(j, text, kind, read)
			if err != nil || !only {
				return -1, err
			}
			return id, nil
		}
	}
	return -1, nil
}

func (m *currentActorManager) constructSequenceSingle(node *plotCurrentAV, ref currentUnitPropertyRef, kind string, frame *currentPhysicalSequenceBinding) (*currentTimeController, error) {
	c, err := newCurrentTimeController(kind)
	if err != nil {
		return nil, err
	}
	c.kfSingle = true
	m.physicalCandidateID(c)
	if err := m.targetPhysicalObject(c, node, ref, frame); err != nil {
		return nil, err
	}
	frame.attachedGeneric = true
	return c, nil
}

func (m *currentActorManager) completeVisibilityInputs(s *currentControllerSequence, read func(*currentSequenceDescriptor, int) (string, bool, error)) (bool, error) {
	tree := m.origin.tree
	seen := make(map[int]bool)
	for j := range s.blocks {
		block := &s.blocks[j]
		if block.input.value.isNull() {
			continue
		}
		d := &s.descriptors[j]
		kind, _, err := read(d, 2)
		if err != nil {
			return false, err
		}
		if kind != "NiVisController" {
			continue
		}
		if block.input.value.scalar == nil || block.input.value.scalar.boolean == nil ||
			d.offsets[1] != 0xffff || d.offsets[3] != 0xffff || d.offsets[4] != 0xffff {
			return false, nil
		}
		name, present, err := read(d, 0)
		if err != nil || !present || name == "" {
			return false, err
		}
		id := tree.findObject(m.master, name, true)
		if !tree.valid(id) || seen[id] {
			return false, nil
		}
		n := tree.nodes[id]
		if n.origin != m.origin || m.uniqueSequenceObject(n, name, false) != id || !m.separateGeometry(id) {
			return false, nil
		}
		seen[id] = true
	}
	return len(seen) != 0, nil
}

func (m *currentActorManager) separateGeometry(target int) bool {
	tree := m.origin.tree
	inside, outside := false, false
	var walk func(int, bool)
	walk = func(id int, child bool) {
		if !tree.valid(id) || (inside && outside) {
			return
		}
		n := tree.nodes[id]
		if n.replaced || n.origin != m.origin || n.origin.effectSockets[n.source] {
			return
		}
		child = child || id == target
		if n.geometry != nil && n.record != nil && recordLink(*n.record, "geometry-data") >= 0 {
			if child {
				inside = true
			} else {
				outside = true
			}
		}
		for _, next := range n.children {
			walk(next, child)
		}
	}
	walk(m.master, false)
	return inside && outside
}
