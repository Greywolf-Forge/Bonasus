// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
)

type currentBoneLODPair[AV, Skin comparable] struct {
	shape AV
	skin  Skin

	null, freed bool
}

type currentBoneLODArray[T any] struct {
	slots []T
	size  uint16
}

type currentBoneLODState[AV, Skin comparable] struct {
	current int16
	numLODs uint16
	nodes   currentBoneLODArray[[]AV]
	shapes  currentBoneLODArray[[]currentBoneLODPair[AV, Skin]]
	tail    []AV
	source  *KFBoneLODController
}

func newCurrentBoneLOD[AV, Skin comparable]() *currentBoneLODState[AV, Skin] {
	return &currentBoneLODState[AV, Skin]{current: -1}
}

func (s *currentBoneLODState[AV, Skin]) load(source *KFBoneLODController) error {
	if source == nil {
		return fmt.Errorf("BoneLOD Load lacks immutable source")
	}
	if s.source != nil {
		return unsupportedCurrent("BoneLOD Load requires its fresh physical controller")
	}
	if len(source.NodeGroups) > math.MaxUint16 || len(source.ShapeGroups) > math.MaxUint16 {
		return unsupportedCurrent("BoneLOD outer group extent exceeds native WORD capacity")
	}
	if uint64(len(source.Shapes)) > math.MaxUint32 {
		return unsupportedCurrent("BoneLOD tail exceeds native DWORD extent")
	}
	for _, group := range source.NodeGroups {
		if uint64(len(group)) > math.MaxUint32 {
			return unsupportedCurrent("BoneLOD node group exceeds native DWORD extent")
		}
	}
	for _, group := range source.ShapeGroups {
		if uint64(len(group)) > math.MaxUint32 {
			return unsupportedCurrent("BoneLOD shape group exceeds native DWORD extent")
		}
	}
	s.current, s.numLODs = int16(source.LOD), uint16(source.NumLODs)
	s.nodes = currentBoneLODArray[[]AV]{slots: make([][]AV, len(source.NodeGroups)), size: uint16(len(source.NodeGroups))}
	for i, g := range source.NodeGroups {
		s.nodes.slots[i] = make([]AV, len(g))
	}
	s.shapes = currentBoneLODArray[[]currentBoneLODPair[AV, Skin]]{slots: make([][]currentBoneLODPair[AV, Skin], len(source.ShapeGroups)), size: uint16(len(source.ShapeGroups))}
	for i, g := range source.ShapeGroups {
		s.shapes.slots[i] = make([]currentBoneLODPair[AV, Skin], len(g))
	}
	s.tail = make([]AV, len(source.Shapes))
	s.source = source
	return nil
}

type currentBoneLODMemory[AV, Skin comparable] struct {
	flags      func(AV, uint16, uint16) error
	skinSlot   func(AV) (*Skin, error)
	assignSkin func(*Skin, Skin) error

	assignPair     func(*Skin, Skin) error
	assignGeometry func(AV, Skin) error
}

func (m currentBoneLODMemory[AV, Skin]) writeFlags(object AV, clearMask, setMask uint16) error {
	if m.flags == nil {
		return unsupportedCurrent("BoneLOD has no physical AV flag setter")
	}
	return m.flags(object, clearMask, setMask)
}

func (m currentBoneLODMemory[AV, Skin]) assign(slot *Skin, value Skin) error {
	if slot == nil {
		return unsupportedCurrent("BoneLOD has no physical Skin reference slot")
	}
	if m.assignPair != nil {
		return m.assignPair(slot, value)
	}
	if *slot == value {
		return nil
	}
	if m.assignSkin == nil {
		return unsupportedCurrent("BoneLOD has no physical Skin assignment operator")
	}
	return m.assignSkin(slot, value)
}

func (s *currentBoneLODState[AV, Skin]) link(resolveAV func(int32) (AV, error), resolveSkin func(int32) (Skin, error), memory currentBoneLODMemory[AV, Skin]) error {
	if s.source == nil || resolveAV == nil || resolveSkin == nil {
		return unsupportedCurrent("BoneLOD Link lacks its source/object resolver")
	}
	for i, g := range s.source.NodeGroups {
		for j, id := range g {
			value, err := resolveAV(id)
			if err != nil {
				return err
			}
			s.nodes.slots[i][j] = value
		}
	}
	for i, g := range s.source.ShapeGroups {
		for j, refs := range g {
			pair := &s.shapes.slots[i][j]
			if pair.null || pair.freed {
				return unsupportedCurrent("BoneLOD Link reached a NULL/freed pair")
			}
			shape, err := resolveAV(refs[0])
			if err != nil {
				return err
			}
			pair.shape = shape
			skin, err := resolveSkin(refs[1])
			if err != nil {
				return err
			}
			if err := memory.assign(&pair.skin, skin); err != nil {
				return err
			}
		}
	}
	for i, id := range s.source.Shapes {
		value, err := resolveAV(id)
		if err != nil {
			return err
		}
		s.tail[i] = value
	}
	return nil
}

func (s *currentBoneLODState[AV, Skin]) set(request int32, memory currentBoneLODMemory[AV, Skin]) (bool, error) {
	if s.numLODs == 0 || int32(s.current) == request {
		return false, nil
	}
	if request != -1 && (request < -1 || uint32(request) >= uint32(s.numLODs)) {
		return false, nil
	}
	latch := false
	for i := 0; i < int(s.nodes.size); i++ {
		if i >= len(s.nodes.slots) {
			return false, unsupportedCurrent("BoneLOD node group exceeds its physical allocation")
		}
		group := s.nodes.slots[i]
		if group == nil {
			continue
		}
		if int32(i) == request {
			latch = true
		}
		for _, node := range group {
			clearMask, setMask := uint16(2), uint16(0)
			if latch {
				clearMask, setMask = 0, 2
			}
			if err := memory.writeFlags(node, clearMask, setMask); err != nil {
				return false, err
			}
		}
	}
	for _, shape := range s.tail {
		if err := memory.writeFlags(shape, 2, 1); err != nil {
			return false, err
		}
	}
	if request != -1 {
		if uint32(request) >= uint32(len(s.shapes.slots)) {
			return false, unsupportedCurrent("BoneLOD selected shape slot exceeds its physical allocation")
		}
		for _, pair := range s.shapes.slots[request] {
			if pair.null || pair.freed {
				return false, unsupportedCurrent("BoneLOD setter reached a NULL/freed pair")
			}
			if err := memory.writeFlags(pair.shape, 1, 2); err != nil {
				return false, err
			}
			if memory.assignGeometry != nil {
				if err := memory.assignGeometry(pair.shape, pair.skin); err != nil {
					return false, err
				}
				continue
			}
			if memory.skinSlot == nil {
				return false, unsupportedCurrent("BoneLOD has no physical Geometry Skin slot")
			}
			slot, err := memory.skinSlot(pair.shape)
			if err != nil {
				return false, err
			}
			if err := memory.assign(slot, pair.skin); err != nil {
				return false, err
			}
		}
	}
	s.current = int16(request)
	return true, nil
}

func (s *currentBoneLODState[AV, Skin]) postLink(memory currentBoneLODMemory[AV, Skin]) (bool, error) {
	request := int32(s.current)
	s.current = -1
	return s.set(request, memory)
}

func (s *currentBoneLODState[AV, Skin]) update(override int32, memory currentBoneLODMemory[AV, Skin]) (bool, error) {
	if override == -1 || override == int32(s.current) {
		return false, nil
	}
	if override > int32(s.numLODs) {
		override = int32(s.numLODs) - 1
	}
	if override == int32(s.current) {
		return false, nil
	}
	return s.set(override, memory)
}
