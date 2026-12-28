// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"
)

type currentActorManager struct {
	source         *currentManagerSource
	native         *currentNativeManagerState
	activeVector   currentManagerActiveVector
	cumulative     bool
	physical       *currentTimeController
	physicalID     int
	constructPhase uint8
	constructTemp  currentSourceRootSlot
	terminalPhase  uint8
	terminalIndex  int
	palette        *currentPhysicalAVPalette
	*currentControllerBank
	actor          *CurrentActor
	body, master   int
	sequences      []*currentActorSequence
	sequenceOwners []*CurrentControllerSequenceSlot
	sequenceNames  map[string]int
	pendingAdd     *currentManagerAdoption
	pendingRemove  *currentManagerRemoval
}

type currentControllerBank struct {
	actor       *CurrentActor
	origin      *CurrentImport
	controllers map[int]*currentManagedController
	removed     map[int]bool
	chains      map[int][]int32
	created     map[int]currentCreatedController
	candidates  map[currentKFControllerIdentity]int
	nextID      int
}

func (a *CurrentActor) newCurrentManager(origin *CurrentImport, body, master int) *currentActorManager {
	bank := currentControllerBankForImport(origin)
	bank.actor = a
	return &currentActorManager{currentControllerBank: bank, actor: a, body: body, master: master}
}

func currentControllerBankForImport(origin *CurrentImport) *currentControllerBank {
	if origin.managed != nil {
		return origin.managed
	}
	return &currentControllerBank{origin: origin,
		controllers: make(map[int]*currentManagedController), removed: make(map[int]bool),
		chains: make(map[int][]int32), created: make(map[int]currentCreatedController)}
}

func (b *currentControllerBank) nextControllerID() int {
	if b.nextID < len(b.origin.rig.geometry.Walk.Records) {
		b.nextID = len(b.origin.rig.geometry.Walk.Records)
	}
	for b.controllers[b.nextID] != nil {
		b.nextID++
	}
	id := b.nextID
	b.nextID++
	return id
}

func (m *currentActorManager) removeSequence(sequence *currentActorSequence) (bool, error) {
	if sequence.physical != nil {
		return m.removePhysicalSequence(sequence)
	}
	for index, candidate := range m.sequences {
		if candidate != sequence {
			continue
		}
		m.sequences[index] = nil
		if index == len(m.sequences)-1 {
			m.sequences = m.sequences[:index]
		}
		if err := sequence.unbind(); err != nil {
			return false, err
		}
		sequence.manager = nil
		return true, nil
	}
	return false, nil
}

func (m *currentActorManager) addSequence(sequence *currentActorSequence, bind func(*currentActorSequence) error) (bool, error) {
	if sequence.physical != nil {
		return m.addPhysicalSequence(sequence, bind)
	}
	if sequence.manager != nil {
		return false, nil
	}
	sequence.manager = m
	if err := bind(sequence); err != nil {
		sequence.manager = nil
		return false, err
	}
	index := 0
	for index < len(m.sequences) && m.sequences[index] != nil {
		index++
	}
	if index == len(m.sequences) {
		if len(m.sequences) >= math.MaxUint16 {
			sequence.manager = nil
			return false, unsupportedCurrent("CURRENT manager array exceeds native uint16 slots")
		}
		m.sequences = append(m.sequences, sequence)
	} else {
		m.sequences[index] = sequence
	}
	return true, nil
}

func (a *CurrentActor) sampleControllerAt(id int32, caller float32) (bool, error) {
	return a.currentControllerBank.sampleControllerAt(id, caller)
}

func (a *CurrentActor) sequenceBindingBlend(binding currentSequenceBinding) (*currentBlend, error) {
	producer := binding.producer
	if producer == nil {

		return a.bindingBlend(binding.controller, binding.target)
	}
	if binding.target < 0 || binding.target >= len(producer.targets) || producer.targets[binding.target].blend == nil {
		return nil, errors.New("CURRENT sequence lost its physical producer binding")
	}
	return producer.targets[binding.target].blend, nil
}

func (m *currentActorManager) savedController(sequence *currentActorSequence, source *trackBinding) *currentManagedController {
	for _, binding := range sequence.bindings {
		original := binding.source
		if original == nil {
			original = binding.track
		}
		if original == source {
			return binding.producer
		}
	}
	return nil
}

func (m *currentActorManager) restoreControllerTarget(sequence *currentActorSequence, source *trackBinding, owner, object int, track *trackBinding) (*currentManagedController, error) {
	return m.retargetController(m.savedController(sequence, source), owner, object, track)
}

func (m *currentActorManager) retargetController(producer *currentManagedController, owner, object int, track *trackBinding) (*currentManagedController, error) {
	if producer == nil {
		return nil, nil
	}
	old := producer.bank
	if old == nil || old.actor != m.actor || old.origin.tree != m.origin.tree {
		return nil, unsupportedCurrent("CURRENT retained controller lacks its actual physical owner")
	}
	kind := old.controllerKind(int32(producer.source))
	if kind != track.controllerKind || producer.multi {
		return nil, unsupportedCurrent("CURRENT retained %s target operation requires its typed controller", kind)
	}

	if kind != "NiGeomMorpherController" && len(producer.targets) != 1 {
		return nil, unsupportedCurrent("CURRENT retained %s has no admitted single input", kind)
	}
	oldID := producer.source
	made, created := old.created[oldID]
	switch kind {
	case "NiVisController", "NiAlphaController", "NiMaterialColorController", "NiTextureTransformController":
		if !created || made.single == nil {
			return nil, unsupportedCurrent("CURRENT retained %s requires its loaded-controller transfer receiver", kind)
		}
	case "NiGeomMorpherController":
		if !created || made.morph == nil {
			return nil, unsupportedCurrent("CURRENT retained Morph requires its loaded-controller transfer receiver")
		}
	}
	oldOwner := -1
	if created {
		oldOwner = made.owner
	}
	if oldOwner < 0 {
		records := old.origin.rig.geometry.Walk.Records
		if oldID < 0 || oldID >= len(records) {
			return nil, errors.New("CURRENT retained controller has no source target")
		}
		oldOwner = int(recordLink(records[oldID], "target"))
	}
	if oldOwner >= 0 {
		if _, err := old.controllerChain(oldOwner); err != nil {
			return nil, err
		}
		old.detachController(oldOwner, int32(oldID))
	}
	if _, err := m.controllerChain(owner); err != nil {
		return nil, err
	}
	id := oldID
	if old != m.currentControllerBank {
		delete(old.controllers, oldID)
		id = m.nextControllerID()
		producer.source, producer.bank = id, m.currentControllerBank
	}
	m.controllers[id] = producer
	made.owner, made.kind = owner, kind
	m.created[id] = made
	if old != m.currentControllerBank {
		delete(old.created, oldID)
		for key, candidate := range old.candidates {
			if candidate != oldID {
				continue
			}
			if m.candidates == nil {
				m.candidates = make(map[currentKFControllerIdentity]int)
			}
			m.candidates[key] = id
			delete(old.candidates, key)
		}
	}
	delete(m.removed, id)
	m.chains[owner] = append([]int32{int32(id)}, m.chains[owner]...)
	for index := range producer.targets {
		producer.targets[index].object = object
	}
	if kind != "NiGeomMorpherController" {
		producer.targets[0].track = track
	}
	if err := m.targetSingleTexture(made.single, owner, object); err != nil {
		return nil, err
	}
	return producer, nil
}

func (m *currentActorManager) candidateController(key currentKFControllerIdentity) (*currentManagedController, error) {
	var found *currentManagedController
	visit := func(bank *currentControllerBank) error {
		if bank == nil || bank.actor != m.actor {
			return nil
		}
		id, ok := bank.candidates[key]
		if !ok {
			return nil
		}
		producer := bank.controllers[id]
		if producer == nil || producer.bank != bank {
			return errors.New("CURRENT candidate lost its physical controller bank")
		}
		if found != nil && found != producer {
			return errors.New("CURRENT candidate has conflicting physical controllers")
		}
		found = producer
		return nil
	}
	if err := visit(m.currentControllerBank); err != nil {
		return nil, err
	}
	for _, origin := range m.origin.tree.imports {
		if origin.managed == m.currentControllerBank {
			continue
		}
		if err := visit(origin.managed); err != nil {
			return nil, err
		}
	}
	return found, nil
}
