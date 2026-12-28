// SPDX-License-Identifier: MIT
package nap

func (s *CurrentTree) physicalExtraSlots(object int) (*currentExtraList, error) {
	if !s.valid(object) {
		return nil, unsupportedCurrent("invalid CURRENT ExtraData owner %d", object)
	}
	if err := (CurrentAVReference{node: s.nodes[object]}).live(); err != nil {
		return nil, err
	}
	l := &s.nodes[object].extras
	if l.legacyHeadMode || l.legacyConverting {
		return nil, unsupportedCurrent("CURRENT legacy ExtraData conversion has not completed")
	}
	if l.retiring || l.retired {
		return nil, unsupportedCurrent("CURRENT ExtraData list is retiring")
	}
	if l.issue != "" {
		return nil, unsupportedCurrent("%s", l.issue)
	}
	if !l.physical || len(l.slots) > int(l.capacity) {
		return nil, unsupportedCurrent("CURRENT ExtraData range lacks its physical WORD header")
	}
	return l, nil
}

func (s *CurrentTree) ExtraDataSlotCount(object int) (int, error) {
	l, err := s.physicalExtraSlots(object)
	if err != nil {
		return 0, err
	}
	return len(l.slots), nil
}

func (s *CurrentTree) ExtraDataSlot(object, slot int) (*CurrentExtraData, error) {
	l, err := s.physicalExtraSlots(object)
	if err != nil {
		return nil, err
	}
	if slot < 0 || slot >= len(l.slots) {
		return nil, unsupportedCurrent("CURRENT ExtraData slot %d outside physical count %d", slot, len(l.slots))
	}
	e := l.slots[slot]
	if e != nil && (e.current == nil || e.current.terminal || e.current.retired) {
		return nil, unsupportedCurrent("CURRENT ExtraData slot lacks its live physical allocation")
	}
	return e, nil
}

func (e *CurrentExtraData) PhysicalString() (value string, present bool, err error) {
	if e == nil || e.kind != "NiStringExtraData" {
		return "", false, unsupportedCurrent("CURRENT string read requires NiStringExtraData")
	}
	if e.current == nil || e.current.terminal || e.current.retired || e.current.payloadFreed {
		return "", false, unsupportedCurrent("CURRENT string read requires its live physical payload")
	}
	return e.value.Text, e.current.payloadPresent, nil
}
