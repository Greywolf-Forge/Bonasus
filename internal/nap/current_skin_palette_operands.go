// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/lsystem"
)

type currentSkinPaletteReadOperands interface {
	currentSkinCPUReadOperands
	skinPaletteBoneCount() uint32
}

func (s *currentSkinState) skinPaletteBoneCount() uint32 { return s.data.boneCount }

type currentSkinPaletteFrozenOperands struct {
	currentSkinCPUFrozenOperands
	dataBoneCount uint32
	rows3         skinPaletteProjection
}

func captureCurrentSkinPaletteOperands(state *currentSkinState) currentSkinPaletteFrozenOperands {
	out := currentSkinPaletteFrozenOperands{
		currentSkinCPUFrozenOperands: captureCurrentSkinCPUOperands(state),
	}
	if state != nil && state.data != nil {
		out.dataBoneCount = state.data.boneCount
	}
	return out
}

func (o *currentSkinPaletteFrozenOperands) skinPaletteBoneCount() uint32 {
	return o.dataBoneCount
}

type skinPaletteProjection struct {
	world  [13]uint32
	words  []uint32
	scaled bool
}

func skinWorldBits(world *lsystem.DefinitionTransform) (out [13]uint32) {
	for i, v := range world.Rotation {
		out[i] = math.Float32bits(v)
	}
	for i, v := range world.Translation {
		out[i+9] = math.Float32bits(v)
	}
	out[12] = math.Float32bits(world.Scale)
	return
}

func (o *currentSkinPaletteFrozenOperands) projectRows3(world *lsystem.DefinitionTransform) {
	o.rows3 = skinPaletteProjection{}
	n := o.dataBoneCount
	if n == 0 || o.data == nil || uint64(n) > uint64(len(o.bones)) || uint64(n) > uint64(len(o.data.Bones)) {
		return
	}
	size, err := skinPaletteAllocationBytes(n, 3)
	if err != nil {
		return
	}
	b, scale, err := skinPaletteBasis(o, &SkinPaletteRequest{World: world, Format: 3, Transpose: true})
	if err != nil {
		return
	}
	scratch := currentSkinPaletteBuffer{words: make([]uint32, size/4)}
	scale, err = writeSkinPaletteBones(&scratch, o, n, b, 3, true, false, scale)
	if err == nil {
		o.rows3 = skinPaletteProjection{world: skinWorldBits(world), words: scratch.words, scaled: scale}
	}
}

func (o *currentSkinPaletteFrozenOperands) copyRows3(dst *currentSkinPaletteBuffer, request *SkinPaletteRequest) bool {
	p := &o.rows3
	if len(p.words) == 0 || request.Format != 3 || request.BoneMatrix || request.World == nil ||
		uint64(len(p.words)) != uint64(o.dataBoneCount)*12 || dst == nil || dst.released ||
		len(dst.words) < len(p.words) || p.world != skinWorldBits(request.World) {
		return false
	}
	copy(dst.words, p.words)
	return true
}
