// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"slices"
	"strings"
)

type CurrentExtraData struct {
	current    *currentExtraLifetime
	kind, name string
	value      NIFExtraData
	keys       []NIFTextKey
	source     *Rig
	record     int
}

func (e *CurrentExtraData) Type() string { return e.kind }
func (e *CurrentExtraData) Name() string { return e.name }
func (e *CurrentExtraData) Payload() NIFExtraData {
	v := e.value
	v.Floats = slices.Clone(v.Floats)
	v.Integers = slices.Clone(v.Integers)
	v.Strings = slices.Clone(v.Strings)
	v.Binary = slices.Clone(v.Binary)
	return v
}
func (e *CurrentExtraData) TextKeys() []NIFTextKey { return slices.Clone(e.keys) }

type currentExtraList struct {
	legacyHead                          *CurrentExtraData
	legacyHeadMode, legacyConverting    bool
	slots                               []*CurrentExtraData
	issue                               string
	physical, linked, retiring, retired bool
	capacity                            uint16
}

func (l currentExtraList) snapshot(memo map[*CurrentExtraData]*CurrentExtraData) currentExtraList {
	if l.legacyHeadMode || l.legacyConverting {
		l.issue = "CURRENT legacy ExtraData conversion has not completed for observation"
		l.legacyHead = nil
	}
	l.slots = slices.Clone(l.slots)
	l.physical, l.retiring, l.retired = false, false, false
	for j, e := range l.slots {
		l.slots[j] = snapshotCurrentExtra(e, memo)
	}
	return l
}

func (l currentExtraList) find(name string) *CurrentExtraData {
	at, found := slices.BinarySearchFunc(l.slots, name, func(e *CurrentExtraData, name string) int {
		return strings.Compare(e.name, name)
	})
	if found {
		return l.slots[at]
	}
	return nil
}

func (l *currentExtraList) add(e *CurrentExtraData) error {
	if l.physical {
		return l.addPhysical(e)
	}
	if e == nil {
		return nil
	}
	if l.issue != "" {
		return unsupportedCurrent("%s", l.issue)
	}
	if e.name == "" || strings.ContainsRune(e.name, '\x00') {
		return unsupportedCurrent("CURRENT extra data requires its actual nonempty name")
	}
	at, found := slices.BinarySearchFunc(l.slots, e.name, func(e *CurrentExtraData, name string) int {
		return strings.Compare(e.name, name)
	})
	if found {
		return nil
	}
	if len(l.slots) == 0xffff {
		return unsupportedCurrent("CURRENT extra data exceeds native uint16 count")
	}
	l.slots = slices.Insert(l.slots, at, e)
	return nil
}

func loadCurrentExtras(rig *Rig, record int, objects map[int]*CurrentExtraData) currentExtraList {
	var out currentExtraList
	records := rig.geometry.Walk.Records
	for _, ref := range records[record].References {
		if ref.Role == "extra-next" && ref.Value >= 0 {
			out.issue = "legacy CURRENT extra data requires its linked-list receiver"
			break
		}
		if ref.Value < 0 || !strings.HasPrefix(ref.Role, "extra[") {
			continue
		}
		index := int(ref.Value)
		if index >= len(records) {
			out.issue = "CURRENT extra outside SOURCE table"
			break
		}
		e := objects[index]
		if e == nil {
			r := &records[index]
			e = &CurrentExtraData{kind: r.Type, name: r.Name, source: rig, record: index}
			if r.Source != nil && r.Source.Extra != nil {
				e.value = *r.Source.Extra
			} else {

				e.value = NIFExtraData{Name: r.Name, Next: -1, Text: r.ExtraString}
				if r.FloatExtra != nil {
					e.value.Float = *r.FloatExtra
				}
			}
			e.value = e.Payload()
			e.keys = slices.Clone(r.TextKeys)

			e.value.Text, _, _ = strings.Cut(e.value.Text, "\x00")
			for index := range e.value.Strings {
				e.value.Strings[index], _, _ = strings.Cut(e.value.Strings[index], "\x00")
			}
			for index := range e.keys {
				e.keys[index].Value, _, _ = strings.Cut(e.keys[index].Value, "\x00")
			}
			if e.kind == "NiBooleanExtraData" && e.value.Boolean != 0 {
				e.value.Boolean = 1
			}
			objects[index] = e
		}
		switch e.kind {
		case "NiStringExtraData", "NiTextKeyExtraData", "NiIntegerExtraData",
			"NiBooleanExtraData", "NiFloatExtraData", "NiFloatsExtraData", "NiIntegersExtraData",
			"NiColorExtraData", "NiBinaryExtraData", "NiStringsExtraData":
		default:
			out.issue = fmt.Sprintf("CURRENT extra class %s requires its typed receiver", e.kind)
		}
		if e.kind == "NiTextKeyExtraData" && len(e.keys) > 0xffff {
			out.issue = "CURRENT TextKeys exceed native uint16 count"
		}
		if err := out.add(e); err != nil {
			out.issue = err.Error()
			break
		}
	}
	return out
}

func (l currentExtraList) nativeClone(register ...func(*CurrentExtraData, *CurrentExtraData) error) (currentExtraList, error) {
	if l.legacyHeadMode || l.legacyConverting {
		return currentExtraList{}, unsupportedCurrent("CURRENT legacy ExtraData conversion has not completed for native copy")
	}
	if l.issue != "" || l.retiring || l.retired {
		return currentExtraList{}, unsupportedCurrent("CURRENT ExtraData list is unavailable for native copy: %s", l.issue)
	}
	out := currentExtraList{physical: l.physical}
	for _, e := range l.slots {
		if e == nil {
			return out, unsupportedCurrent("native ExtraData list reached a NULL payload")
		}

		if e.kind == "NiExtraData" {
			if err := out.add(e); err != nil {
				return out, err
			}
			continue
		}
		if !isCurrentExtraKind(e.kind) {
			return out, unsupportedCurrent("native CURRENT extra %s lacks its typed copy", e.kind)
		}
		copy := CurrentExtraData{kind: e.kind, source: e.source, record: e.record, value: NIFExtraData{Next: -1}}
		if l.physical {
			if e.current == nil || e.current.terminal {
				return out, unsupportedCurrent("native ExtraData copy requires its live physical source")
			}
			fresh, err := newCurrentExtraData(e.kind)
			if err != nil {
				return out, err
			}
			copy.current, copy.value = fresh.current, fresh.value
			copy.current.process = e.current.process
			copy.current.payloadName = currentNameOwner{manager: e.current.process.currentNames()}
		}

		if len(register) != 0 && register[0] != nil {
			if err := register[0](e, &copy); err != nil {
				return out, err
			}
		}

		if copy.current == nil {
			copy.name = e.name
			copy.value, copy.keys = e.Payload(), slices.Clone(e.keys)
		} else {

			if e.current == nil || e.current.terminal || e.current.retired {
				return out, unsupportedCurrent("native ExtraData copy name receiver retired during Register")
			}
			if e.current.legacyNextMode && e.current.legacyNext != nil {
				return out, unsupportedCurrent("native ExtraData copy name is an unconverted borrowed next")
			}
			if err := copy.setRawName(e.current.rawName); err != nil {
				return out, err
			}
			if err := copy.copyPhysicalPayload(e); err != nil {
				return out, err
			}
			copy.current.phase = "copied"
		}
		if err := out.add(&copy); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *CurrentTree) ExtraData(id int, name string) (*CurrentExtraData, error) {
	if !s.valid(id) {
		return nil, fmt.Errorf("invalid CURRENT AV %d", id)
	}
	l := s.nodes[id].extras
	if l.legacyHeadMode || l.legacyConverting {
		return nil, unsupportedCurrent("CURRENT legacy ExtraData conversion has not completed")
	}
	if l.retiring || l.retired {
		return nil, unsupportedCurrent("CURRENT ExtraData list is retiring")
	}
	if l.issue != "" {
		return nil, unsupportedCurrent("%s", l.issue)
	}
	return l.find(name), nil
}
