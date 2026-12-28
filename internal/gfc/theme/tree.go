// SPDX-License-Identifier: MIT
package theme

import (
	"fmt"
	"math"
)

func (s Style) TreeIndent() (int32, error) {
	if s.registry == nil {
		return 0, fmt.Errorf("tree %q has no active theme", s.Name)
	}
	v, err := s.registry.resolve(s.Name, "GFC_Control_Tree_Size_IndentWidth")
	if err != nil {
		return 0, err
	}
	width, err := integer(v)
	if err != nil || width <= 0 || width > math.MaxInt32 {
		return 0, fmt.Errorf("invalid tree indentation on %s", s.Name)
	}
	return int32(width), nil
}
