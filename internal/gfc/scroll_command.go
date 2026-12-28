// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"
	"math"
)

func (r *ScrollRange) Command(command, count uint32, line, page int32) (bool, error) {
	if !r.valid() || line < 0 || page < 0 ||
		(command != 1 && command != 2 && command != 3 && command != 4 && command != 7 && command != 8) {
		return false, fmt.Errorf("Scroll command outside ordinary min0/flags4 profile")
	}
	step := max(int32(1), line)
	if command == 7 || command == 8 {
		step = 1
	}
	if command == 3 || command == 4 {
		step = max(int32(1), page)
	}

	amount := int64(step) * int64(count)
	candidate := int64(r.Value) + amount
	if command == 1 || command == 3 || command == 7 {
		candidate = int64(r.Value) - amount
	}
	before := r.Value
	if err := r.SetValue(int32(max(int64(math.MinInt32), min(int64(math.MaxInt32), candidate)))); err != nil {
		return false, err
	}

	return r.Value != before, nil
}
