// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

type currentMorphData struct {
	life                     *currentAnimationLifetime
	record                   int
	loaded                   bool
	targetCount              uint32
	scalars                  []*currentScalarInterpolator
	targetLife               []currentPhysicalMorphTarget
	arrayPresent, arrayFreed bool
	destroyTarget            int
	pendingKeys              *currentTransformKeyLoad
	pendingVectors           *currentMorphVectorLoad
	source                   *KFMorphData
	weights                  []float32
	relative                 bool
	names                    []currentMorphTargetName
	inputs                   []*currentFloatState
}

func newCurrentMorphData(source *KFMorphData) (*currentMorphData, error) {
	if source == nil {
		return nil, fmt.Errorf("morph input has no physical Data")
	}
	data := &currentMorphData{source: source, weights: make([]float32, len(source.Targets)), relative: source.RelativeTargets == 1}
	for i, target := range source.Targets {
		if uint64(len(target.Vectors)) != uint64(source.VertexCount) {
			return nil, fmt.Errorf("morph target %d has %d vectors for source count %d", i, len(target.Vectors), source.VertexCount)
		}
		data.weights[i] = target.Weight
	}
	return data, nil
}

func (d *currentMorphData) clone() *currentMorphData {
	if d == nil {
		return nil
	}
	out := *d
	out.weights = append([]float32(nil), d.weights...)
	out.inputs = make([]*currentFloatState, len(d.inputs))
	inputs := make(map[*currentFloatState]*currentFloatState)
	for i, input := range d.inputs {
		if input == nil {
			continue
		}
		copy := inputs[input]
		if copy == nil {
			state := *input
			copy = &state
			inputs[input] = copy
		}
		out.inputs[i] = copy
	}
	return &out
}

func morphAddVertex24(destination, source [3]float32, weight float32) [3]float32 {
	x := pc24.Mul(float64(weight), float64(source[0]))
	y := pc24.Mul(float64(weight), float64(source[1]))
	z := float64(float32(pc24.Mul(float64(weight), float64(source[2]))))
	return [3]float32{
		float32(pc24.Add(x, float64(destination[0]))),
		float32(pc24.Add(y, float64(destination[1]))),
		float32(pc24.Add(z, float64(destination[2]))),
	}
}
func morphAddVertices24(destination, source [][3]float32, weight float32) {
	for i := range destination {
		destination[i] = morphAddVertex24(destination[i], source[i], weight)
	}
}

type currentMorphSink struct {
	vertices      [][3]float32
	lookup        func(uint16) error
	writeVertices func(source [][3]float32, weight float32, clear bool) error
	markDirty     func()
	normals       func() error
}

type currentMorphState struct {
	data            *currentMorphData
	flags           uint16
	dirty, additive bool
	inputs          []currentMorphInput
	boundTarget     bool
}

func (s *currentMorphState) deform(sink currentMorphSink, at float32, sample func(uint16, float32) (float32, bool, error)) (bool, error) {
	if !s.dirty {
		return false, nil
	}
	if s.data == nil || s.data.source == nil {
		return false, fmt.Errorf("dirty morph controller has no physical Data")
	}
	d := s.data
	if len(d.weights) != len(d.source.Targets) {
		return false, fmt.Errorf("morph physical weight array does not match source targets")
	}
	if len(sink.vertices) > math.MaxUint16 {
		return false, fmt.Errorf("morph Geometry.Data vertex count exceeds source uint16")
	}
	if sink.markDirty == nil {
		return false, fmt.Errorf("morph visit lacks its physical Geometry.Data dirty setter")
	}

	for index := range d.weights {
		if sink.lookup != nil {
			if err := sink.lookup(uint16(index)); err != nil {
				return false, err
			}
		}
		if index == 0 && d.relative {
			if s.additive {
				d.weights[index] = 0
			} else {
				d.weights[index] = 1
			}
			continue
		}
		if sample != nil {
			value, valid, err := sample(uint16(index), at)
			if err != nil {
				return false, err
			}
			if valid {
				d.weights[index] = value
			}
		}
	}
	write := sink.writeVertices
	if write == nil {
		write = func(source [][3]float32, weight float32, erase bool) error {
			if erase {
				clear(sink.vertices)
				return nil
			}
			for index := range sink.vertices {
				if index >= len(source) {
					return fmt.Errorf("morph target lacks reached position %d", index)
				}
				sink.vertices[index] = morphAddVertex24(sink.vertices[index], source[index], weight)
			}
			return nil
		}
	}
	if !s.additive {
		if err := write(nil, 0, true); err != nil {
			return false, err
		}
	}
	threshold := math.Float32frombits(0x3a83126f)
	for index, weight := range d.weights {

		if weight >= threshold || weight <= -threshold {
			if err := write(d.source.Targets[index].Vectors, weight, false); err != nil {
				return false, err
			}
		}
	}
	sink.markDirty()
	if s.flags&1 != 0 && sink.normals != nil {
		if err := sink.normals(); err != nil {
			return true, err
		}
	}
	s.dirty = false
	return true, nil
}
