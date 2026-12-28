// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"math"
	"slices"
	"sort"
)

func (o *Owner) BindTableRowRescale(enabled func() (bool, error)) { o.rescaleTableRows = enabled }

type tableRowEdit struct{ end, match, replacement int32 }

func (t *Table) rescaleRows(match, height int32) (bool, error) {

	if t == nil || t.Rows == 0 || int64(t.Rows)*4 >= 0x100000 || match <= 0 || match == height {
		return false, nil
	}
	if height <= 0 {
		return false, errors.New("Table row replacement requires a positive height")
	}
	edit := tableRowEdit{t.Rows, match, height}
	if n := len(t.rowEdits); n != 0 && t.rowEdits[n-1] == edit {
		return false, nil
	}
	t.rowEdits = append(t.rowEdits, edit)
	return true, nil
}

type tableRowBand struct{ end, bottom, height int }
type TableRowLayout struct {
	count, pixels, minimum int
	bands                  []tableRowBand
}

func (t *Table) RowLayout(pitch int) (TableRowLayout, error) {
	var l TableRowLayout
	if t.Rows < 0 || pitch < 0 || pitch > math.MaxInt32 || pitch == 0 && t.Rows != 0 {
		return l, errors.New("invalid Table row dimensions")
	}
	if t.Rows == 0 {
		return l, nil
	}
	l = TableRowLayout{count: int(t.Rows), minimum: pitch}
	if len(t.rowEdits) == 0 {
		if l.count > math.MaxInt32/pitch {
			return TableRowLayout{}, errors.New("Table row content exceeds native coordinates")
		}
		l.pixels = pitch * l.count
		return l, nil
	}

	next := make(map[int32]int32)
	end := t.Rows
	h := int32(pitch)
	for _, edit := range slices.Backward(t.rowEdits) {
		if edit.end < end {
			l.bands = append(l.bands, tableRowBand{end: int(end), height: int(h)})
			end = edit.end
		}
		dst := edit.replacement
		if v, ok := next[dst]; ok {
			dst = v
		}
		next[edit.match] = dst
		if edit.match == int32(pitch) {
			h = dst
		}
	}
	l.bands = append(l.bands, tableRowBand{end: int(end), height: int(h)})
	slices.Reverse(l.bands)
	l.minimum = math.MaxInt32
	start := 0
	for i, b := range l.bands {
		if b.end-start > (math.MaxInt32-l.pixels)/b.height {
			return TableRowLayout{}, errors.New("Table row content exceeds native coordinates")
		}
		l.pixels += (b.end - start) * b.height
		l.bands[i].bottom = l.pixels
		l.minimum = min(l.minimum, b.height)
		start = b.end
	}
	if l.minimum*l.count == l.pixels {
		l.bands = nil
	}
	return l, nil
}

func (l TableRowLayout) Pixels() int  { return l.pixels }
func (l TableRowLayout) Minimum() int { return l.minimum }

func (l TableRowLayout) Heights(yield func(int) bool) {
	if l.count == 0 || !yield(l.minimum) {
		return
	}
	if l.bands == nil {
		return
	}
	seen := map[int]bool{l.minimum: true}
	for _, b := range l.bands {
		if !seen[b.height] {
			if !yield(b.height) {
				return
			}
			seen[b.height] = true
		}
	}
}

func (l TableRowLayout) Row(index int) (top, height int) {
	if index < 0 || index >= l.count {
		return l.pixels, 0
	}
	if l.bands == nil {
		return index * l.minimum, l.minimum
	}
	b := l.bands[sort.Search(len(l.bands), func(i int) bool { return index < l.bands[i].end })]
	return b.bottom - (b.end-index)*b.height, b.height
}

func (l TableRowLayout) At(y int) int {
	if y < 0 || y >= l.pixels {
		return -1
	}
	if l.bands == nil {
		return y / l.minimum
	}
	b := l.bands[sort.Search(len(l.bands), func(i int) bool { return y < l.bands[i].bottom })]
	return b.end - 1 - (b.bottom-1-y)/b.height
}

func (l TableRowLayout) tail(end, client int) int {
	bottom, _ := l.Row(end)
	if end == 0 || bottom <= client {
		return 0
	}
	y := bottom - client
	i := l.At(min(bottom-1, y))
	top, _ := l.Row(i)
	if top < y && i+1 < end {
		top, _ = l.Row(i + 1)
	}
	return top
}

func (l TableRowLayout) ScrollExtent(client int) (int, error) {
	if client < 0 || client > math.MaxInt32 {
		return 0, errors.New("invalid Table client height")
	}
	if l.pixels <= client {
		return l.pixels, nil
	}
	height := l.tail(l.count, client) + client
	if height > math.MaxInt32 {
		return 0, errors.New("Table scroll surface exceeds native coordinates")
	}
	return height, nil
}

func (l TableRowLayout) Reveal(s *TableSelection, client, offset int) int {
	if l.bands == nil {
		return s.RevealOffset(int32(l.count), l.minimum, client, offset)
	}
	maxY := l.tail(l.count, client)
	offset = min(maxY, max(0, offset))
	for _, index := range s.EnsureRows {
		row := int(index)
		top, h := l.Row(row)
		if h == 0 {
			continue
		}
		if top < offset {
			offset = top
		} else if top > offset && top+h > offset+client {
			offset = min(maxY, l.tail(row+1, client))
		}
	}
	return offset
}
