package theme

import (
	"fmt"
	"math"
)

func (s Style) scrollBlockLineCount() (uint32, error) {
	if s.registry == nil {
		return 0, fmt.Errorf("Scroll wheel requires the mounted theme")
	}
	const key = "GFC_Control_Scroll_Size_BlockLineCount"
	_, found, err := s.registry.find(s.Name, key)
	if err != nil {
		return 0, err
	}
	if !found {
		return 3, nil
	}
	raw, err := s.registry.resolve(s.Name, key)
	if err != nil {
		return 0, err
	}
	n, err := integer(raw)
	if err != nil || n < 0 || uint64(n) > math.MaxUint32 {
		return 0, fmt.Errorf("invalid Scroll BlockLineCount u32")
	}
	return uint32(n), nil
}
