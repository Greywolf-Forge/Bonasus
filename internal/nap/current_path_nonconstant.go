// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (p *currentTransformInterpolator) pathNonconstantVelocity(amount float32) (uint32, uint32, float32, error) {
	v := p.path
	d, err := p.pathUpdateData(&v.path, "NiPosData")
	if err != nil {
		return 0, 0, 0, err
	}
	var keys []KFKey
	var stride uint8
	var strideKnown bool
	var mode uint32
	if d != nil && d.payloadPresent {
		keys, stride, strideKnown, mode = d.track.Keys, d.stride, d.strideKnown, d.track.Mode
	}
	if uint64(len(keys)) > math.MaxUint32 {
		return 0, 0, 0, unsupportedCurrent("Path key count exceeds its physical DWORD")
	}
	count := uint32(len(keys))

	timeAt := func(index uint32) (float32, error) {
		if len(keys) == 0 {
			return 0, unsupportedCurrent("Path nonconstant selector reached unavailable key time")
		}
		if index == 0 {
			return keys[0].Time, nil
		}
		expected, strideErr := currentKeyDataStride("NiPosData", mode)
		if strideErr != nil || !strideKnown || stride != expected {
			return 0, unsupportedCurrent("Path nonconstant selector reached unqualified physical Pos stride")
		}
		offset := index * uint32(stride)
		if offset%uint32(stride) != 0 {
			return 0, unsupportedCurrent("Path nonconstant selector reached an unrepresented key-buffer word")
		}
		physical := offset / uint32(stride)
		if uint64(physical) >= uint64(len(keys)) {
			return 0, unsupportedCurrent("Path nonconstant selector reached unavailable key time")
		}
		return keys[physical].Time, nil
	}
	first, err := timeAt(0)
	if err != nil {
		return 0, 0, 0, err
	}
	if amount <= first {
		return 0, 1, 0, nil
	}
	last, err := timeAt(count - 1)
	if err != nil {
		return 0, 0, 0, err
	}
	if amount >= last {
		return count - 2, count - 1, 1, nil
	}
	left := v.cursors[0]
	right := math.Float32bits(amount)
	wrapped := false
	for left < count-1 {
		begin, err := timeAt(left)
		if err != nil {
			return 0, 0, 0, err
		}
		found := amount == begin
		if !found && amount > begin {
			end, err := timeAt(left + 1)
			if err != nil {
				return 0, 0, 0, err
			}
			found = amount < end
		}
		if found {
			v.cursors[0] = left
			right = left + 1
			break
		}
		if left == count-2 && !wrapped {
			left, wrapped = 0, true
		} else {
			left++
		}
	}
	begin, err := timeAt(left)
	if err != nil {
		return 0, 0, 0, err
	}
	numerator := currentX87Sub(float64(amount), float64(begin))
	end, err := timeAt(right)
	if err != nil {
		return 0, 0, 0, err
	}

	denominator := currentX87Sub(float64(end), float64(begin))
	return left, right, float32(pc24.X87Div(numerator, denominator)), nil
}
