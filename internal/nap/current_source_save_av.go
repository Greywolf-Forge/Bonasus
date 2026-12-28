// SPDX-License-Identifier: MIT
package nap

import "math"

func currentSourceAVExtras(n *plotCurrentAV) error {
	v := &n.extras
	if !v.physical || v.legacyHeadMode || v.legacyConverting || v.retiring || v.retired || v.issue != "" {
		return unsupportedCurrent("SOURCE ObjectNET needs its actual reached extra array")
	}
	return nil
}

func currentSourceExtraStreamable(e *CurrentExtraData) (bool, error) {
	if e == nil {
		return false, unsupportedCurrent("SOURCE ObjectNET Save reached NULL ExtraData v3C")
	}
	if e.current == nil || e.current.terminal || e.current.retired {
		return false, unsupportedCurrent("SOURCE ExtraData IsStreamable needs a live physical receiver")
	}
	switch e.kind {
	case "NiExtraData", "NiIntegerExtraData", "NiBooleanExtraData",
		"NiFloatExtraData", "NiColorExtraData", "NiTextKeyExtraData", "NiStringExtraData",
		"NiBinaryExtraData", "NiFloatsExtraData", "NiIntegersExtraData", "NiStringsExtraData":
		return true, nil
	}
	return false, unsupportedCurrent("SOURCE %s ExtraData IsStreamable v3C is not qualified", e.kind)
}

func currentSourceAVProperties(n *plotCurrentAV) (*currentUnitProperties, error) {
	p := n.unitProperties
	if p == nil || !p.physical || !p.linked || p.retired || p.mutation != nil || p.copyPending != nil {
		return nil, unsupportedCurrent("SOURCE AV needs its actual completed local property list")
	}
	return p, nil
}
func currentSourcePropertyPointer(p currentUnitPropertyRef) (currentSourceRootReference, error) {
	if p == (currentUnitPropertyRef{}) {
		return currentSourceRootReference{}, nil
	}
	v := p.physicalProperty()
	if v == nil || p.observation != nil {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE AV property link lacks its physical pointer")
	}
	return currentSourceRootReference{property: v}, nil
}
func currentSourceNodeChild(n *plotCurrentAV, index int) (currentSourceRootReference, error) {
	count, err := currentAVChildSlotCount(n)
	if err != nil {
		return currentSourceRootReference{}, err
	}
	if index >= count {
		return currentSourceRootReference{}, nil
	}
	if index < 0 || index >= len(n.children) {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Node lost its reached child allocation")
	}
	object := n.children[index]
	if object == -1 {
		return currentSourceRootReference{}, nil
	}
	tree := currentAVNamespace(n)
	if tree == nil || !tree.valid(object) {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Node child lacks its actual current namespace")
	}
	return currentSourceRootReference{av: tree.nodes[object]}, nil
}
func currentSourceNodeEffects(n *plotCurrentAV) error {
	if !n.effectLinksObserved || len(n.capturedLights) != 0 {
		return unsupportedCurrent("SOURCE Node needs its physical effect links, not captured light observations")
	}
	_, err := currentNodeEffectsHeader(n)
	return err
}
func currentSourceEffectPointer(ref CurrentEffectReference) (currentSourceRootReference, error) {
	if ref == (CurrentEffectReference{}) {
		return currentSourceRootReference{}, nil
	}
	if ref.observation != nil || ref.node == nil || ref.node.effectSnapshot {
		return currentSourceRootReference{}, unsupportedCurrent("SOURCE Node effect link is not a physical pointer")
	}
	return currentSourceRootReference{av: ref.node}, nil
}

func (s *currentSourceStream) registerSaveAVObject(n *plotCurrentAV) error {
	if err := currentSourceAVExtras(n); err != nil {
		return err
	}
	for i := 0; i < len(n.extras.slots); i++ {
		e := n.extras.slots[i]
		if e == nil {
			continue
		}
		streamable, err := currentSourceExtraStreamable(e)
		if err != nil {
			return err
		}
		if streamable {
			if _, err := s.registerSaveObject(currentSourceRootReference{extra: e}); err != nil {
				return err
			}
		}
	}
	if n.controller != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{controller: n.controller}); err != nil {
			return err
		}
	}
	p, err := currentSourceAVProperties(n)
	if err != nil {
		return err
	}
	for _, v := range p.local {
		ref, err := currentSourcePropertyPointer(v)
		if err != nil {
			return err
		}
		if ref.isNull() {
			continue
		}
		if _, err := s.registerSaveObject(ref); err != nil {
			return err
		}
	}
	if n.collision != nil {
		if _, err := s.registerSaveObject(currentSourceRootReference{collision: n.collision}); err != nil {
			return err
		}
	} else if !n.effectLifetime.collisionKnownNull {
		return unsupportedCurrent("SOURCE AV collision NULL has not been physically observed")
	}
	return nil
}

func (s *currentSourceStream) registerSaveNode(n *plotCurrentAV) error {
	if err := s.registerSaveAVObject(n); err != nil {
		return err
	}
	if _, err := currentAVChildSlotCount(n); err != nil {
		return err
	}
	for i := 0; i < len(n.children); i++ {
		ref, err := currentSourceNodeChild(n, i)
		if err != nil {
			return err
		}
		if !ref.isNull() {
			if _, err := s.registerSaveObject(ref); err != nil {
				return err
			}
		}
	}
	if err := currentSourceNodeEffects(n); err != nil {
		return err
	}
	for cell := n.effectLinks.head; cell != nil; {
		value, err := cell.borrow()
		if err != nil {
			return err
		}
		next := cell.next
		ref, err := currentSourceEffectPointer(value)
		if err != nil {
			return err
		}
		if !ref.isNull() {
			if _, err := s.registerSaveObject(ref); err != nil {
				return err
			}
		}
		cell = next
	}
	return nil
}

func currentSourceCleanRotationFloat(value *float32) {
	bits := math.Float32bits(*value) & 0x7fffffff
	if bits != 0 && bits <= 0x322bcc77 {
		*value = 0
	}
}
func (s *currentSourceStream) saveAVRotation(value *[9]float32) error {
	for i := range value {
		currentSourceCleanRotationFloat(&value[i])
	}
	for i := range value {
		if err := s.saveFloat(value[i]); err != nil {
			return err
		}
	}
	return nil
}

func (s *currentSourceStream) saveAVObjectNET(n *plotCurrentAV) error {
	if err := s.saveInternedName(n.nameOwner, n.namePresent); err != nil {
		return err
	}
	if err := currentSourceAVExtras(n); err != nil {
		return err
	}
	count := uint32(0)
	for i := 0; i < len(n.extras.slots); i++ {
		ok, err := currentSourceExtraStreamable(n.extras.slots[i])
		if err != nil {
			return err
		}
		if ok {
			count++
		}
	}
	if err := s.saveU32(count); err != nil {
		return err
	}
	for i := 0; i < len(n.extras.slots); i++ {
		e := n.extras.slots[i]
		ok, err := currentSourceExtraStreamable(e)
		if err != nil {
			return err
		}
		if ok {
			if err := s.saveLink(currentSourceRootReference{extra: e}); err != nil {
				return err
			}
		}
	}
	controller, err := currentSourceFirstStreamableController(n.controller)
	if err != nil {
		return err
	}
	return s.saveLink(currentSourceRootReference{controller: controller})
}

func (s *currentSourceStream) saveAVObject(n *plotCurrentAV) error {
	if err := s.saveAVObjectNET(n); err != nil {
		return err
	}
	if err := s.saveU16(n.flags); err != nil {
		return err
	}
	for i := range n.local.Translation {
		if err := s.saveFloat(n.local.Translation[i]); err != nil {
			return err
		}
	}
	if err := s.saveAVRotation(&n.local.Rotation); err != nil {
		return err
	}
	if err := s.saveFloat(n.local.Scale); err != nil {
		return err
	}
	p, err := currentSourceAVProperties(n)
	if err != nil {
		return err
	}
	count := len(p.local)
	if uint64(count) > math.MaxUint32 {
		return unsupportedCurrent("SOURCE AV property count exceeds its physical DWORD")
	}
	if err := s.saveU32(uint32(count)); err != nil {
		return err
	}
	if count != 0 {
		refs := make([]currentSourceRootReference, count)
		copied := 0
		for _, value := range p.local {
			if copied == count {
				return unsupportedCurrent("SOURCE AV property copy reached its captured allocation boundary")
			}
			ref, err := currentSourcePropertyPointer(value)
			if err != nil {
				return err
			}
			refs[copied] = ref
			copied++
		}
		for i := count - 1; i >= 0; i-- {
			if i >= copied {
				return unsupportedCurrent("SOURCE AV property Save reached an uninitialized temporary slot")
			}
			if err := s.saveLink(refs[i]); err != nil {
				return err
			}
		}
		refs = nil
	}
	if n.collision == nil && !n.effectLifetime.collisionKnownNull {
		return unsupportedCurrent("SOURCE AV Save has no known physical collision NULL")
	}
	return s.saveLink(currentSourceRootReference{collision: n.collision})
}

func (s *currentSourceStream) saveNode(n *plotCurrentAV) error {
	if err := s.saveAVObject(n); err != nil {
		return err
	}
	count, err := currentAVChildSlotCount(n)
	if err != nil {
		return err
	}
	if err := s.saveU32(uint32(count)); err != nil {
		return err
	}
	for i := 0; i < int(count); i++ {
		ref, err := currentSourceNodeChild(n, i)
		if err != nil {
			return err
		}
		if err := s.saveLink(ref); err != nil {
			return err
		}
	}
	if err := currentSourceNodeEffects(n); err != nil {
		return err
	}
	effects := n.effectLinks.count
	if err := s.saveU32(effects); err != nil {
		return err
	}
	if int32(effects) <= 0 {
		return nil
	}
	if err := currentSourceNodeEffects(n); err != nil {
		return err
	}

	for cell := n.effectLinks.tail; cell != nil; {
		value, err := cell.borrow()
		if err != nil {
			return err
		}
		previous := cell.previous
		ref, err := currentSourceEffectPointer(value)
		if err != nil {
			return err
		}
		if err := s.saveLink(ref); err != nil {
			return err
		}
		cell = previous
	}
	return nil
}

func (s *currentSourceStream) saveBillboardNode(n *plotCurrentAV) error {
	if err := s.saveNode(n); err != nil {
		return err
	}
	if !n.billboard.modeKnown {
		return unsupportedCurrent("SOURCE Billboard Save reached an unknown physical D0")
	}
	return s.saveU16(n.billboard.mode)
}

func (s *currentSourceStream) saveSwitchNode(n *plotCurrentAV) error {
	if err := s.saveNode(n); err != nil {
		return err
	}
	if n.switchState == nil {
		return unsupportedCurrent("SOURCE Switch Save lacks its constructed physical bank")
	}
	if err := s.saveU16(n.switchState.flags); err != nil {
		return err
	}
	return s.saveU32(uint32(int32(n.switchState.selected)))
}
