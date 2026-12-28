// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"bonasusx5/internal/nap"
)

type particleModifierNameInput struct {
	name                 string
	nullName             bool
	order                uint32
	kind                 string
	active               byte
	drag                 *particleDragCurrent
	gravity              *particleGravityCurrent
	spawn                particleSpawnCurrent
	rotation             particleRotationCurrent
	growFade             particleGrowFadeCurrent
	ageDeath             particleAgeDeathCurrent
	bound                *particleBoundValues
	volume               *particleVolumeCurrent
	declination          float32
	declinationVariation float32
	planarAngle          float32
	initialRadius        float32
	speed                float32
	planarAngleVariation float32
	lifespan             float32
}

type particleModifierNameEntry struct {
	name   string
	record int32
}

type particleModifierNameMap struct {
	list    []int32
	buckets [37][]particleModifierNameEntry
	count   uint32
}

func particleModifierCString(name string) string {
	if at := strings.IndexByte(name, 0); at >= 0 {
		return name[:at]
	}
	return name
}

func particleModifierNameBucket(name string) uint32 {
	var word uint32
	for i := 0; i < len(name) && name[i] != 0; i++ {
		word = word*33 + uint32(int32(int8(name[i])))
	}
	return word % 37
}

func (m *particleModifierNameMap) add(record int32, input particleModifierNameInput, inputs map[int32]particleModifierNameInput, owners ...nap.CurrentParticleModifierReference) error {

	at := len(m.list)
	for i, other := range m.list {
		prior, exists := inputs[other]
		if !exists {
			return fmt.Errorf("System AddModifier list lacks physical Modifier #%d", other)
		}
		if prior.order > input.order {
			at = i
			break
		}
	}
	for _, owner := range owners {
		if err := owner.Retain(); err != nil {
			return err
		}
		if err := owner.Retain(); err != nil {
			return err
		}
	}
	m.list = append(m.list, 0)
	copy(m.list[at+1:], m.list[at:])
	m.list[at] = record
	for _, owner := range owners {
		if err := owner.Release(); err != nil {
			return err
		}
	}

	if input.nullName {
		return errors.New("modifier name is null after list insertion")
	}
	name := particleModifierCString(input.name)
	bucket := particleModifierNameBucket(name)
	entries := m.buckets[bucket]
	for i := range entries {
		if entries[i].name == name {

			entries[i] = particleModifierNameEntry{name: strings.Clone(name), record: record}
			return nil
		}
	}

	entry := particleModifierNameEntry{name: strings.Clone(name), record: record}
	entries = append(entries, particleModifierNameEntry{})
	copy(entries[1:], entries[:len(entries)-1])
	entries[0] = entry
	m.buckets[bucket] = entries
	m.count++
	return nil
}

func (m *particleModifierNameMap) lookup(name string) (int32, bool) {
	name = particleModifierCString(name)
	for _, entry := range m.buckets[particleModifierNameBucket(name)] {
		if entry.name == name {
			return entry.record, true
		}
	}
	return 0, false
}

func (m *particleModifierNameMap) snapshot() *particleModifierNameMap {
	if m == nil {
		return nil
	}
	out := *m
	out.list = slices.Clone(m.list)
	for i := range m.buckets {
		out.buckets[i] = slices.Clone(m.buckets[i])
	}
	return &out
}

var _ nap.CurrentParticleModifierLookup = (*ParticleInstance)(nil)
var _ nap.CurrentParticleModifierNameLookup = (*ParticleInstance)(nil)

func (e *ParticleInstance) LookupCurrentParticleModifier(systemOccurrence int, name string) (int32, bool, error) {
	return e.LookupCurrentParticleModifierName(systemOccurrence, func() (string, error) {
		return name, nil
	})
}

func (e *ParticleInstance) LookupCurrentParticleModifierName(systemOccurrence int, readName func() (string, error)) (int32, bool, error) {
	if e == nil || !e.modifierLinks.started {
		return 0, false, errors.New("CURRENT particle modifier lookup precedes its physical Link caller")
	}
	if e.currentImport == nil || e.source == nil {
		return 0, false, errors.New("CURRENT particle modifier lookup lacks its import namespace")
	}
	index, exists := e.byOccurrence[systemOccurrence]
	if !exists || index < 0 || index >= len(e.source.Systems) {
		return 0, false, fmt.Errorf("CURRENT occurrence %d has no typed particle System owner", systemOccurrence)
	}
	record := int32(e.source.Systems[index].System)
	actual, err := e.currentImport.RecordOccurrence(int(record))
	if err != nil {
		return 0, false, err
	}
	if actual != systemOccurrence {
		return 0, false, errors.New("CURRENT particle System lookup has a different import occurrence")
	}
	m, exists := e.modifierLinks.names[record]
	if !exists || m == nil {
		return 0, false, fmt.Errorf("CURRENT System #%d has no constructed modifier name map", record)
	}
	if readName == nil {
		return 0, false, errors.New("CURRENT particle modifier lookup lacks its borrowed CString reader")
	}
	name, err := readName()
	if err != nil {
		return 0, false, err
	}
	modifier, found := m.lookup(name)
	return modifier, found, nil
}
