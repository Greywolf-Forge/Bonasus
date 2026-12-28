package gametext

import (
	"errors"
	"math"
	"unicode/utf16"
)

func FFontCharacters(groups []FontGroup) (ordered, exclusions []uint16, err error) {
	ordered = utf16.Encode([]rune(bitmapLetters))
	for _, group := range groups {
		current := int64(len(group.Units))
		if current > math.MaxInt32 || group.Rows < 0 || int64(group.Rows) > math.MaxInt32/25 {
			return nil, nil, errors.New("GameFont group outside the signed32 character-map domain")
		}
		target := int64(group.Rows) * 25
		if target == 0 {

			target = ((current-1)/25 + 2) * 25
			if target > math.MaxInt32 {
				return nil, nil, errors.New("GameFont zero-target padding overflows signed32")
			}
		}
		padding := max(target-current, 0)
		var appended int64
		for _, unit := range group.Units {
			if unit != 0 {
				appended++
			}
		}
		if int64(len(ordered))+appended+padding > math.MaxInt32 {
			return nil, nil, errors.New("GameFont character string overflows signed32")
		}
		for _, unit := range group.Units {

			if unit != 0 {
				ordered = append(ordered, unit)
				exclusions = append(exclusions, unit)
			}
		}
		for range padding {
			ordered = append(ordered, 0x00ff)
		}
	}
	return ordered, exclusions, nil
}
