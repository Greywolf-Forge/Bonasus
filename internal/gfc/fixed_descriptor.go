// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"
	"math"
)

func fixedDescriptorAxis(anchor, length int32) (int32, int32, error) {
	if length >= 0 {
		return anchor, length, nil
	}
	first := int64(anchor) + int64(length) + 1
	if first < math.MinInt32 || length == math.MinInt32 {
		return 0, 0, fmt.Errorf("GFC fixed interval outside signed coordinates (anchor %d, length %d)", anchor, length)
	}
	return int32(first), -length, nil
}

func fixedDescriptorRect(r Rect) (Rect, error) {
	var err error
	if r.X, r.Width, err = fixedDescriptorAxis(r.X, r.Width); err != nil {
		return Rect{}, err
	}
	if r.Y, r.Height, err = fixedDescriptorAxis(r.Y, r.Height); err != nil {
		return Rect{}, err
	}
	return r, nil
}
