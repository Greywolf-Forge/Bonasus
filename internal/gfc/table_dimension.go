// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"
)

type TableWeightedDimension struct{ Amount, Minimum, Maximum int32 }

func ResolveTableWeighted(available int32, dimensions []TableWeightedDimension) ([]int32, error) {
	if available < 0 {
		return nil, errors.New("negative table axis client interval")
	}
	if int64(len(dimensions)) > math.MaxInt32 {
		return nil, errors.New("table axis exceeds source signed descriptor count")
	}
	sign := int32(0)
	for _, d := range dimensions {
		if d.Minimum < 0 || d.Maximum < d.Minimum {
			return nil, errors.New("invalid table weighted pixel bounds")
		}
		if d.Amount == math.MinInt32 {
			return nil, errors.New("table weighted source NEG32 overflow is not bound")
		}
		nextSign := int32(0)
		if d.Amount < 0 {
			nextSign = -1
		} else if d.Amount > 0 {
			nextSign = 1
		}
		if sign != 0 && nextSign != 0 && sign != nextSign {
			return nil, errors.New("mixed-sign table weighted dimensions are not bound")
		}
		if nextSign != 0 {
			sign = nextSign
		}
	}
	widths := make([]int32, len(dimensions))
	pending := make([]bool, len(dimensions))
	var allocated, weightSum, negative int64
	for i, d := range dimensions {
		pending[i] = true
		weightSum -= int64(d.Amount)
	}
	remaining := len(dimensions)
	for remaining > 0 {
		room := max(0, int64(available)-allocated)

		var resolvedWeight, resolvedExtent int64
		resolved := 0
		for i, d := range dimensions {
			if !pending[i] {
				continue
			}
			var candidate int64
			if d.Amount != 0 && room > 0 {
				if weightSum == 0 {
					return nil, errors.New("table weighted axis has a zero source divisor")
				}
				candidate = (-int64(d.Amount) * room) / weightSum
			}
			switch {
			case candidate >= int64(d.Maximum):
				widths[i] = d.Maximum
				pending[i] = false
			case candidate < int64(d.Minimum):
				widths[i] = d.Minimum
				pending[i] = false
				if d.Amount < 0 {
					negative++
				}
			default:
				widths[i] = int32(candidate)
				continue
			}
			resolved++
			resolvedExtent += int64(widths[i])
			resolvedWeight -= int64(d.Amount)
		}
		if resolved == 0 {
			break
		}
		allocated += resolvedExtent
		if allocated > math.MaxInt32 {
			return nil, errors.New("table weighted extent exceeds source signed geometry")
		}
		weightSum -= resolvedWeight
		remaining -= resolved
	}

	if remaining == 0 {
		return widths, nil
	}
	var total int64
	for i, d := range dimensions {
		total += int64(widths[i])
		if pending[i] && d.Amount < 0 {
			negative++
		}
	}

	if total > math.MaxInt32 {
		return nil, errors.New("table weighted extent exceeds source signed geometry")
	}
	extra := max(0, int64(available)-total)
	if extra == 0 || negative == 0 {
		return widths, nil
	}
	scaled := extra << 15
	step, carry := scaled/negative, scaled%negative
	for i, d := range dimensions {
		if d.Amount >= 0 || widths[i] >= d.Maximum {
			continue
		}
		bonus, next, err := tableWeightedCarry(carry, step)
		if err != nil {
			return nil, err
		}
		carry = next

		widths[i] += int32(bonus)
	}
	return widths, nil
}

func tableWeightedCarry(carry, step int64) (bonus, next int64, err error) {
	carry += step
	bonus = carry >> 15
	if bonus > math.MaxInt32>>15 {
		return 0, 0, errors.New("table weighted remainder source SHL32 overflow is not bound")
	}
	return bonus, carry - (bonus << 15), nil
}
