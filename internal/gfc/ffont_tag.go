package gfc

import (
	"errors"
	"math"
)

type ffontTagKind uint8

const (
	ffontNoTag ffontTagKind = iota
	ffontSetColor
	ffontRestoreColor
)

type ffontParsedTag struct {
	kind       ffontTagKind
	consumed   int
	components [4]int32
}

func scanFFontTag(text []uint16) (ffontParsedTag, error) {
	if len(text) == 0 || text[0] != '<' {
		return ffontParsedTag{}, nil
	}
	has := func(prefix string) bool {
		if len(text) < len(prefix)+1 {
			return false
		}
		for i := range len(prefix) {
			if text[i+1] != uint16(prefix[i]) {
				return false
			}
		}
		return true
	}
	if !has("COLOR:") && !has("color=") {
		switch {
		case has("REVERTCOLOR"):
			return ffontParsedTag{kind: ffontRestoreColor, consumed: 13}, nil
		case has("/color"):
			return ffontParsedTag{kind: ffontRestoreColor, consumed: 8}, nil
		default:
			return ffontParsedTag{}, nil
		}
	}
	result := ffontParsedTag{kind: ffontSetColor}
	pos := 7
	for component := range result.components {
		var value int64
		digits := 0
		for {
			if pos > len(text) {
				return ffontParsedTag{}, errors.New("FFont color scan exceeds the terminated input span")
			}
			unit := uint16(0)
			if pos < len(text) {
				unit = text[pos]
			}
			if unit > 0xff {
				return ffontParsedTag{}, errors.New("FFont color scan requires unsupported foreign CRT classification")
			}

			if unit < '0' || unit > '9' {
				break
			}
			if digits == 15 {
				return ffontParsedTag{}, errors.New("FFont color scan exceeds the 16-WORD terminated scratch")
			}
			value = value*10 + int64(unit-'0')
			if value > math.MaxInt32 {
				return ffontParsedTag{}, errors.New("FFont color conversion exceeds the admitted CRT int32 range")
			}
			digits++
			pos++
		}

		result.components[component] = int32(value)
		pos++
	}
	result.consumed = pos
	return result, nil
}
