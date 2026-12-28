// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

type currentKFMorphFile struct {
	data        map[int32]*currentMorphData
	controllers map[int32]*currentCreatedMorph
	issue       error
}

type currentCreatedMorph struct {
	control currentInlineMorph
	time    inlineState
}

func (a *CurrentActor) prepareKFMorphFile(file *KFFile) (*currentKFMorphFile, error) {
	if file == nil {
		return nil, errors.New("managed Morph has no loaded KF file")
	}
	if old := a.morphFiles[file]; old != nil {
		return old, old.issue
	}
	loaded := &currentKFMorphFile{data: make(map[int32]*currentMorphData), controllers: make(map[int32]*currentCreatedMorph)}
	if a.morphFiles == nil {
		a.morphFiles = make(map[*KFFile]*currentKFMorphFile)
	}
	a.morphFiles[file] = loaded

	for index, record := range file.Records {
		if record.Type != "NiMorphData" {
			continue
		}
		data, err := loadCurrentMorphData(record.Morph, file.VersionCode)
		loaded.data[int32(index)] = data
		if data != nil {
			for target, input := range data.inputs {
				if input == nil {
					continue
				}
				if a.floats == nil {
					a.floats = make(currentKFFloats)
				}
				identity := currentKFInputIdentity{file: file, record: int32(index), constructed: true, morphTarget: uint32(target)}
				a.floats[identity] = input
			}
		}
		if err != nil {
			loaded.issue = fmt.Errorf("managed Morph Data #%d Load: %w", index, err)
			return loaded, loaded.issue
		}
	}
	return loaded, nil
}

func (a *CurrentActor) prepareKFMorphCandidate(file *KFFile, record int32) (*currentCreatedMorph, error) {
	loaded, err := a.prepareKFMorphFile(file)
	if err != nil {
		return nil, err
	}
	if old := loaded.controllers[record]; old != nil {
		return old, old.control.issue
	}
	if record < 0 || int(record) >= len(file.Records) {
		return nil, errors.New("managed Morph candidate outside loaded file")
	}
	source := &file.Records[record]
	if source.Type != "NiGeomMorpherController" || source.Controller == nil || source.Morpher == nil {
		return nil, errors.New("managed Morph candidate lacks its typed source")
	}
	clock := *source.Controller
	if clock.Next != -1 || clock.Target != -1 {
		return nil, unsupportedCurrent("managed Morph KF candidate requires its linked source Next/Target owner")
	}
	flags, err := currentControllerLoadFlags(file.VersionCode, clock.Flags, 0x8c, clock.Backwards)
	if err != nil {
		return nil, err
	}
	clock.Flags, err = currentInterpControllerLoadFlags(file.VersionCode, flags.flags, clock.ManagerControlledByte)
	if err != nil {
		return nil, err
	}
	morphFlags := source.Morpher.Flags
	if flags.legacyWritten {
		morphFlags = (flags.legacyFlags >> 5) & 0x3f
	}
	candidate := &currentCreatedMorph{control: currentInlineMorph{channel: -1, clock: clock,
		state: currentMorphState{flags: morphFlags}, always: source.Morpher.AlwaysUpdate != 0}, time: newInlineState(clock)}
	loaded.controllers[record] = candidate
	ref := source.Morpher.Data
	if ref < -1 || (ref >= 0 && loaded.data[ref] == nil) {
		candidate.control.issue = fmt.Errorf("managed Morph candidate has invalid Data #%d", ref)
		return candidate, candidate.control.issue
	}
	data := loaded.data[ref]
	candidate.control.issue = candidate.control.state.linkInputs(file.VersionCode, data, nil,
		uint32(len(source.Morpher.Interpolators)), func(slot uint32) (currentMorphInput, error) {
			ref := source.Morpher.Interpolators[slot]
			if ref == -1 {
				return nil, nil
			}
			identity := currentKFInputIdentity{file: file, record: ref}
			if err := a.floats.bindIdentity(identity); err != nil {
				return nil, err
			}
			return a.floats[identity], nil
		})
	candidate.control.linked = candidate.control.issue == nil
	return candidate, candidate.control.issue
}

func currentMorphTargetSlot(data *currentMorphData, request currentMorphTargetName) (uint16, bool, error) {
	if !request.present {
		return math.MaxUint16, false, nil
	}
	if data == nil || data.source == nil {
		return 0, false, unsupportedCurrent("Morph name lookup reaches absent physical Data")
	}
	for index := range data.source.Targets {
		if index > math.MaxUint16 {
			return 0, false, unsupportedCurrent("Morph input-name WORD cursor would wrap before its DWORD target count")
		}
		if index >= len(data.names) || !data.names[index].present {
			return 0, false, unsupportedCurrent("Morph input-name lookup reaches a NULL physical C string")
		}
		if currentMorphCNameEqual(data.names[index].value, request.value) {
			slot := uint16(index)
			return slot, slot != math.MaxUint16, nil
		}
	}
	if len(data.source.Targets) > math.MaxUint16 {
		return 0, false, unsupportedCurrent("Morph input-name WORD cursor would wrap before its DWORD target count")
	}
	return math.MaxUint16, false, nil
}

func currentMorphCNameEqual(a, b string) bool {
	a, _, _ = strings.Cut(a, "\x00")
	b, _, _ = strings.Cut(b, "\x00")
	if len(a) != len(b) {
		return false
	}
	lower := func(c byte) byte {
		if c >= 'A' && c <= 'Z' {
			return c + ('a' - 'A')
		}
		return c
	}
	for index := range len(a) {
		if lower(a[index]) != lower(b[index]) {
			return false
		}
	}
	return true
}

type currentLegacyControlledBlock struct {
	head        int
	names       [5]string
	input       currentKFInputIdentity
	null, morph bool
}

func (f *KFFile) legacyControlledBlocks(sequence *KFSequence) ([]currentLegacyControlledBlock, bool, error) {
	var authored []currentLegacyControlledBlock
	hasMorph := false
	for index, block := range sequence.Blocks {
		names, err := f.runtimeBlockNames(block)
		if err != nil {
			return nil, hasMorph, fmt.Errorf("legacy KF head %d: %w", index, err)
		}
		if names[2] != "NiGeomMorpherController" {
			authored = append(authored, currentLegacyControlledBlock{head: index, names: names})
			continue
		}
		hasMorph = true
		head := &f.Records[block.Controller]
		if head.Morpher == nil {
			return nil, hasMorph, errors.New("legacy Morph lacks its typed controller")
		}
		ref := head.Morpher.Data
		if ref == -1 {
			continue
		}
		if ref < 0 || int(ref) >= len(f.Records) || f.Records[ref].Type != "NiMorphData" || f.Records[ref].Morph == nil {
			return nil, hasMorph, errors.New("legacy Morph count has no physical Data")
		}
		data := f.Records[ref].Morph
		for target := range int(uint16(len(data.Targets))) {
			current := currentLegacyControlledBlock{head: index, names: names, morph: true,
				input: currentKFInputIdentity{file: f, record: ref, constructed: true, morphTarget: uint32(target)},
				null:  len(data.Targets[target].Keys.Keys) == 0}
			current.names[4] = fmt.Sprintf("MT %d", target)
			authored = append(authored, current)
		}
	}
	if len(authored) > math.MaxUint16 {
		return nil, hasMorph, unsupportedCurrent("legacy PostLink controlled capacity exceeds its qualified WORD layout")
	}
	physical := make([]currentLegacyControlledBlock, len(authored))
	for index := range physical {
		physical[index].head, physical[index].null = -1, true
	}
	free := 0
	for _, current := range authored {
		physical[free] = current
		if !current.null {
			free++
		}
	}
	return physical, hasMorph, nil
}
