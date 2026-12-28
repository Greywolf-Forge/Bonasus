// SPDX-License-Identifier: MIT
package gfc

import "fmt"

type BoxMeasure struct {
	Minimum, Preferred, Maximum int32
	Weight                      uint8
	Expand                      bool
}

func AllocateBoxAxis(rows []BoxMeasure, available int32) ([]int32, error) {
	out, _, err := allocateBoxAxis(rows, available)
	return out, err
}

func allocateBoxAxis(rows []BoxMeasure, available int32) ([]int32, int64, error) {
	if available < 0 {
		return nil, 0, fmt.Errorf("negative GFC available extent")
	}
	output := make([]int32, len(rows))
	if len(rows) == 0 {
		return output, 0, nil
	}
	preferred := make([]int64, len(rows))
	var minimumSum, preferredSum, expandingWeight, explicitWeight int64
	for i, v := range rows {
		if v.Minimum < 0 || v.Preferred < 0 || v.Maximum < 0 {
			return nil, 0, fmt.Errorf("negative GFC query for child %d", i)
		}
		output[i] = v.Minimum
		preferred[i] = int64(v.Preferred)
		minimumSum += int64(v.Minimum)
		preferredSum += preferred[i]
		if v.Expand {
			explicitWeight += int64(v.Weight)
			expandingWeight += int64(max(1, v.Weight))
		}
	}
	size := int64(available)
	if size <= minimumSum {
		return output, minimumSum, nil
	}
	fraction := func(amount, divisor int64) (int64, int64) {
		q := amount * 1024 / divisor
		return q, amount - (q * divisor >> 10)
	}
	if explicitWeight != 0 {
		q, r := fraction(size, expandingWeight)
		var sum int64
		for i, v := range rows {
			if v.Expand {
				share := int64(v.Weight) * q >> 10
				if int64(i) < r {
					share++
				}
				preferred[i] = max(int64(v.Minimum), share)
			}
			sum += preferred[i]
		}
		if sum == size || preferredSum == size {
			for i, v := range preferred {
				output[i] = int32(v)
			}
			return output, size, nil
		}
	} else if preferredSum == size {
		for i, v := range rows {
			output[i] = v.Preferred
		}
		return output, preferredSum, nil
	}
	active := make([]int, len(rows))
	for i := range active {
		active[i] = i
	}
	spare := size - minimumSum
	var allocated int64
	for len(active) > 0 {
		q, r := fraction(spare, int64(len(active)))
		capped := -1
		for pos, i := range active {
			allot := int64(rows[i].Minimum) + (q >> 10)
			if int64(pos) < r {
				allot++
			}
			cap := min(preferred[i], int64(rows[i].Maximum))
			if cap < allot {
				output[i] = int32(cap)
				allocated += cap
				spare += int64(rows[i].Minimum) - cap
				capped = pos
				break
			}
		}
		if capped >= 0 {
			active = append(active[:capped], active[capped+1:]...)
			continue
		}
		for pos, i := range active {
			allot := int64(rows[i].Minimum) + (q >> 10)
			if int64(pos) < r {
				allot++
			}
			output[i] = int32(allot)
			allocated += allot
		}
		break
	}
	if allocated >= size {
		return output, allocated, nil
	}
	active = active[:0]
	var weights int64
	for i, v := range rows {
		if v.Expand && output[i] < v.Maximum {
			active = append(active, i)
			weights += int64(v.Weight)
		}
	}
	if weights == 0 {
		weights = int64(len(active))
	} else {
		have := active[:0]
		for _, i := range active {
			if rows[i].Weight != 0 {
				have = append(have, i)
			}
		}
		active = have
	}
	spare = size - allocated
	var used, q, r int64
	expanded := func(i int) int64 {
		weight := int64(max(1, rows[i].Weight))
		v := int64(output[i]) + (weight * q >> 10)
		if used < r {
			bonus := min(weight, r-used)
			used += bonus
			v += bonus
		}
		return v
	}
	for len(active) > 0 {
		q, r = fraction(spare, weights)
		capped := -1
		for pos, i := range active {
			if expanded(i) <= int64(rows[i].Maximum) {
				continue
			}
			delta := int64(rows[i].Maximum) - int64(output[i])
			output[i] = rows[i].Maximum
			spare -= delta
			allocated += delta
			weights -= int64(max(1, rows[i].Weight))
			capped = pos
			break
		}
		if capped < 0 {
			break
		}
		active = append(active[:capped], active[capped+1:]...)
	}
	used = 0
	for _, i := range active {
		v := expanded(i)
		allocated += v - int64(output[i])
		output[i] = int32(v)
	}
	for _, i := range active {
		if allocated >= size {
			break
		}
		output[i]++
		allocated++
	}
	return output, allocated, nil
}
