// SPDX-License-Identifier: MIT
package nap

import "errors"

type currentPhysicalActorRebind struct {
	next                                  *CurrentImport
	old, manager                          *currentActorManager
	root, master, index                   int
	phase                                 uint8
	sequence                              *currentActorSequence
	temp                                  CurrentControllerSequenceSlot
	saved                                 []currentSourceRootSlot
	saveTemp                              currentSourceRootSlot
	savePhase                             uint8
	saveIndex, restoreIndex, releaseIndex int
	savedCount, deleteIndex               int
}

func (a *CurrentActor) rebindPhysicalBody(next *CurrentImport, root, master int) (bool, error) {
	if !next.physicalSource || !a.origin.physicalSource {
		return false, unsupportedCurrent("physical Actor rebind cannot change the controller allocation contract")
	}
	if err := validatePhysicalActorBody(next, root, master); err != nil {
		return false, err
	}
	f := a.physicalRebind
	if f != nil && (f.next != next || f.root != root || f.master != master) {
		return false, unsupportedCurrent("physical Actor retains another interrupted body rebind")
	}
	if f == nil {
		if err := a.Reset(); err != nil {
			return false, err
		}
		f = &currentPhysicalActorRebind{next: next, old: a.currentActorManager, root: root, master: master}
		f.manager = a.newCurrentManager(next, root, master)
		a.physicalRebind = f
		next.actor, next.managed = a, f.manager.currentControllerBank
	}
	if err := f.manager.constructPhysical(); err != nil {
		return false, err
	}
	for f.phase < 7 {
		if f.phase == 0 {
			for f.index < len(f.old.sequences) && f.old.sequences[f.index] == nil {
				f.index++
			}
			if f.index >= len(f.old.sequences) {
				f.deleteIndex = len(f.saved)
				f.phase = 7
				break
			}
			f.sequence = f.old.sequences[f.index]
			if f.sequence.physical == nil {
				return false, unsupportedCurrent("physical rebind reached an unowned Sequence")
			}

			if err := f.temp.Set(CurrentControllerSequenceReference{sequence: f.sequence.physical}); err != nil {
				return false, err
			}
			f.releaseIndex = 0
			f.phase = 1
		}
		if f.phase == 1 {
			for f.releaseIndex < f.savedCount {
				if err := f.saved[f.releaseIndex].Clear(); err != nil {
					return false, err
				}
				f.releaseIndex++
			}
			f.savedCount = 0
			for len(f.saved) < len(f.sequence.physical.blocks) {
				f.saved = append(f.saved, currentSourceRootSlot{})
			}
			f.saveIndex, f.restoreIndex = 0, 0
			f.phase = 2
		}
		if f.phase == 2 {
			for f.saveIndex < len(f.sequence.physical.blocks) {
				if f.savePhase == 0 {
					if err := f.saveTemp.Set(f.sequence.physical.blocks[f.saveIndex].controller.value.root()); err != nil {
						return false, err
					}
					f.savePhase = 1
				}
				if f.savePhase == 1 {
					if err := f.saved[f.saveIndex].Set(f.saveTemp.value); err != nil {
						return false, err
					}
					f.savedCount = f.saveIndex + 1
					f.savePhase = 2
				}

				if err := f.saveTemp.releaseMember(); err != nil {
					return false, err
				}
				f.saveTemp = currentSourceRootSlot{}
				f.savePhase = 0
				f.saveIndex++
			}
			f.phase = 3
		}
		if f.phase == 3 {
			if _, err := f.old.removeSequence(f.sequence); err != nil {
				return false, err
			}
			f.phase = 4
		}
		if f.phase == 4 {
			for f.restoreIndex < f.savedCount {
				saved := f.saved[f.restoreIndex].value

				if saved.controller != nil && saved.controller.kfSingle {
					saved = currentSourceRootReference{}
				}
				if err := f.sequence.physical.blocks[f.restoreIndex].controller.Set(saved); err != nil {
					return false, err
				}
				f.restoreIndex++
			}
			f.phase = 5
		}
		if f.phase == 5 {

			if _, err := f.manager.addSequence(f.sequence, f.manager.bindSequence); err != nil {
				return false, err
			}
			f.phase = 6
		}
		if f.phase == 6 {

			if err := f.temp.Clear(); err != nil {
				return false, err
			}
			f.sequence = nil
			f.index++
			f.phase = 0
		}
	}
	if f.phase == 7 {

		for f.deleteIndex > 0 {
			if err := f.saved[f.deleteIndex-1].releaseMember(); err != nil {
				return false, err
			}
			f.deleteIndex--
		}
		f.phase = 8
	}
	if f.phase == 8 {
		if err := a.physicalBody.Set(CurrentAVReference{node: next.tree.nodes[root]}); err != nil {
			return false, err
		}
		f.phase = 9
	}
	if f.phase == 9 {
		if err := a.physicalManager.Set(CurrentControllerReference{controller: f.manager.physical}); err != nil {
			return false, err
		}
		a.currentActorManager = f.manager
		f.phase = 10
	}
	reference, err := f.manager.bodyReference()
	if err != nil {
		return false, err
	}
	var physicalReference CurrentControllerReference
	if !reference.isNull() {
		physicalReference, err = reference.borrowPhysical()
		if err != nil {
			return false, err
		}
	}
	if err := a.physicalReference.Set(physicalReference); err != nil {
		return false, err
	}
	a.reference = reference

	if a.physicalKFMOrigin != nil {
		a.physicalKFMOrigin = next
	}
	a.physicalRebind = nil
	return true, nil
}

func (s *currentActorSequence) bindingBlend(a *CurrentActor, index int) (*currentBlend, error) {
	if index < 0 || index >= len(s.bindings) {
		return nil, errors.New("Sequence binding index outside its controlled blocks")
	}
	if p := s.physical; p != nil {
		if index >= len(p.blocks) || p.blocks[index].blend == nil {
			return nil, errors.New("physical Sequence lost its actual borrowed Blend")
		}
		return p.blocks[index].blend, nil
	}
	return a.sequenceBindingBlend(s.bindings[index])
}
func (s *currentActorSequence) bindingSlot(index int) uint8 {
	if p := s.physical; p != nil {
		return p.blocks[index].blendIndex
	}
	return s.bindings[index].slot
}
func (s *currentActorSequence) bindingUnbound(index int) bool {
	if p := s.physical; p != nil {
		return p.blocks[index].blend == nil
	}
	return s.bindings[index].unbound
}
