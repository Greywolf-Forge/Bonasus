// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"
	"strings"
)

type currentMorphTargetName struct {
	value   string
	present bool
}

func loadCurrentMorphData(source *KFMorphData, version uint32) (*currentMorphData, error) {
	if source == nil {
		return nil, fmt.Errorf("Morph Load lacks its source Data")
	}
	data := &currentMorphData{
		source: source, weights: make([]float32, len(source.Targets)),
		relative: source.RelativeTargets == 1,
		names:    make([]currentMorphTargetName, len(source.Targets)),
		inputs:   make([]*currentFloatState, len(source.Targets)),
	}
	for i := range source.Targets {
		target := &source.Targets[i]
		if version < 0x0a010068 {
			input, err := loadCurrentMorphFloat(&target.Keys)
			if err != nil {
				return data, fmt.Errorf("Morph Load target %d: %w", i, err)
			}
			data.inputs[i] = input
			data.names[i] = currentMorphTargetName{fmt.Sprintf("MT %d", i), true}

		} else {
			if target.Name != "" {
				name, _, _ := strings.Cut(target.Name, "\x00")
				data.names[i] = currentMorphTargetName{name, true}
			}
			data.weights[i] = target.Weight
		}
		if uint64(len(target.Vectors)) != uint64(source.VertexCount) {
			return data, fmt.Errorf("Morph Load target %d has %d vectors for count %d", i, len(target.Vectors), source.VertexCount)
		}
	}
	return data, nil
}

func loadCurrentMorphFloat(keys *KFTrack) (*currentFloatState, error) {
	if len(keys.Keys) == 0 {

		return nil, nil
	}
	if keys.Mode != 1 && keys.Mode != 2 && keys.Mode != 3 && keys.Mode != 5 {
		return nil, unsupportedCurrent("Morph Float Load requires key type %d loader", keys.Mode)
	}
	value, retained := currentMorphFloatPose(keys)
	input, err := prepareCurrentFloat(-1, value, retained)
	if err != nil {
		return nil, err
	}
	return &currentFloatState{source: input, value: value, last: -math.MaxFloat32}, nil
}

func currentMorphFloatPose(keys *KFTrack) (float32, *KFTrack) {
	value := float32(-math.MaxFloat32)
	retained := keys
	collapse := len(keys.Keys) == 1
	if !collapse && (keys.Mode == 1 || keys.Mode == 5) {
		collapse = true
		for _, key := range keys.Keys[1:] {
			if key.Value[0] != keys.Keys[0].Value[0] {
				collapse = false
				break
			}
		}
	}
	if collapse {
		value, retained = keys.Keys[0].Value[0], nil
	}
	return value, retained
}
