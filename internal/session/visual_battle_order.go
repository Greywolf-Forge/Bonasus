// SPDX-License-Identifier: MIT
package session

type visualBattleFigureOrder []*visualBattleFigure

func (v visualBattleFigureOrder) less(a, b int) bool { right := v[b].time; return v[a].time < right }
func (v visualBattleFigureOrder) swap(a, b int)      { v[a], v[b] = v[b], v[a] }
func (v visualBattleFigureOrder) insertion(first, last int) error {
	for current := first + 1; current < last; current++ {
		at := first
		if !v.less(current, first) {
			at = current
			for previous := current - 1; v.less(current, previous); previous-- {
				at = previous
			}
		}
		if at != current {

			shared := unitSubSourceOrder[visualBattleFigure]{values: v}
			if err := shared.rotate(at, current, current+1); err != nil {
				return err
			}
		}
	}
	return nil
}
func (v visualBattleFigureOrder) median3(first, mid, last int) {
	if v.less(mid, first) {
		v.swap(first, mid)
	}
	if v.less(last, mid) {
		v.swap(mid, last)
	}
	if v.less(mid, first) {
		v.swap(first, mid)
	}
}
func (v visualBattleFigureOrder) median(first, mid, last int) {
	if last-first > 40 {
		step := (last - first + 1) / 8
		v.median3(first, first+step, first+2*step)
		v.median3(mid-step, mid, mid+step)
		v.median3(last-2*step, last-step, last)
		v.median3(first+step, mid, last-step)
	} else {
		v.median3(first, mid, last)
	}
}
func (v visualBattleFigureOrder) partition(first, last int) (int, int) {
	pfirst := (first + last) / 2
	v.median(first, pfirst, last-1)
	plast := pfirst + 1
	for first < pfirst && !v.less(pfirst-1, pfirst) && !v.less(pfirst, pfirst-1) {
		pfirst--
	}
	for plast < last && !v.less(plast, pfirst) && !v.less(pfirst, plast) {
		plast++
	}
	gfirst, glast := plast, pfirst
	for {
		for gfirst < last {
			if v.less(pfirst, gfirst) {
				gfirst++
				continue
			}
			if v.less(gfirst, pfirst) {
				break
			}
			v.swap(plast, gfirst)
			plast++
			gfirst++
		}
		for first < glast {
			if v.less(glast-1, pfirst) {
				glast--
				continue
			}
			if v.less(pfirst, glast-1) {
				break
			}
			pfirst--
			v.swap(pfirst, glast-1)
			glast--
		}
		if glast == first {
			if gfirst == last {
				return pfirst, plast
			}
			if plast != gfirst {
				v.swap(pfirst, plast)
			}
			v.swap(pfirst, gfirst)
			pfirst++
			plast++
			gfirst++
		} else if gfirst == last {
			glast--
			pfirst--
			if glast != pfirst {
				v.swap(glast, pfirst)
			}
			plast--
			v.swap(pfirst, plast)
		} else {
			glast--
			v.swap(gfirst, glast)
			gfirst++
		}
	}
}
func (v visualBattleFigureOrder) pushHeap(first, top, hole int, value *visualBattleFigure) {
	for top < hole {
		parent := (hole - 1) / 2

		right := value.time
		if !(v[first+parent].time < right) {
			break
		}
		v[first+hole] = v[first+parent]
		hole = parent
	}
	v[first+hole] = value
}
func (v visualBattleFigureOrder) adjustHeap(first, top, count int, value *visualBattleFigure) {
	hole := top
	for {
		child := 2*hole + 2
		if count <= child {
			if child == count {
				v[first+hole] = v[first+child-1]
				hole = child - 1
			}
			break
		}
		if v.less(first+child, first+child-1) {
			child--
		}
		v[first+hole] = v[first+child]
		hole = child
	}
	v.pushHeap(first, top, hole, value)
}
func (v visualBattleFigureOrder) heap(first, last int) {
	count := last - first
	for hole := count / 2; hole > 0; {
		hole--
		v.adjustHeap(first, hole, count, v[first+hole])
	}
	for count > 1 {
		value := v[first+count-1]
		v[first+count-1] = v[first]
		count--
		v.adjustHeap(first, 0, count, value)
	}
}
func (v visualBattleFigureOrder) sortRange(first, last, budget int) error {
	for last-first > 32 {
		if budget < 1 {
			v.heap(first, last)
			return nil
		}
		left, right := v.partition(first, last)
		budget = budget/2 + (budget/2)/2
		if left-first < last-right {
			if err := v.sortRange(first, left, budget); err != nil {
				return err
			}
			first = right
		} else {
			if err := v.sortRange(right, last, budget); err != nil {
				return err
			}
			last = left
		}
	}
	return v.insertion(first, last)
}
