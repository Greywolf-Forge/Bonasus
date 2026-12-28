// SPDX-License-Identifier: MIT
package gfc

import "errors"

func (r TableScrollRows) ProjectionRows(position TableScrollPosition) (first, last int32, err error) {
	m, err := r.model()
	if err != nil {
		return 0, -1, err
	}
	if !m.valid(position) {
		return 0, -1, errors.New("Table projection is outside its retained source layout")
	}
	if len(r.Heights) == 0 {
		return 0, -1, nil
	}
	first = max(0, position.FirstRow)
	last = int32(min(int64(len(r.Heights)-1), int64(first)+int64(m.visible(position))+1))
	return first, last, nil
}
