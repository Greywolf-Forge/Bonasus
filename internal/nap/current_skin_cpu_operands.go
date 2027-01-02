// SPDX-License-Identifier: MIT
package nap

import (
	"math"
	"slices"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/silvestris"
)

type currentSkinCPUReadOperands interface {
	skinCPUData() *NIFSkinDataRaw
	skinCPUBoneCount() int
	skinCPUDataCount() int
	skinCPURootWorld() (lsystem.DefinitionTransform, error)
	skinCPUBoneWorld(int) (lsystem.DefinitionTransform, error)
}

func (s *currentSkinState) skinCPUData() *NIFSkinDataRaw {
	if s == nil || s.data == nil {
		return nil
	}
	return &s.data.value
}
func (s *currentSkinState) skinCPUBoneCount() int { return len(s.bones) }
func (s *currentSkinState) skinCPUDataCount() int {
	if s.data.boneCountKnown {
		return int(s.data.boneCount)
	}
	return len(s.data.value.Bones)
}

func completeSkinCPUData(read currentSkinCPUReadOperands) bool {
	data := read.skinCPUData()
	return data != nil && data.HasVertexWeights && len(data.Bones) == read.skinCPUDataCount() && len(data.Bones) <= read.skinCPUBoneCount()
}
func (s *currentSkinState) skinCPURootWorld() (lsystem.DefinitionTransform, error) {
	return s.root.world()
}
func (s *currentSkinState) skinCPUBoneWorld(index int) (lsystem.DefinitionTransform, error) {
	return s.bones[index].world()
}

type currentSkinWorldObservation struct {
	value lsystem.DefinitionTransform
	err   error
}

func (d *currentSkinData) captureDrawHeader() *NIFSkinDataRaw {
	memo := silvestris.X2() && d.current != nil && !d.current.snapshot && !d.current.terminal
	if memo && d.drawHeader != nil && sameSkinHeader(d.drawHeader, &d.value) {
		return d.drawHeader
	}
	value := d.value
	value.Bones = slices.Clone(value.Bones)
	if memo {
		d.drawHeader = &value
	}
	return &value
}

func sameSkinHeader(a, b *NIFSkinDataRaw) bool {
	if a.LegacyPartition != b.LegacyPartition || a.RecordIndex != b.RecordIndex ||
		a.HasVertexWeights != b.HasVertexWeights || !sameRawTransform(&a.Transform, &b.Transform) ||
		len(a.Bones) != len(b.Bones) || (a.Bones == nil) != (b.Bones == nil) {
		return false
	}
	for i := range a.Bones {
		x, y := &a.Bones[i], &b.Bones[i]
		if x.DeclaredWeightCount != y.DeclaredWeightCount ||
			!sameRawTransform(&x.Transform, &y.Transform) ||
			!sameProjectedVec3(x.Bounds.Center, y.Bounds.Center) ||
			math.Float32bits(x.Bounds.Radius) != math.Float32bits(y.Bounds.Radius) {
			return false
		}

		if x.Weights != nil || y.Weights != nil {
			if len(x.Weights) != len(y.Weights) || cap(x.Weights) != cap(y.Weights) ||
				len(x.Weights) == 0 || &x.Weights[0] != &y.Weights[0] {
				return false
			}
		}
	}
	return true
}

func sameRawTransform(a, b *NIFTransformRaw) bool {
	if math.Float32bits(a.Scale) != math.Float32bits(b.Scale) ||
		!sameProjectedVec3(a.Translation, b.Translation) {
		return false
	}
	for i, v := range a.Rotation {
		if math.Float32bits(v) != math.Float32bits(b.Rotation[i]) {
			return false
		}
	}
	return true
}

type currentSkinCPUFrozenOperands struct {
	data          *NIFSkinDataRaw
	dataBoneCount uint32
	countKnown    bool
	root          currentSkinWorldObservation
	bones         []currentSkinWorldObservation
	projected     *skinCPUAccumulation
}

func captureCurrentSkinCPUOperands(state *currentSkinState) currentSkinCPUFrozenOperands {
	var out currentSkinCPUFrozenOperands
	if state == nil {
		return out
	}
	if state.data != nil {
		out.data = state.data.captureDrawHeader()
		out.dataBoneCount, out.countKnown = state.data.boneCount, state.data.boneCountKnown
	}
	out.root.value, out.root.err = state.root.world()
	out.bones = make([]currentSkinWorldObservation, len(state.bones))
	for index, ref := range state.bones {
		out.bones[index].value, out.bones[index].err = ref.world()
	}
	return out
}
func (o *currentSkinCPUFrozenOperands) skinCPUData() *NIFSkinDataRaw { return o.data }
func (o *currentSkinCPUFrozenOperands) skinCPUBoneCount() int        { return len(o.bones) }
func (o *currentSkinCPUFrozenOperands) skinCPUDataCount() int {
	if o.countKnown {
		return int(o.dataBoneCount)
	}
	return len(o.data.Bones)
}
func (o *currentSkinCPUFrozenOperands) skinCPURootWorld() (lsystem.DefinitionTransform, error) {
	return o.root.value, o.root.err
}
func (o *currentSkinCPUFrozenOperands) skinCPUBoneWorld(index int) (lsystem.DefinitionTransform, error) {
	return o.bones[index].value, o.bones[index].err
}

type currentSkinCPUStreamOperands struct {
	plotContour *CurrentGeometryAllocation
	data        *CurrentGeometryData
	selected    bool
	skin        CurrentSkinRendererBorrow
	skinErr     error
	cache       *currentSkinCache
	read        currentSkinCPUReadOperands
}
