// SPDX-License-Identifier: MIT
package nap

func (c *nativeInlineCopy) aliasNativeManager(m *currentActorManager) error {
	if c.target == nil {
		if len(m.sequences) == 0 && m.physical.target == nil {
			return nil
		}
		return unsupportedCurrent("native Manager execution view lacks its actual copied import")
	}
	origin := c.target
	m.currentControllerBank = currentControllerBankForImport(origin)
	origin.managed = m.currentControllerBank
	m.body, m.physicalID = origin.root, m.physical.record
	m.master = -1
	if m.physical.target != nil {
		var err error
		m.master, err = m.nativeObject(m.physical.target)
		if err != nil {
			return err
		}
	}
	if len(m.sequences) != 0 && m.master < 0 {
		return unsupportedCurrent("native Manager execution view has no mapped physical Target")
	}

	for _, id := range origin.occurrences {
		if !origin.tree.valid(id) {
			continue
		}
		node := origin.tree.nodes[id]
		if node == nil || node.origin != origin {
			continue
		}
		if err := m.aliasNativeChain(node.source, node.controller); err != nil {
			return err
		}
		if node.unitProperties != nil {
			for _, ref := range node.unitProperties.local {
				if property := ref.physicalProperty(); property != nil {
					if err := m.aliasNativeChain(int(ref.record), property.controller); err != nil {
						return err
					}
				}
			}
		}
	}
	for _, sequence := range m.sequences {
		if sequence == nil {
			continue
		}
		if err := m.aliasNativeSequence(sequence); err != nil {
			return err
		}
	}
	return nil
}

func (m *currentActorManager) nativeObject(node *plotCurrentAV) (int, error) {
	if m.currentControllerBank == nil || m.origin == nil || node == nil || node.origin != m.origin ||
		node.occurrence < 0 || node.occurrence >= len(m.origin.occurrences) {
		return -1, unsupportedCurrent("native Manager view reached an AV outside its actual import")
	}
	id := m.origin.occurrences[node.occurrence]
	if !m.origin.tree.valid(id) || m.origin.tree.nodes[id] != node || node.replaced ||
		node.effectLifetime == nil || node.effectLifetime.terminal {
		return -1, unsupportedCurrent("native Manager AV view lost its live physical occurrence")
	}
	return id, nil
}

func (m *currentActorManager) aliasNativeChain(owner int, head *currentTimeController) error {
	chain := make([]int32, 0)
	seen := make(map[*currentTimeController]bool)
	for controller := head; controller != nil; controller = controller.next {
		if seen[controller] || controller.life.terminal {
			return unsupportedCurrent("native Manager view reached an invalid physical controller chain")
		}
		seen[controller] = true
		id, err := m.nativeControllerHandle(controller, owner)
		if err != nil {
			return err
		}
		chain = append(chain, int32(id))
	}
	m.chains[owner] = chain
	return nil
}

func (m *currentActorManager) nativeControllerHandle(controller *currentTimeController, owner int) (int, error) {
	if id, err := m.physicalControllerHandle(controller); err == nil {
		return id, nil
	}
	for id, created := range m.created {
		if created.physical == controller {
			return id, nil
		}
	}
	return m.borrowControllerHandle(controller, owner)
}

func (m *currentActorManager) aliasNativeSequence(s *currentActorSequence) error {
	p := s.physical
	if p == nil || p.life.terminal || len(p.blocks) != int(p.count) || len(p.descriptors) != len(p.blocks) ||
		s.wire.file == nil || s.wire.sequence == nil {
		return unsupportedCurrent("native Sequence view lacks its completed physical arrays/provenance")
	}

	s.clip = &Clip{rig: m.origin.rig, source: s.wire.file, sequence: s.wire.sequence,
		master: m.origin.tree.nodes[m.master].source, currentInputs: true,
		bindings: make([]trackBinding, len(p.blocks)), blockNames: make([][5]string, len(p.blocks))}
	s.bindings = make([]currentSequenceBinding, len(p.blocks))
	for j := range p.blocks {
		block, track := &p.blocks[j], &s.clip.bindings[j]
		track.physicalInput = block.input.value
		track.sourceInput = currentKFInputIdentity{file: s.wire.file, record: -1}
		s.bindings[j] = currentSequenceBinding{controller: -1, target: -1, track: track, source: track,
			slot: block.blendIndex, unbound: true}
		if block.input.value.isNull() {
			continue
		}
		for k := range s.clip.blockNames[j] {
			name, _, err := linkedPhysicalSequenceDescriptorString(&p.descriptors[j], k)
			if err != nil {
				return err
			}
			s.clip.blockNames[j][k] = name
		}
		names := s.clip.blockNames[j]
		track.targetName, track.propertyKind, track.controllerKind, track.controllerID = names[0], names[1], names[2], names[3]
		switch {
		case block.input.value.interpolator != nil:
			input := block.input.value.interpolator
			track.sourceInput.record, track.sourceInput.physical = int32(input.record), input
			if err := prepareNativeSequenceTransform(track); err != nil {
				return err
			}
		case block.input.value.scalar != nil:
			input := block.input.value.scalar
			track.sourceInput.record, track.sourceInput.scalar = int32(input.record), input
			if boolTransform, err := currentSequenceBoolTransform(block, track); err != nil {
				return err
			} else if !boolTransform {
				if err := preparePhysicalSequenceScalar(track, true); err != nil {
					return err
				}
			}
		case block.input.value.point3 != nil:
			input := block.input.value.point3
			track.sourceInput.record, track.sourceInput.point3 = int32(input.record), input
			if err := preparePhysicalSequencePoint3(track); err != nil {
				return err
			}
		default:
			return unsupportedCurrent("native Sequence view lacks its qualified physical input")
		}
		controller := block.controller.value.controller
		if controller == nil {
			if !block.controller.value.isNull() || block.blend != nil {
				return unsupportedCurrent("native Sequence view lost its typed controller/Blend identity")
			}
			continue
		}
		var id int
		var err error
		if !controller.recordOwner.IsNull() && controller.recordOwner != m.origin.Identity() {

			if controller.record < 0 || !controller.loaded || !controller.linked || controller.life.references == 0 ||
				controller.life.terminal || controller.life.retired || controller.life.snapshot {
				return unsupportedCurrent("native Sequence retained an invalid source controller")
			}
			id = m.physicalCandidateID(controller)
		} else {
			id, err = m.physicalControllerHandle(controller)
			if err != nil {
				return err
			}
		}
		s.bindings[j].controller = id
		s.bindings[j].controllerRetained = true
		if block.blend == nil {
			continue
		}
		var producer *currentManagedController
		target := 0
		if controller.multi != nil {
			target = -1
			for k, blend := range controller.multi.blends {
				if blend == block.blend {
					target = k
					break
				}
			}
			if target < 0 {
				return unsupportedCurrent("native Sequence borrowed Blend is outside its actual Multi")
			}
			producer, err = m.physicalMultiProducer(controller)
		} else {
			owned := controller.singleBlend
			want := currentPhysicalSingleBlendType(controller.life.kind)
			if controller.life.kind == "NiPSysEmitterCtlr" {

				if controller.visibilityBlend == block.blend {
					if controller.singleBlend == block.blend {
						return unsupportedCurrent("native Sequence Emitter has ambiguous owned Blend identity")
					}
					target, owned = 1, controller.visibilityBlend
				}
				want = currentPhysicalEmitterBlendType(target)
			}
			if owned != block.blend || want == "" {
				return unsupportedCurrent("native Sequence Single view disagrees with its actual owned Blend")
			}
			object := -1
			if controller.target != nil {
				object, err = m.nativeObject(controller.target)
			}
			if err == nil && controller.propertyTarget != nil {
				object = -1
				for _, candidate := range m.origin.occurrences {
					if !m.origin.tree.valid(candidate) {
						continue
					}
					node := m.origin.tree.nodes[candidate]
					if node.unitProperties == nil {
						continue
					}
					for _, ref := range node.unitProperties.local {
						if ref.physicalProperty() == controller.propertyTarget {
							object = candidate
							break
						}
					}
					if object >= 0 {
						break
					}
				}
				if object < 0 {
					return unsupportedCurrent("native Sequence Single property Target is outside its import")
				}
			}
			if err == nil {
				producer, err = m.physicalSingleProducer(controller, id, object, target, block.blend, track)
			}
		}
		if err != nil {
			return err
		}
		producer.targets[target].track = track
		s.bindings[j] = currentSequenceBinding{controller: id, target: target, producer: producer,
			track: track, source: track, slot: block.blendIndex}
	}
	return nil
}
