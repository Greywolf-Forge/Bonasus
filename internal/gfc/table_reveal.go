// SPDX-License-Identifier: MIT
package gfc

import "errors"

func (r TableScrollRows) EnsureRow(before TableScrollPosition, target int32) (TableScrollPosition, bool, error) {
	m, err := r.model()
	if err != nil {
		return TableScrollPosition{}, false, err
	}
	if !m.valid(before) || target < -1 {
		return TableScrollPosition{}, false, errors.New("Table ensure-row is outside the ordinary source position/index profile")
	}
	count := int32(len(r.Heights))
	if target >= count {
		target = count - 1
	}
	if target == -1 {
		return before, false, nil
	}
	next := before
	if target < next.FirstRow || target == next.FirstRow && next.Offset != next.RowOrigin {
		origin := m.prefix(target)
		next = TableScrollPosition{origin, target, origin}
	}

	last := min(int64(count-1), int64(next.FirstRow)+int64(m.visible(next))-1)
	if int64(target) > last {
		row, origin := r.tail(m.prefix(target+1), target+1)
		next = TableScrollPosition{origin, row, origin}
	}
	next, err = m.checked(next)
	if err != nil {

		return TableScrollPosition{}, false, err
	}
	return next, next != before, nil
}
