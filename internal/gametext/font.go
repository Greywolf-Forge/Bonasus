package gametext

import (
	"errors"
	"unicode/utf8"
)

type FontSymbols map[int]int

func (f FontSymbols) ID(n int) int {
	if v, ok := f[n]; ok && v != -1 {
		return v
	}
	return n
}

func (f FontSymbols) glyph(n int32) (string, error) {
	if f == nil {
		return "", errors.New("active GameFont table is unavailable")
	}
	glyph := rune(uint16(f.ID(int(n))))
	if glyph == 0 {
		return "", nil
	}
	if !utf8.ValidRune(glyph) {
		return "", errors.New("isolated UTF-16 surrogate in font symbol")
	}
	return string(glyph), nil
}
