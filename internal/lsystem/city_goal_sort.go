package lsystem

import (
	"fmt"
	"math"
)

func RankCityGoalCandidates(priorities []float32) ([]int, error) {
	return rankNativeReverseFloatKeysChecked(priorities)
}

func rankNativeReverseFloatKeysChecked(priorities []float32) ([]int, error) {
	for _, value := range priorities {
		v := float64(value)
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("unadmitted reverse-float key")
		}
	}
	return rankNativeReverseFloatKeys(priorities, len(priorities)), nil
}

func rankNativeReverseFloatKeys(priorities []float32, ideal int) []int {
	return rankNativeFloatKeys(priorities, ideal, true)
}

func rankNativeFloatKeys(priorities []float32, ideal int, reverse bool) []int {
	s := nativeReverseFloatSort{priorities: priorities, order: make([]int, len(priorities))}
	for i := range s.order {
		if reverse {
			s.order[i] = len(s.order) - 1 - i
		} else {
			s.order[i] = i
		}
	}
	s.sort(0, len(s.order), ideal)
	if reverse {
		for i, j := 0, len(s.order)-1; i < j; i, j = i+1, j-1 {
			s.swap(i, j)
		}
	}
	return s.order
}

type nativeReverseFloatSort struct {
	priorities []float32
	order      []int
}

func (s *nativeReverseFloatSort) less(a, b int) bool { return s.priorities[a] < s.priorities[b] }
func (s *nativeReverseFloatSort) swap(i, j int)      { s.order[i], s.order[j] = s.order[j], s.order[i] }

func (s *nativeReverseFloatSort) median3(i, j, k int) {
	if s.less(s.order[j], s.order[i]) {
		s.swap(i, j)
	}
	if s.less(s.order[k], s.order[j]) {
		s.swap(k, j)
	}
	if s.less(s.order[j], s.order[i]) {
		s.swap(i, j)
	}
}

func (s *nativeReverseFloatSort) median(first, mid, last int) {
	if last-first > 40 {
		step := (last - first + 1) / 8
		s.median3(first, first+step, first+2*step)
		s.median3(mid-step, mid, mid+step)
		s.median3(last-2*step, last-step, last)
		s.median3(first+step, mid, last-step)
	} else {
		s.median3(first, mid, last)
	}
}

func (s *nativeReverseFloatSort) partition(first, last int) (int, int) {
	mid := first + (last-first)/2
	s.median(first, mid, last-1)
	pf, pl := mid, mid+1
	for first < pf && !s.less(s.order[pf-1], s.order[pf]) && !s.less(s.order[pf], s.order[pf-1]) {
		pf--
	}
	for pl < last && !s.less(s.order[pl], s.order[pf]) && !s.less(s.order[pf], s.order[pl]) {
		pl++
	}
	gf, gl := pl, pf
	for {
		for gf < last {
			if s.less(s.order[pf], s.order[gf]) {

			} else if s.less(s.order[gf], s.order[pf]) {
				break
			} else {
				if pl != gf {
					s.swap(pl, gf)
				}
				pl++
			}
			gf++
		}
		for first < gl {
			if s.less(s.order[gl-1], s.order[pf]) {

			} else if s.less(s.order[pf], s.order[gl-1]) {
				break
			} else {
				pf--
				if pf != gl-1 {
					s.swap(pf, gl-1)
				}
			}
			gl--
		}
		if gl == first && gf == last {
			return pf, pl
		}
		if gl == first {
			if pl != gf {
				s.swap(pf, pl)
			}
			pl++
			s.swap(pf, gf)
			pf++
			gf++
		} else if gf == last {
			gl--
			pf--
			if gl != pf {
				s.swap(gl, pf)
			}
			pl--
			s.swap(pf, pl)
		} else {
			gl--
			s.swap(gf, gl)
			gf++
		}
	}
}

func (s *nativeReverseFloatSort) adjust(first, hole, length, value int) {
	top, child := hole, 2*hole+2
	for child < length {
		if s.less(s.order[first+child], s.order[first+child-1]) {
			child--
		}
		s.order[first+hole] = s.order[first+child]
		hole = child
		child = 2*hole + 2
	}
	if child == length {
		s.order[first+hole] = s.order[first+child-1]
		hole = child - 1
	}
	for top < hole {
		parent := (hole - 1) / 2
		if !s.less(s.order[first+parent], value) {
			break
		}
		s.order[first+hole] = s.order[first+parent]
		hole = parent
	}
	s.order[first+hole] = value
}

func (s *nativeReverseFloatSort) heapSort(first, last int) {
	n := last - first
	for hole := n/2 - 1; hole >= 0; hole-- {
		s.adjust(first, hole, n, s.order[first+hole])
	}
	for n > 1 {
		n--
		value := s.order[first+n]
		s.order[first+n] = s.order[first]
		s.adjust(first, 0, n, value)
	}
}

func (s *nativeReverseFloatSort) sort(first, last, ideal int) {
	for last-first > 32 && ideal > 0 {
		pf, pl := s.partition(first, last)
		ideal = ideal/2 + (ideal/2)/2
		if pf-first < last-pl {
			s.sort(first, pf, ideal)
			first = pl
		} else {
			s.sort(pl, last, ideal)
			last = pf
		}
	}
	if last-first > 32 {
		s.heapSort(first, last)
		return
	}

	for i := first + 1; i < last; i++ {
		value, j := s.order[i], i
		for first < j && s.less(value, s.order[j-1]) {
			s.order[j] = s.order[j-1]
			j--
		}
		s.order[j] = value
	}
}
