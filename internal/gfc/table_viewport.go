package gfc

import (
	"bonasusx5/internal/gfc/theme"
	"math"
)

func TableViewport(m theme.TableMetrics, showHeader bool, width, height int) Rect {
	header := 0
	if showHeader {
		header = m.HeaderHeight
	}
	return Rect{X: int32(m.Border[0]), Y: int32(min(math.MaxInt32, m.Border[1]+header)),
		Width:  int32(max(0, width-m.Border[0]-m.Border[2])),
		Height: int32(max(0, height-m.Border[1]-m.Border[3]-header))}
}
