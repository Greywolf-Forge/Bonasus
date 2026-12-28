// SPDX-License-Identifier: MIT
package gfc

import (
	"slices"
	"strings"
	"unicode/utf16"

	"bonasusx5/internal/gfc/caption"
)

type tableSortKey struct {
	kind         TableCellKind
	text         []uint16
	number, date int32
	hasArt       bool
}

var tableDigitStarts = [...]uint16{0x30, 0x660, 0x6f0, 0x966, 0x9e6, 0xa66, 0xae6, 0xb66, 0xc66, 0xce6, 0xd66, 0xe50, 0xed0, 0xf20, 0x1040, 0x17e0, 0x1810, 0xff10}

func tableWideInteger(s []uint16) int32 {
	for len(s) > 0 {
		c := s[0]
		if !(c >= 9 && c <= 13 || c == 0x20 || c == 0xa0 || c == 0x1680 || c >= 0x2000 && c <= 0x200a || c == 0x2028 || c == 0x2029 || c == 0x202f || c == 0x205f || c == 0x3000) {
			break
		}
		s = s[1:]
	}
	negative := len(s) > 0 && s[0] == '-'
	if negative || len(s) > 0 && s[0] == '+' {
		s = s[1:]
	}
	var number int32
	for _, c := range s {
		if c >= '0' && c <= '9' {
			number = number*10 + int32(c-'0')
			continue
		}
		if c < 0x660 {
			break
		}
		var digit uint16
		found := false
		for _, start := range tableDigitStarts[1:] {
			if c >= start && c-start < 10 {
				digit, found = c-start, true
				break
			}
		}
		if !found {
			break
		}
		number = number*10 + int32(digit)
	}
	if negative {
		return -number
	}
	return number
}

func tableKey(cell TableCell, numeric, dated bool) tableSortKey {
	k := tableSortKey{kind: cell.Kind}

	if cell.Kind == TableControl {
		return k
	}
	k.hasArt = cell.Art != ""
	plain := cell.Text
	if strings.Contains(plain, "<") {
		_, plain = caption.Format(plain, 0)
	}
	k.text = utf16.Encode([]rune(plain))
	if end := slices.Index(k.text, uint16(0)); end >= 0 {
		k.text = k.text[:end]
	}
	if numeric {
		k.number = tableWideInteger(k.text)
	}
	if dated {

		for _, c := range k.text {
			if c >= '0' && c <= '9' {
				k.date = k.date*10 + int32(c-'0')
			}
		}
		if strings.Contains(plain, "BC") {
			k.date = -k.date
		}
	}
	return k
}

type tableOrder struct {
	row  []int32
	keys map[int32]tableSortKey
	up   bool
}

func (o *tableOrder) compare(left, right int32) int32 {
	a, ok := o.keys[left]
	if !ok {
		return 0
	}
	b, ok := o.keys[right]
	if !ok {
		return 1
	}
	switch a.kind {
	case TableInt:
		return a.number - b.number
	case TableDate:
		return a.date - b.date
	}
	if diff := slices.Compare(a.text, b.text); diff != 0 {
		return int32(diff)
	}

	if left == right || !a.hasArt && !b.hasArt {
		return 1
	}
	return 0
}

func (o *tableOrder) less(left, right int32) bool {
	diff := o.compare(left, right)
	if o.up {
		return diff < 0
	}
	return diff > 0
}

func (o *tableOrder) swap(a, b int) { o.row[a], o.row[b] = o.row[b], o.row[a] }

func (o *tableOrder) median(a, b, c int) {
	if o.less(o.row[b], o.row[a]) {
		o.swap(a, b)
	}
	if o.less(o.row[c], o.row[b]) {
		o.swap(b, c)
	}
	if o.less(o.row[b], o.row[a]) {
		o.swap(a, b)
	}
}

func (o *tableOrder) partition(first, last int) (int, int) {
	lo := first + (last-first)/2
	hi := lo + 1
	end := last - 1
	if end-first > 40 {
		step := (last - first) / 8
		o.median(first, first+step, first+2*step)
		o.median(lo-step, lo, lo+step)
		o.median(end-2*step, end-step, end)
		o.median(first+step, lo, end-step)
	} else {
		o.median(first, lo, end)
	}
	for first < lo && !o.less(o.row[lo-1], o.row[lo]) && !o.less(o.row[lo], o.row[lo-1]) {
		lo--
	}
	for hi < last && !o.less(o.row[hi], o.row[lo]) && !o.less(o.row[lo], o.row[hi]) {
		hi++
	}
	back, forward := lo, hi
	for {
		for ; forward < last; forward++ {
			if o.less(o.row[lo], o.row[forward]) {
				continue
			}
			if o.less(o.row[forward], o.row[lo]) {
				break
			}
			o.swap(hi, forward)
			hi++
		}
		for ; back > first; back-- {
			if o.less(o.row[back-1], o.row[lo]) {
				continue
			}
			if o.less(o.row[lo], o.row[back-1]) {
				break
			}
			lo--
			o.swap(lo, back-1)
		}
		switch {
		case back == first && forward == last:
			return lo, hi
		case back == first:
			if hi != forward {
				o.swap(lo, hi)
			}
			hi++
			o.swap(lo, forward)
			lo++
			forward++
		case forward == last:
			back--
			lo--
			if back != lo {
				o.swap(back, lo)
			}
			hi--
			o.swap(lo, hi)
		default:
			back--
			o.swap(forward, back)
			forward++
		}
	}
}

func (o *tableOrder) insert(first, last int) {
	for next := first + 1; next < last; next++ {
		value := o.row[next]
		pos := next
		if o.less(value, o.row[first]) {
			pos = first
		} else if o.less(value, o.row[next-1]) {
			pos = next - 1
			for pos > first && o.less(value, o.row[pos-1]) {
				pos--
			}
		}
		copy(o.row[pos+1:next+1], o.row[pos:next])
		o.row[pos] = value
	}
}

func (o *tableOrder) adjust(first, hole, count int, value int32) {
	top := hole
	child := 2*hole + 2
	for child < count {
		if o.less(o.row[first+child], o.row[first+child-1]) {
			child--
		}
		o.row[first+hole] = o.row[first+child]
		hole = child
		child = 2*hole + 2
	}
	if child == count {
		o.row[first+hole] = o.row[first+count-1]
		hole = count - 1
	}
	for hole > top {
		parent := (hole - 1) / 2
		if !o.less(o.row[first+parent], value) {
			break
		}
		o.row[first+hole] = o.row[first+parent]
		hole = parent
	}
	o.row[first+hole] = value
}

func (o *tableOrder) sort(first, last, budget int) {
	for last-first > 32 && budget > 0 {
		lo, hi := o.partition(first, last)
		budget = budget/2 + budget/4
		if lo-first < last-hi {
			o.sort(first, lo, budget)
			first = hi
		} else {
			o.sort(hi, last, budget)
			last = lo
		}
	}
	n := last - first
	if n <= 32 {
		o.insert(first, last)
		return
	}
	for hole := n/2 - 1; hole >= 0; hole-- {
		o.adjust(first, hole, n, o.row[first+hole])
	}
	for n > 1 {
		n--
		value := o.row[first+n]
		o.row[first+n] = o.row[first]
		o.adjust(first, 0, n, value)
	}
}

func (t *Table) sortBy(column int32) bool {
	if !t.SortEnabled || column < 0 || column >= t.Columns || t.Rows == 0 {
		return false
	}
	t.Ascending = !t.HasSort || t.SortColumn != column || !t.Ascending
	t.HasSort = true
	t.SortColumn = column
	if t.Rows == 1 || len(t.Cells) == 0 {
		t.Selection.selectRow(t.Selection.Row, true)
		return true
	}
	var numeric, dated bool
	for p, cell := range t.Cells {
		if p.Column == column {
			numeric = numeric || cell.Kind == TableInt
			dated = dated || cell.Kind == TableDate
		}
	}
	order := tableOrder{keys: make(map[int32]tableSortKey), up: t.Ascending}
	for p, cell := range t.Cells {
		if p.Column == column {
			order.keys[p.Row] = tableKey(cell, numeric, dated)
		}
	}

	if len(order.keys) == 0 {
		t.Selection.selectRow(t.Selection.Row, true)
		return true
	}
	order.row = make([]int32, t.Rows)
	for i := range order.row {
		order.row[i] = int32(i)
	}
	order.sort(0, len(order.row), len(order.row))
	physical := make([]int32, t.Rows)
	for row, previous := range order.row {
		physical[previous] = int32(row)
	}

	t.Selection.selectRow(physical[t.Selection.Row], true)
	cells := make(map[TablePosition]TableCell, len(t.Cells))
	for position, cell := range t.Cells {
		position.Row = physical[position.Row]
		cells[position] = cell
	}
	t.Cells = cells
	return true
}
