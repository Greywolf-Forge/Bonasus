// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

type entitySpatialDrawRecord[T any] struct {
	key             int32
	view            int
	model           T
	distanceSquared float32
}

func entitySpatialDrawKey(virtual04, virtualA4 int32) int32 {
	return presentation.EntitySpatialDrawKey(virtual04, virtualA4)
}

func orderEntitySpatialDrawRecords[T any](records []entitySpatialDrawRecord[T]) error {
	state := entitySpatialDrawOrder[T]{values: records}
	return orderSourceRange(&state, 0, len(records), len(records))
}

func drawEntitySpatialRecords[T any](records []entitySpatialDrawRecord[T], draw func(entitySpatialDrawRecord[T]) error) error {
	for _, record := range records {
		if draw == nil {
			return errors.New("spatial draw handler is missing")
		}
		if err := draw(record); err != nil {
			return err
		}
	}
	return nil
}

type entitySpatialDrawOrder[T any] struct{ values []entitySpatialDrawRecord[T] }

func (s *entitySpatialDrawOrder[T]) at(i int) (entitySpatialDrawRecord[T], error) {
	if i < 0 || i >= len(s.values) {
		return entitySpatialDrawRecord[T]{}, errors.New("draw record index exceeds capacity")
	}
	return s.values[i], nil
}
func entitySpatialRecordLess[T any](a, b entitySpatialDrawRecord[T]) bool {

	return a.key < b.key || a.key == b.key && a.distanceSquared > b.distanceSquared
}
func (s *entitySpatialDrawOrder[T]) less(a, b int) (bool, error) {
	av, err := s.at(a)
	if err != nil {
		return false, err
	}
	bv, err := s.at(b)
	if err != nil {
		return false, err
	}
	return entitySpatialRecordLess(av, bv), nil
}
func (s *entitySpatialDrawOrder[T]) swap(a, b int) error {
	av, err := s.at(a)
	if err != nil {
		return err
	}
	bv, err := s.at(b)
	if err != nil {
		return err
	}
	s.values[a], s.values[b] = bv, av
	return nil
}

func (s *entitySpatialDrawOrder[T]) rotate(first, middle, last int) error {
	n, shift := last-first, middle-first
	if first < 0 || first > middle || middle > last || last > len(s.values) {
		return errors.New("invalid draw order rotation range")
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

	}
	return nil
}

func (s *entitySpatialDrawOrder[T]) insertion(first, last int) error {
	for current := first + 1; current < last; current++ {
		before, err := s.less(current, first)
		if err != nil {
			return err
		}
		at := first
		if !before {
			at = current
			for previous := current - 1; ; previous-- {
				before, err = s.less(current, previous)
				if err != nil {
					return err
				}
				if !before {
					break
				}
				at = previous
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

func (s *entitySpatialDrawOrder[T]) median3(first, mid, last int) error {
	before, err := s.less(mid, first)
	if err != nil {
		return err
	}
	if before {
		if err = s.swap(mid, first); err != nil {
			return err
		}
	}
	before, err = s.less(last, mid)
	if err != nil {
		return err
	}
	if before {
		if err = s.swap(last, mid); err != nil {
			return err
		}
	}
	before, err = s.less(mid, first)
	if err != nil {
		return err
	}
	if before {
		return s.swap(mid, first)
	}
	return nil
}
func (s *entitySpatialDrawOrder[T]) median(first, mid, last int) error {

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

func (s *entitySpatialDrawOrder[T]) adjustHeap(first, hole, count int, value entitySpatialDrawRecord[T]) error {
	top := hole
	child := hole*2 + 2
	for child < count {
		before, err := s.less(first+child, first+child-1)
		if err != nil {
			return err
		}
		if before {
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
		moved, err := s.at(first + parent)
		if err != nil {
			return err
		}
		if !entitySpatialRecordLess(moved, value) {
			break
		}
		s.values[first+hole] = moved
		hole = parent
	}
	if first+hole < 0 || first+hole >= len(s.values) {
		return errors.New("draw record write exceeds capacity")
	}
	s.values[first+hole] = value
	return nil
}

func (s *entitySpatialDrawOrder[T]) makeHeap(first, last int) error {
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

func (s *entitySpatialDrawOrder[T]) sortHeap(first, last int) error {
	for count := last - first; count > 1; count-- {
		value, err := s.at(first + count - 1)
		if err != nil {
			return err
		}
		top, err := s.at(first)
		if err != nil {
			return err
		}
		s.values[first+count-1] = top
		if err = s.adjustHeap(first, 0, count-1, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *entitySpatialDrawOrder[T]) partition(first, last int) (int, int, error) {
	mid := first + (last-first)/2
	if err := s.median(first, mid, last-1); err != nil {
		return 0, 0, err
	}
	pfirst, plast := mid, mid+1
	for first < pfirst {
		match, err := s.less(pfirst-1, pfirst)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		match, err = s.less(pfirst, pfirst-1)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		pfirst--
	}
	for plast < last {
		match, err := s.less(plast, pfirst)
		if err != nil {
			return 0, 0, err
		}
		if match {
			break
		}
		match, err = s.less(pfirst, plast)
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
			match, err := s.less(pfirst, gfirst)
			if err != nil {
				return 0, 0, err
			}
			if match {
				gfirst++
				continue
			}
			match, err = s.less(gfirst, pfirst)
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
			match, err := s.less(glast-1, pfirst)
			if err != nil {
				return 0, 0, err
			}
			if match {
				glast--
				continue
			}
			match, err = s.less(pfirst, glast-1)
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
