package session

import (
	"errors"
	"math"
)

func plotListOffset(buttons, rows, visible int32, city bool) (int32, error) {
	if buttons <= 0 || rows <= 0 || visible < 0 {
		return 0, errors.New("invalid plot list dimensions or visibility")
	}
	used := int64(rows)
	if city {
		used = 1
	}
	if int64(visible) <= used*int64(buttons) {
		used = (int64(visible)-1)/int64(buttons) + 1
	}
	offset := int64(buttons) * (int64(rows) - used)
	if offset > math.MaxInt32 {
		return 0, errors.New("plot list offset exceeds SDK int32")
	}
	return int32(offset), nil
}
