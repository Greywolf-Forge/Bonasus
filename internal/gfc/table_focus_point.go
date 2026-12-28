// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"
)

func (r TableScrollRows) PointRow(before TableScrollPosition, point int32) (int32, error) {
	m, err := r.model()
	if err != nil {
		return 0, err
	}
	if !m.valid(before) {
		return 0, errors.New("Table point lookup is outside its retained source layout")
	}
	absolute := int64(before.Offset) + int64(point)
	if absolute < math.MinInt32 || absolute > math.MaxInt32 {
		return 0, errors.New("Table point lookup exceeds the ordinary signed coordinate profile")
	}
	if absolute >= int64(m.extent.Full)+1 {
		return -1, nil
	}

	return max(int32(0), m.rowAt(int32(absolute), false)), nil
}
