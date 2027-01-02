// SPDX-License-Identifier: MIT
package nap

import "errors"

func (m *currentActorManager) constructPhysical() error {
	if m == nil || m.origin == nil || !m.origin.physicalSource {
		return unsupportedCurrent("physical manager constructor requires its SOURCE/native body")
	}
	if m.constructPhase == 0 {
		m.physical = newCurrentTimeControllerBase("NiControllerManager")
		m.physical.manager = m
		m.physicalID = -1
		m.constructPhase = 1
	}
	c := m.physical
	node := m.origin.tree.nodes[m.master]
	if m.constructPhase == 1 {

		if err := m.constructTemp.Set(currentSourceRootReference{controller: c}); err != nil {
			return err
		}
		m.constructPhase = 2
	}
	if m.constructPhase == 2 {
		c.target = node
		m.constructPhase = 3
	}
	if m.constructPhase == 3 {

		if err := setCurrentController(&c.next, node.controller); err != nil {
			return err
		}
		m.constructPhase = 4
	}
	if m.constructPhase == 4 {
		if err := setCurrentAVController(node, c); err != nil {
			return err
		}
		m.constructPhase = 5
	}
	if m.constructPhase == 5 {

		if err := m.constructTemp.Clear(); err != nil {
			return err
		}
		m.constructPhase = 6
	}
	if m.constructPhase == 6 {
		m.palette = newCurrentPhysicalAVPalette(node)
		if err := m.palette.retain(); err != nil {
			return err
		}
		m.constructPhase = 7
	}
	if m.constructPhase == 7 {

		chain, err := m.controllerChain(node.source)
		if err != nil {
			return err
		}
		id := m.nextControllerID()
		if id < 0 || int64(id) > int64(1<<31-1) {
			return errors.New("physical manager handle exceeds source index range")
		}
		m.physicalID = id
		m.created[id] = currentCreatedController{owner: node.source, kind: "NiControllerManager", physical: c}
		m.controllers[id] = &currentManagedController{source: id, bank: m.currentControllerBank}
		m.chains[node.source] = append([]int32{int32(id)}, chain...)
		c.loaded, c.linked = true, true
		m.constructPhase = 8
	}
	return nil
}

func (m *currentActorManager) physicalControllerBase() (*currentTimeController, error) {
	if m == nil || m.physical == nil || m.physical.manager != m ||
		m.physical.life.terminal || m.physical.life.snapshot {
		return nil, unsupportedCurrent("manager has no live physical TimeController base")
	}
	if m.source != nil {
		if !m.source.loaded || !m.source.linked || !m.source.postLinkEntered {
			return nil, unsupportedCurrent("SOURCE manager has not reached its physical PostLink")
		}
	} else if m.native != nil {
		if !m.native.copied || !m.native.processed || !m.native.aliasesReady {
			return nil, unsupportedCurrent("native Manager has not completed its physical clone operation")
		}
	} else if m.constructPhase != 8 {
		return nil, unsupportedCurrent("manager target constructor is incomplete")
	}
	return m.physical, nil
}

func (i *CurrentImport) sampleSourceManager(id int32, at float32) (bool, error) {
	if i == nil || !i.physicalSource || id < 0 || int(id) >= len(i.rig.geometry.Walk.Records) ||
		i.rig.geometry.Walk.Records[id].Type != "NiControllerManager" {
		return false, nil
	}
	ref, err := i.ControllerReference(int(id))
	if err != nil {
		return true, err
	}
	c := ref.controller
	if c == nil || c.manager == nil || c.manager.physical != c {
		return true, unsupportedCurrent("SOURCE manager visit lacks its physical receiver")
	}
	if s := c.manager.source; s != nil && (!s.loaded || !s.linked || !s.postLinked) {
		return true, unsupportedCurrent("SOURCE manager visit precedes PostLink")
	}
	return true, c.manager.publishPhysical(at)
}

func (m *currentActorManager) publishPhysical(at float32) error {
	if m == nil || m.physical == nil || m.physical.life.terminal {
		return unsupportedCurrent("physical manager Update requires its live typed body")
	}
	if m.physical.clock.Flags&8 == 0 {
		return nil
	}
	if m.native != nil && (!m.native.copied || !m.native.processed || !m.native.aliasesReady) {
		return unsupportedCurrent("native Manager Update requires its completed clone operation")
	}
	for index := 0; index < len(m.sequences); index++ {
		sequence := m.sequences[index]
		if sequence != nil {
			if m.source != nil || m.native != nil {
				if sequence.physical == nil || sequence.physical.life.terminal {
					return unsupportedCurrent("SOURCE manager Update reached a retired Sequence")
				}
				if sequence.time.phase != 0 || sequence.detaching {
					return unsupportedCurrent("active SOURCE Sequence requires its owner-independent publication operator")
				}
				if sequence.wire.sequence == nil {
					return unsupportedCurrent("physical standalone Sequence Update lost its immutable wire")
				}
				if _, err := sequence.time.update(sequence.wire.sequence, at, true); err != nil {
					return err
				}
			} else {
				if m.actor == nil {
					return unsupportedCurrent("target manager Update requires its actual Actor")
				}
				if err := m.actor.publishSequence(sequence, at, true); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func (m *currentActorManager) destroyPhysicalMembers() error {
	if m.source != nil && (m.source.palettePendingRetain || !m.source.linkTemp.Borrow().IsNull()) {
		return unsupportedCurrent("SOURCE Manager terminal retains an interrupted owning store/local")
	}
	if m.native != nil && (m.native.palettePendingRetain || !m.native.copyTemp.Borrow().IsNull() ||
		!m.native.processTemp.Borrow().IsNull()) {
		return unsupportedCurrent("native Manager terminal retains an interrupted owning store/local")
	}
	if m.activeVector.pending != nil {
		return unsupportedCurrent("Manager terminal retains an interrupted active-vector caller")
	}
	if m.terminalPhase == 0 {
		for m.terminalIndex < len(m.sequenceOwners) {
			index := m.terminalIndex
			if slot := m.sequenceOwners[index]; slot != nil {
				if err := slot.Clear(); err != nil {
					return err
				}
			}
			if index < len(m.sequences) {
				m.sequences[index] = nil
			}
			m.terminalIndex++
		}
		m.sequences = m.sequences[:0]
		m.activeVector.count = 0
		m.terminalPhase = 1
	}
	if m.terminalPhase == 1 {
		if err := m.palette.release(); err != nil {
			return err
		}
		m.terminalPhase = 2
	}
	if m.terminalPhase == 2 {
		if err := m.activeVector.releaseBacking(); err != nil {
			return err
		}

		clear(m.sequenceNames)
		m.sequenceNames = nil
		m.sequenceOwners = nil
		m.terminalPhase = 3
	}
	return nil
}

func (a *CurrentActor) constructPhysicalActor() error {
	m := a.currentActorManager
	if a.physicalConstruction == 0 {
		if err := m.constructPhysical(); err != nil {
			return err
		}
		a.physicalConstruction = 1
	}
	if a.physicalConstruction == 1 {

		if err := a.physicalBody.Set(CurrentAVReference{node: m.origin.tree.nodes[m.body]}); err != nil {
			return err
		}
		a.physicalConstruction = 2
	}
	if a.physicalConstruction == 2 {
		if err := a.physicalManager.Set(CurrentControllerReference{controller: m.physical}); err != nil {
			return err
		}
		a.physicalConstruction = 3
	}
	if a.physicalConstruction == 3 {
		reference, err := m.bodyReference()
		if err != nil {
			return err
		}
		if !reference.isNull() {
			ref, err := reference.borrowPhysical()
			if err != nil {
				return err
			}
			if err := a.physicalReference.Set(ref); err != nil {
				return err
			}
		}
		a.reference = reference
		a.physicalConstruction = 4
	}
	return nil
}
