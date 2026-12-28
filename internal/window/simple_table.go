//go:build libgodot && linux && amd64 && cgo

package window

import (
	"bonasusx5/internal/gfc"
	"sort"
)

type simpleColumn struct {
	end   int
	index int32
}
type simpleTableHit struct {
	input   gfc.Input
	columns []simpleColumn
	rows    gfc.TableRowLayout
}

func (h *simpleTableHit) at(x, y float32) (gfc.CellAddress, bool) {
	row := h.rows.At(int(y))
	if x < 0 || y < 0 || row < 0 {
		return gfc.CellAddress{}, false
	}
	i := sort.Search(len(h.columns), func(i int) bool { return float64(x) < float64(h.columns[i].end) })
	if i == len(h.columns) {
		return gfc.CellAddress{}, false
	}
	return gfc.CellAddress{Ordinal: h.columns[i].index, Row: int32(row)}, true
}
