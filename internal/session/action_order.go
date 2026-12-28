//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"cmp"
	"slices"
)

type actionPosition struct {
	id, family, original, priority int32
}

func orderActions(rows []actionPosition) {

	family := func(a actionPosition) int32 {
		if a.family == 0 || a.family == 1 {
			return 1 - a.family
		}
		return a.family
	}
	slices.SortFunc(rows, func(a, b actionPosition) int {
		if a.family != b.family {
			return cmp.Compare(family(a), family(b))
		}
		return cmp.Compare(a.original, b.original)
	})
	orderActionPriorities(rows, len(rows))
}

func orderActionPriorities(a []actionPosition, budget int) {
	if len(a) <= 32 {
		for i := 1; i < len(a); i++ {
			for j := i; j > 0 && a[j].priority > a[j-1].priority; j-- {
				a[j], a[j-1] = a[j-1], a[j]
			}
		}
		return
	}
	if budget == 0 {
		heapActionPriorities(a)
		return
	}
	lo, hi := partitionActions(a)
	budget = budget/2 + budget/4
	orderActionPriorities(a[:lo], budget)
	orderActionPriorities(a[hi:], budget)
}

func partitionActions(a []actionPosition) (int, int) {
	triple := func(i, j, k int) {
		if a[j].priority > a[i].priority {
			a[i], a[j] = a[j], a[i]
		}
		if a[k].priority > a[j].priority {
			a[j], a[k] = a[k], a[j]
		}
		if a[j].priority > a[i].priority {
			a[i], a[j] = a[j], a[i]
		}
	}
	mid, last := len(a)/2, len(a)-1
	if last > 40 {
		step := len(a) / 8
		triple(0, step, 2*step)
		triple(mid-step, mid, mid+step)
		triple(last-2*step, last-step, last)
		triple(step, mid, last-step)
	} else {
		triple(0, mid, last)
	}
	pivot := a[mid].priority
	lo, hi := mid, mid+1
	for lo > 0 && a[lo-1].priority == pivot {
		lo--
	}
	for hi < len(a) && a[hi].priority == pivot {
		hi++
	}
	left, right := lo, hi
	for {
		for right < len(a) && a[right].priority <= pivot {
			if a[right].priority == pivot {
				a[right], a[hi] = a[hi], a[right]
				hi++
			}
			right++
		}
		for left > 0 && a[left-1].priority >= pivot {
			left--
			if a[left].priority == pivot {
				lo--
				a[left], a[lo] = a[lo], a[left]
			}
		}
		switch {
		case left == 0 && right == len(a):
			return lo, hi
		case left == 0:
			if right != hi {
				a[lo], a[hi] = a[hi], a[lo]
			}
			a[lo], a[right] = a[right], a[lo]
			lo++
			hi++
			right++
		case right == len(a):
			lo--
			left--
			a[lo], a[left] = a[left], a[lo]
			hi--
			a[lo], a[hi] = a[hi], a[lo]
		default:
			left--
			a[left], a[right] = a[right], a[left]
			right++
		}
	}
}

func heapActionPriorities(a []actionPosition) {
	sift := func(root, n int, v actionPosition) {
		i := root
		for 2*i+1 < n {
			child := 2*i + 1
			if child+1 < n && a[child+1].priority <= a[child].priority {
				child++
			}
			a[i] = a[child]
			i = child
		}
		for i > root && a[(i-1)/2].priority > v.priority {
			a[i] = a[(i-1)/2]
			i = (i - 1) / 2
		}
		a[i] = v
	}
	for i := len(a)/2 - 1; i >= 0; i-- {
		sift(i, len(a), a[i])
	}
	for n := len(a) - 1; n > 0; n-- {
		v := a[n]
		a[n] = a[0]
		sift(0, n, v)
	}
}
