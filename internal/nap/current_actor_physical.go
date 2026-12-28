// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

var errCurrentSequenceBindRefused = errors.New("physical Sequence binding declined")

type currentManagerAdoption struct {
	sequence *currentActorSequence
	phase    uint8
	index    int
	temp     CurrentControllerSequenceSlot
}
type currentManagerRemoval struct {
	sequence *currentActorSequence
	phase    uint8
	index    int
	temp     CurrentControllerSequenceSlot
}

func (s *currentActorSequence) timingDefinition() *KFSequence {
	if p := s.physical; p != nil {
		return &KFSequence{
			Weight: p.time.weight, Frequency: p.frequency,
			Start: p.start, Stop: p.stop, Cycle: p.cycle,
		}
	}
	return s.clip.sequence
}

func validatePhysicalActorBodyRoot(origin *CurrentImport, root int) error {
	if origin == nil || origin.tree == nil || !origin.tree.valid(root) {
		return errors.New("physical Actor requires its reached body")
	}
	n := origin.tree.nodes[root]
	if err := (CurrentAVReference{node: n}).live(); err != nil {
		return err
	}
	if n.effectLifetime == nil || n.effectLifetime.terminal {
		return unsupportedCurrent("physical Actor has no live owning body allocation")
	}
	if n.origin == origin {
		return nil
	}
	if !origin.physicalSource || n.origin != nil || n.record.Type != "NiSwitchNode" ||
		n.switchState == nil || n.effectLifetime.namespace != origin.tree {
		return unsupportedCurrent("physical Actor BODY is neither its SOURCE nor the actual constructed Switch")
	}
	return nil
}

func validatePhysicalActorBody(origin *CurrentImport, root, master int) error {
	if err := validatePhysicalActorBodyRoot(origin, root); err != nil {
		return err
	}
	if !origin.tree.valid(master) {
		return errors.New("physical Actor requires its reached master")
	}
	n := origin.tree.nodes[master]
	if n.origin != origin || n.replaced || n.effectSnapshot || n.effectLifetime == nil ||
		n.effectLifetime.terminal || n.effectLifetime.retired {
		return unsupportedCurrent("physical Actor has no live SOURCE animation master")
	}
	return nil
}

func (a *CurrentActor) LoadCurrentSequence(id uint16, source *CurrentKFSource) (bool, error) {
	if source != nil && source.pending != nil {
		return false, unsupportedCurrent("physical Sequence adoption cannot consume an interrupted KF acquisition")
	}
	if source == nil || source.BorrowSequence().IsNull() {
		return false, nil
	}
	if a == nil || a.currentActorManager == nil || a.origin == nil || !a.origin.physicalSource {
		return false, unsupportedCurrent("physical Sequence requires the existing SOURCE Actor manager")
	}
	if a.terminal || a.currentActorManager.physical == nil || a.currentActorManager.physical.life.snapshot || a.physicalConstruction != 4 {
		return false, unsupportedCurrent("physical Sequence adoption requires its live completed Actor constructor")
	}
	if id >= CurrentNoSequence {
		return false, fmt.Errorf("CURRENT sequence ID %d is a native sentinel", id)
	}
	if err := a.requireKFMAction(id); err != nil {
		return false, err
	}
	p := source.BorrowSequence().sequence
	if p.life.snapshot || p.life.terminal || !p.loaded || !p.linked || !p.postLinked {
		return false, unsupportedCurrent("physical Sequence adoption requires its live completed SOURCE allocation")
	}
	if source.File == nil || source.Sequence == nil || uint64(source.RootIndex) >= uint64(len(source.File.Roots)) {
		return false, errors.New("physical Sequence lost its acquisition provenance")
	}
	record := source.File.Roots[source.RootIndex]
	if record < 0 || int(record) >= len(source.File.Records) || source.File.Records[record].Sequence != source.Sequence || int(record) != p.record {
		return false, errors.New("physical Sequence metadata does not identify its selected allocation")
	}
	s := &p.currentActorSequence
	if s.physical != p {
		return false, errors.New("physical Sequence lost its single execution body")
	}
	if s.physicalSource != nil && (s.physicalSource.File != source.File || s.physicalSource.Sequence != source.Sequence) {
		return false, errors.New("physical Sequence acquisition view changed")
	}
	s.physicalSource = source
	s.wire = currentSequenceWire{file: source.File, sequence: source.Sequence}
	if _, err := a.UnloadSequence(id); err != nil {
		return false, err
	}
	return a.acceptSequence(id, s, a.bindSequence)
}

func (m *currentActorManager) addPhysicalSequence(s *currentActorSequence, bind func(*currentActorSequence) error) (bool, error) {
	p := s.physical
	if m.pendingAdd != nil {
		return false, unsupportedCurrent("physical manager retains an interrupted Sequence admission")
	}
	if s.manager != nil || !p.sourceManager.isNull() {
		return false, nil
	}
	if p.life.terminal || p.life.snapshot {
		return false, unsupportedCurrent("physical manager cannot own a retired or snapshot Sequence")
	}
	f := &currentManagerAdoption{sequence: s, index: -1}
	m.pendingAdd = f
	s.manager = m
	if !p.targetNamePresent {
		target := m.origin.tree.nodes[m.master]
		if err := p.replaceName(true, target.nameOwner.borrow(target.namePresent)); err != nil {
			return false, err
		}
	}
	if err := bind(s); err != nil {
		if errors.Is(err, errCurrentSequenceBindRefused) {
			s.manager = nil
			m.pendingAdd = nil
			return false, nil
		}
		return false, err
	}
	f.phase = 1
	for f.index = 0; f.index < len(m.sequences) && m.sequences[f.index] != nil; f.index++ {
	}
	if f.index == len(m.sequences) && len(m.sequences) >= math.MaxUint16 {
		return false, unsupportedCurrent("physical manager array exceeds native uint16 slots")
	}
	if err := f.temp.Set(CurrentControllerSequenceReference{sequence: p}); err != nil {
		return false, err
	}
	f.phase = 2
	if f.index == len(m.sequences) {
		m.sequences = append(m.sequences, nil)
	}
	for len(m.sequenceOwners) < len(m.sequences) {
		m.sequenceOwners = append(m.sequenceOwners, nil)
	}
	if m.sequenceOwners[f.index] == nil {
		m.sequenceOwners[f.index] = new(CurrentControllerSequenceSlot)
	}
	if err := m.sequenceOwners[f.index].Set(f.temp.Borrow()); err != nil {
		return false, err
	}
	m.sequences[f.index] = s
	f.phase = 3
	if m.sequenceNames == nil {
		m.sequenceNames = make(map[string]int)
	}
	m.sequenceNames[p.name] = f.index
	f.phase = 4
	if err := f.temp.Clear(); err != nil {
		return false, err
	}
	m.pendingAdd = nil
	return true, nil
}

func (m *currentActorManager) removePhysicalSequence(s *currentActorSequence) (bool, error) {
	f := m.pendingRemove
	if f != nil && f.sequence != s {
		return false, unsupportedCurrent("physical manager retains another interrupted removal")
	}
	if f == nil {
		for index, candidate := range m.sequences {
			if candidate == nil {
				continue
			}
			if candidate.physical == nil {
				return false, unsupportedCurrent("physical manager array mixes allocation contracts")
			}
			temp := new(CurrentControllerSequenceSlot)
			if err := temp.Set(CurrentControllerSequenceReference{sequence: candidate.physical}); err != nil {
				return false, err
			}
			if candidate != s {
				if err := temp.Clear(); err != nil {
					return false, err
				}
				continue
			}
			f = &currentManagerRemoval{sequence: s, index: index, temp: *temp}
			m.pendingRemove = f
			break
		}
		if f == nil {
			return false, nil
		}
	}
	if f.phase == 0 {
		if f.index >= len(m.sequenceOwners) || m.sequenceOwners[f.index] == nil {
			return false, errors.New("physical manager lost its owning array slot")
		}
		if err := m.sequenceOwners[f.index].Clear(); err != nil {
			return false, err
		}
		m.sequences[f.index] = nil
		if f.index == len(m.sequences)-1 {
			m.sequences = m.sequences[:f.index]
			m.sequenceOwners = m.sequenceOwners[:f.index]
		}
		f.phase = 1
	}
	if f.phase == 1 {
		for name, slot := range m.sequenceNames {
			if slot == f.index {
				delete(m.sequenceNames, name)
				break
			}
		}
		f.phase = 2
	}
	if f.phase == 2 {
		if err := s.unbind(); err != nil {
			return false, err
		}
		f.phase = 3
	}
	if f.phase == 3 {
		s.manager = nil
		f.phase = 4
	}
	if err := f.temp.Clear(); err != nil {
		return false, err
	}
	m.pendingRemove = nil
	return true, nil
}

func (s *currentActorSequence) validatePhysicalExecution() error {
	if s == nil {
		return errors.New("nil CURRENT sequence")
	}
	if p := s.physical; p != nil {
		if p.life.terminal || p.life.retired || s != &p.currentActorSequence {
			return unsupportedCurrent("CURRENT sequence execution reached a terminal or foreign allocation")
		}
	}
	return nil
}
