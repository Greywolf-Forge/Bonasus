// SPDX-License-Identifier: MIT
package session

type sourceRangeOrder interface {
	partition(first, last int) (int, int, error)
	insertion(first, last int) error
	makeHeap(first, last int) error
	sortHeap(first, last int) error
}

func orderSourceRange(s sourceRangeOrder, first, last, budget int) error {
	for last-first > 32 {
		if budget < 1 {
			if err := s.makeHeap(first, last); err != nil {
				return err
			}
			return s.sortHeap(first, last)
		}
		left, right, err := s.partition(first, last)
		if err != nil {
			return err
		}
		half := budget / 2
		budget = half + half/2
		if left-first < last-right {
			if err = orderSourceRange(s, first, left, budget); err != nil {
				return err
			}
			first = right
		} else {
			if err = orderSourceRange(s, right, last, budget); err != nil {
				return err
			}
			last = left
		}
	}
	if last-first > 1 {
		return s.insertion(first, last)
	}
	return nil
}
