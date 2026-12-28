// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

func (s Style) TableWheelRows() (int32, error) {
	const key = "GFC_Control_Table_Size_VScrollBlockLineCount"
	if s.registry == nil {
		return 0, fmt.Errorf("Table wheel rows require the mounted theme")
	}
	_, found, err := s.registry.find(s.Name, key)
	if err != nil {
		return 0, err
	}
	if !found {
		return 3, nil
	}
	value, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return 0, err
	}
	n, err := integer(value)
	if err != nil {
		return 0, err
	}
	if int64(n) < math.MinInt32 || int64(n) > math.MaxInt32 {
		return 0, fmt.Errorf("Table wheel rows exceed signed source coordinates")
	}
	return int32(n), nil
}
