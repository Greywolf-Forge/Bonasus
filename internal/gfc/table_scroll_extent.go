package gfc

import (
	"fmt"
	"math"
)

func UniformTableScrollExtent(rows, rowHeight, clientHeight int64) (int32, error) {
	if rows < 0 || rowHeight <= 0 || rowHeight > math.MaxInt32 || clientHeight < 0 || clientHeight > math.MaxInt32 {
		return 0, fmt.Errorf("invalid uniform Table scroll metrics: rows=%d height=%d client=%d", rows, rowHeight, clientHeight)
	}
	if rows > math.MaxInt32/rowHeight {
		return 0, fmt.Errorf("Table row content exceeds native coordinates")
	}
	height := rows * rowHeight
	if height > clientHeight {
		wholeRows := max(int64(1), clientHeight/rowHeight)
		maximum := max(int64(0), rows-wholeRows) * rowHeight
		height = maximum + clientHeight
	}
	if height > math.MaxInt32 {
		return 0, fmt.Errorf("Table scroll surface exceeds native coordinates")
	}
	return int32(height), nil
}
