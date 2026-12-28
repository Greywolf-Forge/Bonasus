// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

type currentExtraLifetime struct {
	process                     *EffectIssuer
	rawName                     *currentRawCString
	stringArray                 *currentRawCStringArray
	payloadName                 currentNameOwner
	keyOwners, pendingKeyOwners []currentNameOwner
	keyReleaseCount             uint32

	legacyNext                   *CurrentExtraData
	legacyNextMode               bool
	references                   uint32
	terminal, retired            bool
	phase                        string
	namePresent, namePending     bool
	payloadPresent, payloadFreed bool
	payloadCount                 uint32
	payloadKnownBytes            uint64
	payloadTail                  []byte
	textKeyCount                 uint16
	stringCellsInitialized       uint32
	stringReleaseIndex           uint32

	pendingKeys     []NIFTextKey
	pendingKeyCount uint32
}

func isCurrentExtraKind(kind string) bool {
	switch kind {
	case "NiExtraData", "NiStringExtraData", "NiIntegerExtraData",
		"NiBooleanExtraData", "NiFloatExtraData", "NiFloatsExtraData", "NiIntegersExtraData",
		"NiColorExtraData", "NiBinaryExtraData", "NiStringsExtraData",
		"NiTextKeyExtraData":
		return true
	}
	return false
}

func newCurrentExtraData(kind string) (*CurrentExtraData, error) {
	if !isCurrentExtraKind(kind) {
		return nil, unsupportedCurrent("CURRENT ExtraData factory %s is not qualified", kind)
	}
	e := &CurrentExtraData{kind: kind, record: -1,
		value:   NIFExtraData{Next: -1},
		current: &currentExtraLifetime{phase: "constructed"}}
	if kind == "NiColorExtraData" {
		e.value.Color = NIFVec4{W: 1}
	}
	return e, nil
}

func retainCurrentExtra(e *CurrentExtraData) error {
	if e == nil {
		return nil
	}
	if e.current == nil {
		return unsupportedCurrent("CURRENT ExtraData has no physical constructor")
	}
	if e.current.terminal || e.current.references == math.MaxUint32 {
		return unsupportedCurrent("CURRENT ExtraData cannot retain at %s", e.current.phase)
	}
	e.current.references++
	return nil
}

func releaseCurrentExtra(e *CurrentExtraData) error {
	if e == nil {
		return nil
	}
	state := e.current
	if state == nil {
		return unsupportedCurrent("CURRENT ExtraData has no physical lifetime")
	}
	if state.retired {
		return nil
	}
	if !state.terminal {
		if state.references == 0 {
			return errors.New("CURRENT ExtraData has no releasable strong reference")
		}
		state.references--
		if state.references != 0 {
			return nil
		}
		state.terminal, state.phase = true, "payload"
	}
	return destroyCurrentExtra(e, state)
}

func destroyCurrentExtra(e *CurrentExtraData, state *currentExtraLifetime) error {
	if state.phase == "payload" {
		switch e.kind {
		case "NiStringsExtraData":
			for state.stringReleaseIndex < state.payloadCount {
				cell, err := state.stringArray.read(state.stringReleaseIndex)
				if err != nil {
					return err
				}
				if err := cell.release(); err != nil {
					return err
				}

				state.stringReleaseIndex++
			}
			if err := state.stringArray.release(); err != nil {
				return err
			}
			state.stringArray = nil
			e.value.Strings = nil
		case "NiFloatsExtraData":

			e.value.Floats = nil
		case "NiIntegersExtraData":

			e.value.Integers = nil
		case "NiTextKeyExtraData":

			if state.payloadCount != uint32(len(state.keyOwners)) {
				return unsupportedCurrent("TextKey vector has no physical name allocation cookie")
			}
			for state.keyReleaseCount < state.payloadCount {
				at := state.payloadCount - 1 - state.keyReleaseCount
				if err := state.keyOwners[at].release(); err != nil {
					return err
				}
				state.keyReleaseCount++
			}
		case "NiStringExtraData":
			if _, _, err := state.payloadName.physicalValue(state.payloadPresent); err != nil {
				return err
			}
			if err := state.payloadName.release(); err != nil {
				return err
			}
		case "NiBinaryExtraData":

			e.value.Binary = nil
		case "NiExtraData", "NiIntegerExtraData",
			"NiBooleanExtraData", "NiFloatExtraData", "NiColorExtraData":
		default:
			return unsupportedCurrent("CURRENT ExtraData destructor %s is not qualified", e.kind)
		}
		state.payloadFreed = true
		state.phase = "name"
	}
	if state.phase == "name" {

		if state.legacyNextMode && state.legacyNext != nil {
			return unsupportedCurrent("CURRENT ExtraData name free reached an unconverted borrowed next")
		}
		state.legacyNextMode = false
		if err := state.rawName.release(); err != nil {
			return err
		}
		state.rawName = nil

		e.name, e.value.Name = "", ""
		state.namePresent, state.namePending = false, false
		state.phase, state.retired = "retired", true
	}
	return nil
}

func (l *currentExtraList) reservePhysical(count uint32) error {
	if !l.physical {
		return unsupportedCurrent("CURRENT ExtraData array has no physical owner")
	}
	if count == 0 {
		return nil
	}
	l.capacity = uint16(count)
	if len(l.slots) > int(l.capacity) {
		return unsupportedCurrent("CURRENT ExtraData reserve would truncate live slots")
	}
	if count != uint32(l.capacity) {
		return unsupportedCurrent("CURRENT ExtraData reserve reached a wrapped WORD capacity")
	}
	l.slots = append(make([]*CurrentExtraData, 0, int(l.capacity)), l.slots...)
	return nil
}

func (l *currentExtraList) addPhysical(e *CurrentExtraData) error {
	if e == nil {
		return nil
	}
	if l.retired || l.retiring || l.issue != "" {
		return unsupportedCurrent("CURRENT ExtraData attachment reached an unavailable list")
	}
	if e.current == nil || e.current.terminal {
		return unsupportedCurrent("CURRENT ExtraData attachment lacks its live allocation")
	}
	if e.current.rawName == nil && (!e.current.legacyNextMode || e.current.legacyNext == nil) {
		prefix, _, _ := strings.Cut(e.kind, "ExtraData")
		if err := e.generatedRawName(fmt.Sprintf("%sED%03d", prefix, len(l.slots))); err != nil {
			return err
		}
	}
	if err := retainCurrentExtra(e); err != nil {
		return err
	}
	if l.capacity == 0 {
		l.capacity = 1
		l.slots = make([]*CurrentExtraData, 0, 1)
	} else if len(l.slots) == int(l.capacity) {
		next := uint16(uint32(l.capacity)*2 + 1)
		l.capacity = next
		if int(next) <= len(l.slots) {
			return unsupportedCurrent("CURRENT ExtraData append reached a wrapped WORD capacity after retain")
		}
		l.slots = append(make([]*CurrentExtraData, 0, int(next)), l.slots...)
	}
	l.slots = append(l.slots, e)
	for at := len(l.slots) - 1; at > 0; at-- {
		cmp := strings.Compare(l.slots[at-1].name, l.slots[at].name)
		if cmp == 0 {
			return l.removeAt(at)
		}
		if cmp < 0 {
			break
		}
		l.slots[at-1], l.slots[at] = l.slots[at], l.slots[at-1]
	}
	return nil
}

func (l *currentExtraList) removeAt(index int) error {
	if index < 0 || index >= len(l.slots) {
		return nil
	}
	if l.physical {
		if err := releaseCurrentExtra(l.slots[index]); err != nil {
			return err
		}
	}
	copy(l.slots[index:], l.slots[index+1:])
	l.slots[len(l.slots)-1] = nil
	l.slots = l.slots[:len(l.slots)-1]
	return nil
}

func (l *currentExtraList) releasePhysical() error {
	if l.retired {
		return nil
	}
	if !l.physical {
		if len(l.slots) != 0 || l.issue != "" {
			return unsupportedCurrent("CURRENT ObjectNET ExtraData owners are not qualified")
		}
		return nil
	}
	if l.legacyConverting {
		return unsupportedCurrent("CURRENT ObjectNET terminal is inside unfinished legacy PostLink")
	}
	l.retiring = true
	for len(l.slots) != 0 {
		if err := l.removeAt(len(l.slots) - 1); err != nil {
			return err
		}
	}

	if l.legacyHeadMode && l.legacyHead != nil {
		return unsupportedCurrent("CURRENT ObjectNET array free reached an unconverted borrowed head")
	}
	l.legacyHeadMode = false

	l.slots, l.capacity, l.retired = nil, 0, true
	return nil
}

func snapshotCurrentExtra(e *CurrentExtraData, memo map[*CurrentExtraData]*CurrentExtraData) *CurrentExtraData {
	if e == nil {
		return nil
	}
	if copy := memo[e]; copy != nil {
		return copy
	}
	copy := *e
	copy.current = nil
	copy.value, copy.keys = e.Payload(), slices.Clone(e.keys)
	memo[e] = &copy
	return &copy
}

func (s *currentSourceStream) linkObjectNETExtras(list *currentExtraList, refs []int32) error {
	if list.linked {
		return nil
	}
	return s.linkObjectNETExtrasReached(list, refs)
}

func (s *currentSourceStream) linkObjectNETExtrasReached(list *currentExtraList, refs []int32) error {
	if s.version < 0x0500000b {
		if !currentLegacyExtraSourceVersion(s.version) {
			return unsupportedCurrent("SOURCE legacy ObjectNET linked ExtraData version is not qualified")
		}
		if len(refs) != 1 {
			return errors.New("SOURCE legacy ObjectNET lacks its single deferred head")
		}
		head, err := s.legacyExtraForRecord(refs[0])
		if err != nil {
			return err
		}

		list.legacyHead, list.legacyHeadMode = head, true
		list.linked = true
		return nil
	}
	if err := list.reservePhysical(uint32(len(refs))); err != nil {
		return err
	}
	for _, record := range refs {
		if record == -1 {
			continue
		}
		if record < 0 || int(record) >= len(s.records) || s.records[record].extra == nil {
			return unsupportedCurrent("SOURCE ExtraData reference %d lacks its physical table allocation", record)
		}
		if err := list.addPhysical(s.records[record].extra); err != nil {
			return err
		}
	}
	list.linked = true
	return nil
}

func (e *CurrentExtraData) copyPhysicalPayload(source *CurrentExtraData) error {
	state, old := e.current, source.current
	m := state.process.currentNames()
	switch e.kind {
	case "NiStringsExtraData":
		return e.copyStrings(source)
	case "NiStringExtraData":
		if err := m.load(&state.payloadName, old.payloadName.borrow(old.payloadPresent)); err != nil {
			return err
		}
		value, present, err := state.payloadName.value()
		if err != nil {
			return err
		}
		e.value.Text, state.payloadPresent = value, present
	case "NiTextKeyExtraData":
		state.textKeyCount = old.textKeyCount
		n := int(state.textKeyCount)
		if n == 0 {
			return nil
		}
		e.keys = make([]NIFTextKey, n)
		state.keyOwners = newCurrentNameLocations(m, n)
		state.payloadCount, state.payloadPresent = uint32(n), true
		for i := range e.keys {
			if i >= len(source.keys) || i >= len(old.keyOwners) {
				return unsupportedCurrent("native TextKey Copy reached absent physical cell %d", i)
			}
			e.keys[i].Time = source.keys[i].Time
			input := old.keyOwners[i].borrow(old.keyOwners[i].key != nil)
			if err := e.replaceTextKeyName(i, input); err != nil {
				return err
			}
		}
	default:
		e.value, e.keys = source.Payload(), slices.Clone(source.keys)
		state.payloadPresent, state.payloadCount = old.payloadPresent, old.payloadCount
		state.payloadKnownBytes = old.payloadKnownBytes
		state.stringCellsInitialized = uint32(len(e.value.Strings))
	}
	return nil
}

func (e *CurrentExtraData) replaceTextKeyName(index int, input currentNameInput) error {
	if e == nil || e.current == nil || e.current.terminal || e.kind != "NiTextKeyExtraData" ||
		index < 0 || index >= len(e.keys) || index >= len(e.current.keyOwners) {
		return unsupportedCurrent("TextKey setter has no live physical cell")
	}
	dst := &e.current.keyOwners[index]
	if err := dst.manager.replace(dst, input); err != nil {
		return err
	}
	value, _, err := dst.value()
	if err != nil {
		return err
	}
	e.keys[index].Value = value
	return nil
}
