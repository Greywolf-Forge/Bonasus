// SPDX-License-Identifier: MIT
package session

import "errors"

type unitSubSourceOrder[T any] struct {
	values   []*T
	inactive func(*T) (bool, error)
	parked   *T
}

func orderUnitSubVector[T any](values []*T, inactive func(*T) (bool, error)) (*T, error) {
	state := unitSubSourceOrder[T]{values: values, inactive: inactive}
	err := state.sortRange(0, len(values), len(values))
	return state.parked, err
}
func (s *unitSubSourceOrder[T]) at(i int) (*T, error) {
	if i < 0 || i >= len(s.values) {
		return nil, errors.New("unit: figure order read exceeds capacity")
	}
	return s.values[i], nil
}
func (s *unitSubSourceOrder[T]) test(i int) (bool, error) {
	v, err := s.at(i)
	if err != nil {
		return false, err
	}
	if v == nil {
		return false, errors.New("unit: figure is null")
	}
	inactive, err := s.inactive(v)
	return !inactive, err
}
func (s *unitSubSourceOrder[T]) swap(a, b int) error {
	va, err := s.at(a)
	if err != nil {
		return err
	}
	vb, err := s.at(b)
	if err != nil {
		return err
	}
	s.values[a], s.values[b] = vb, va
	return nil
}

func (s *unitSubSourceOrder[T]) rotate(first, middle, last int) error {
	n, shift := last-first, middle-first
	if first < 0 || first > middle || middle > last || last > len(s.values) {
		return errors.New("unit: invalid figure rotation range")
	}
	divisor, rest := n, shift
	for rest != 0 {
		divisor, rest = rest, divisor%rest
	}
	if divisor <= 0 || divisor >= n {
		return nil
	}
	for cycle := divisor; cycle > 0; cycle-- {
		start := first + cycle
		value, err := s.at(start)
		if err != nil {
			return err
		}
		s.parked = value
		hole := start
		next := start + shift
		if next == last {
			next = first
		}
		for next != start {
			moved, e := s.at(next)
			if e != nil {
				return e
			}
			s.values[hole] = moved
			hole = next
			distance := last - next
			if shift < distance {
				next += shift
			} else {
				next = first + shift - distance
			}
		}
		s.values[hole] = value
		s.parked = nil
	}
	return nil
}

func (s *unitSubSourceOrder[T]) insertion(first, last int) error {
	for current := first + 1; current < last; current++ {
		active, err := s.test(current)
		if err != nil {
			return err
		}
		at := first
		if !active {
			active, err = s.test(current)
			if err != nil {
				return err
			}
			if !active {
				continue
			}
			at = current - 1
			for {
				previous := at
				at--
				active, err = s.test(current)
				if err != nil {
					return err
				}
				if !active {
					at = previous
					break
				}

				if at < first {
					return errors.New("unit: previous figure is outside the ordered range")
				}
			}
		}
		if at != current {
			if err = s.rotate(at, current, current+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *unitSubSourceOrder[T]) median3(first, mid, last int) error {
	active, err := s.test(mid)
	if err != nil {
		return err
	}
	if active {
		if err = s.swap(first, mid); err != nil {
			return err
		}
	}
	active, err = s.test(last)
	if err != nil {
		return err
	}
	if active {
		if err = s.swap(last, mid); err != nil {
			return err
		}
	}
	active, err = s.test(mid)
	if err != nil {
		return err
	}
	if active {
		return s.swap(first, mid)
	}
	return nil
}
func (s *unitSubSourceOrder[T]) median(first, mid, last int) error {

	if last-first > 40 {
		step := (last - first + 1) / 8
		if err := s.median3(first, first+step, first+2*step); err != nil {
			return err
		}
		if err := s.median3(mid-step, mid, mid+step); err != nil {
			return err
		}
		if err := s.median3(last-2*step, last-step, last); err != nil {
			return err
		}
		return s.median3(first+step, mid, last-step)
	}
	return s.median3(first, mid, last)
}
func (s *unitSubSourceOrder[T]) sortRange(first, last, budget int) error {
	return orderSourceRange(s, first, last, budget)
}

func (s *unitSubSourceOrder[T]) adjustHeap(first, hole, count int, value *T) error {
	top := hole
	s.parked = value
	child := hole*2 + 2
	for child < count {
		active, err := s.test(first + child)
		if err != nil {
			return err
		}
		if active {
			child--
		}
		moved, err := s.at(first + child)
		if err != nil {
			return err
		}
		s.values[first+hole] = moved
		hole = child
		child = hole*2 + 2
	}
	if child == count {
		moved, err := s.at(first + count - 1)
		if err != nil {
			return err
		}
		s.values[first+hole] = moved
		hole = count - 1
	}
	for top < hole {
		parent := (hole - 1) / 2
		active, err := s.test(first + parent)
		if err != nil {
			return err
		}
		if !active {
			break
		}
		moved, err := s.at(first + parent)
		if err != nil {
			return err
		}
		s.values[first+hole] = moved
		hole = parent
	}
	if first+hole < 0 || first+hole >= len(s.values) {
		return errors.New("unit: figure order write exceeds capacity")
	}
	s.values[first+hole] = value
	s.parked = nil
	return nil
}
func (s *unitSubSourceOrder[T]) makeHeap(first, last int) error {
	count := last - first
	for hole := count / 2; hole > 0; {
		hole--
		value, err := s.at(first + hole)
		if err != nil {
			return err
		}
		if err = s.adjustHeap(first, hole, count, value); err != nil {
			return err
		}
	}
	return nil
}
func (s *unitSubSourceOrder[T]) sortHeap(first, last int) error {
	for count := last - first; count > 1; count-- {
		value, err := s.at(first + count - 1)
		if err != nil {
			return err
		}
		top, err := s.at(first)
		if err != nil {
			return err
		}
		s.parked = value
		s.values[first+count-1] = top
		if err = s.adjustHeap(first, 0, count-1, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *unitSubSourceOrder[T]) partition(first, last int) (int, int, error) {
	mid := first + (last-first)/2
	if err := s.median(first, mid, last-1); err != nil {
		return 0, 0, err
	}
	pfirst, plast := mid, mid+1
	for first < pfirst {
		match, err := s.test(pfirst - 1)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		match, err = s.test(pfirst)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		pfirst--
	}
	for plast < last {
		match, err := s.test(plast)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		match, err = s.test(pfirst)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		plast++
	}
	gfirst, glast := plast, pfirst
	for {
		for gfirst < last {
			match, err := s.test(pfirst)
			if err != nil {
				return 0, 0, err
			}
			if match {
				gfirst++
				continue
			}
			match, err = s.test(gfirst)
			if err != nil {
				return 0, 0, err
			}
			if match {
				break
			}
			if err = s.swap(plast, gfirst); err != nil {
				return 0, 0, err
			}
			plast++
			gfirst++
		}
		for first < glast {
			match, err := s.test(glast - 1)
			if err != nil {
				return 0, 0, err
			}
			if match {
				glast--
				continue
			}
			match, err = s.test(pfirst)
			if err != nil {
				return 0, 0, err
			}
			if match {
				break
			}
			pfirst--
			if err = s.swap(pfirst, glast-1); err != nil {
				return 0, 0, err
			}
			glast--
		}
		if glast == first && gfirst == last {
			return pfirst, plast, nil
		}
		if glast == first {
			if plast != gfirst {
				if err := s.swap(pfirst, plast); err != nil {
					return 0, 0, err
				}
			}
			if err := s.swap(pfirst, gfirst); err != nil {
				return 0, 0, err
			}
			pfirst++
			plast++
			gfirst++
		} else if gfirst == last {
			glast--
			pfirst--
			if glast != pfirst {
				if err := s.swap(glast, pfirst); err != nil {
					return 0, 0, err
				}
			}
			plast--
			if err := s.swap(pfirst, plast); err != nil {
				return 0, 0, err
			}
		} else {
			glast--
			if err := s.swap(gfirst, glast); err != nil {
				return 0, 0, err
			}
			gfirst++
		}
	}
}
