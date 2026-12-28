// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func countFFontQuads(units []uint16) (uint32, error) {
	units = ffontTerminatedSpan(units)
	var count uint32
	for i := 0; i < len(units); i++ {
		if units[i] == '<' {
			tag, err := scanFFontTag(units[i:])
			if err != nil {
				return 0, err
			}
			i += tag.consumed
			if i >= len(units) {
				break
			}
		}
		if units[i] == ' ' || units[i] == '\n' {
			continue
		}
		if count == math.MaxUint32 {
			return 0, errors.New("FFont quad census leaves the source DWORD count domain")
		}
		count++
	}
	return count, nil
}

func (f *FFont) applyLayoutTag(units []uint16) (consumed int, err error) {
	tag, err := scanFFontTag(units)
	if err != nil {
		return 0, err
	}
	switch tag.kind {
	case ffontRestoreColor:
		f.workingColor.X = f.savedColor.X
		f.workingColor.Y = f.savedColor.Y
		f.workingColor.Z = f.savedColor.Z
		f.workingColor.W = f.savedColor.W
	case ffontSetColor:

		f.workingColor.X = ffontColorComponent(tag.components[0])
		f.workingColor.Y = ffontColorComponent(tag.components[1])
		f.workingColor.Z = ffontColorComponent(tag.components[2])
		f.workingColor.W = ffontColorComponent(tag.components[3])
	}
	return tag.consumed, nil
}

func ffontColorComponent(value int32) float32 {
	scale := math.Float32frombits(0x3b808081)
	return float32(pc24.MulWide(float64(value), float64(scale)))
}

func ffontInitialCenter(width float32) (float32, error) {
	if math.IsNaN(float64(width)) || math.IsInf(float64(width), 0) {
		return 0, errors.New("FFont initial center requires the admitted finite CRT modf domain")
	}
	half := pc24.Mul(float64(width), .5)
	return float32(ffontSub(.5, math.Trunc(half))), nil
}

func ffontLineCenter(width float32) float32 {
	half := pc24.Mul(float64(width), .5)
	return float32(ffontSub(.5, half))
}

func (f *FFont) glyphColor(unit uint16) (nap.NIFVec4, error) {
	tint := gametext.FFontTintable(unit)
	if tint {
		excluded, err := f.excludes(unit)
		if err != nil {
			return nap.NIFVec4{}, err
		}
		tint = !excluded
	}
	if tint {
		return f.workingColor, nil
	}
	return nap.NIFVec4{X: 1, Y: 1, Z: 1, W: f.workingColor.W}, nil
}
