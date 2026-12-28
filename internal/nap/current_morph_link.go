// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"

	"bonasusx5/internal/lsystem"
)

type currentMorphInput interface{ currentMorphInput() }

func (*currentFloatState) currentMorphInput() {}
func (*currentBlend) currentMorphInput()      {}

func (s *currentMorphState) setInput(index uint16, input currentMorphInput) error {
	if int(index) >= len(s.inputs) {
		return unsupportedCurrent("Morph input slot %d has no physical array entry (capacity %d)", index, len(s.inputs))
	}
	switch p := input.(type) {
	case *currentFloatState:
		if p == nil {
			input = nil
		}
	case *currentBlend:
		if p == nil {
			input = nil
		}
	}
	if s.inputs[index] != input {
		s.inputs[index] = input
	}
	return nil
}

func (s *currentMorphState) setData(data *currentMorphData, bound func(*currentMorphData) error) error {
	s.data = data
	for i := len(s.inputs) - 1; i >= 0; i-- {
		s.inputs[i] = nil
	}
	s.inputs = nil
	if data != nil && len(data.weights) != 0 {
		if count := uint16(len(data.weights)); count != 0 {
			s.inputs = make([]currentMorphInput, int(count))
		}
	}
	if bound != nil {
		return bound(data)
	}
	return nil
}

func linkCurrentMorphGeometry(version uint32, target *CurrentGeometryData) {
	if version < 0x0a000110 && target != nil {
		target.maskConsistency(0x0fff, 0x8000)
	}
}

func (s *currentMorphState) linkInputs(version uint32, data *currentMorphData, target *CurrentGeometryData, count uint32, resolve func(uint32) (currentMorphInput, error)) error {
	var bound func(*currentMorphData) error
	if target != nil {
		bound = func(d *currentMorphData) error { return setCurrentMorphBound(target, d) }
	}
	if err := s.setData(data, bound); err != nil {
		return err
	}
	if target != nil {
		s.boundTarget = true
	}
	if version < 0x0a010068 && data != nil {
		for i := range data.weights {
			if i >= len(data.inputs) {
				return unsupportedCurrent("Morph legacy target %d lacks its loaded physical input field", i)
			}
			if err := s.setInput(uint16(i), data.inputs[i]); err != nil {
				return err
			}
		}
	} else {
		for i := uint32(0); i < count; i++ {
			if resolve == nil {
				return fmt.Errorf("Morph Link has no resolver for input %d", i)
			}
			input, err := resolve(i)
			if err != nil {
				return err
			}
			if err = s.setInput(uint16(i), input); err != nil {
				return err
			}
		}
	}
	if version <= 0x0401000c && data != nil {
		return unsupportedCurrent("Morph Link requires its legacy GuaranteeTimeRange suffix")
	}
	return nil
}

func setCurrentMorphBound(target *CurrentGeometryData, data *currentMorphData) error {
	if data == nil || data.source == nil {
		return fmt.Errorf("Morph Bound requires physical MorphData")
	}
	var bound lsystem.SceneBound
	for i, morph := range data.source.Targets {
		if uint64(len(morph.Vectors)) < uint64(data.source.VertexCount) {
			return fmt.Errorf("Morph Bound target %d lacks its physical vertex range", i)
		}
		incoming := lsystem.FitSceneVertexBound(morph.Vectors[:data.source.VertexCount])
		if i == 0 {
			bound = incoming
		} else {
			var err error
			bound, err = lsystem.MergeSceneBounds(bound, incoming, lsystem.DefinitionPrecision24)
			if err != nil {
				return fmt.Errorf("Morph Bound target %d: %w", i, err)
			}
		}
	}
	if target == nil || target.value == nil {
		return fmt.Errorf("Morph Bound requires physical GeometryData")
	}
	target.setBound(NIFBoundingSphere{Center: NIFVec3{X: bound.Center[0], Y: bound.Center[1], Z: bound.Center[2]}, Radius: bound.Radius})
	return nil
}
