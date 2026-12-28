package caption

import (
	"errors"
	"fmt"
	"math"
)

type CropMetrics struct {
	Pair   func(current, next uint16) (float64, error)
	Single func(unit uint16) (float64, error)
}
type CharCrop struct {
	End     int
	Dots    int
	Width   float64
	Cropped bool
}

func CropCharDotted(units []uint16, available int32, font CropMetrics) (CharCrop, error) {
	return CropSingleLine(units, available, font, CropMode{Dotted: true})
}

type CropMode struct {
	Word, Dotted bool
}

func CropSingleLine(units []uint16, available int32, font CropMetrics, mode CropMode) (CharCrop, error) {
	if len(units) == 0 {
		return CharCrop{}, nil
	}
	if font.Pair == nil || mode.Dotted && font.Single == nil {
		return CharCrop{}, errors.New("ordinary crop is missing a source advance query")
	}
	checked := func(n float64) (float64, error) {
		if math.IsNaN(n) || math.IsInf(n, 0) || n < math.MinInt32 || n > math.MaxInt32 {
			return 0, errors.New("ordinary crop exceeds finite signed coordinates")
		}
		return n, nil
	}
	metric := func(n float64, err error) (float64, error) {
		if err != nil {
			return 0, err
		}
		return checked(n)
	}
	var width float64
	end := 0
	overflow := false
	for i, u := range units {
		if u == 0 || u == '\n' || u == '\r' || u == '\t' || u == 0xFFFE || u == 0xFFFF {
			return CharCrop{}, fmt.Errorf("ordinary single-line crop cannot consume control unit%04x", u)
		}
		next := uint16(0xFFFF)
		if i+1 < len(units) {
			next = units[i+1]
		}
		step, err := metric(font.Pair(u, next))
		if err != nil {
			return CharCrop{}, err
		}
		sum, err := checked(width + step)
		if err != nil {
			return CharCrop{}, err
		}
		if sum > float64(available) {
			overflow = true

			if end == 0 {
				end = 1
				width = sum
			}
			break
		}
		end++
		width = sum
	}
	if !overflow {
		return CharCrop{End: len(units), Width: width}, nil
	}
	var suffix float64
	dots := 0
	if mode.Dotted {
		dots = 3
	}
	for i := 0; i < dots; i++ {
		next := uint16('.')
		if i == 2 {
			next = 0
		}
		step, err := metric(font.Pair('.', next))
		if err != nil {
			return CharCrop{}, err
		}
		suffix, err = checked(suffix + step)
		if err != nil {
			return CharCrop{}, err
		}
	}
	needsTrim := func() (bool, error) {
		sum, err := checked(width + suffix)
		return sum > float64(available), err
	}

	boundary := 0
	if mode.Word {
		for i := min(end, len(units)-1); i > 0; i-- {
			if units[i] == ' ' {
				boundary = i
				break
			}
		}
	}
	for end > 1 {
		trim, err := needsTrim()
		if err != nil {
			return CharCrop{}, err
		}
		if !trim && (boundary == 0 || end == boundary) {
			break
		}

		step, err := metric(font.Pair(units[end-1], units[end]))
		if err != nil {
			return CharCrop{}, err
		}
		width, err = checked(width - step)
		if err != nil {
			return CharCrop{}, err
		}
		end--
		if end < boundary {
			for boundary--; boundary > 0 && units[boundary] != ' '; boundary-- {
			}
		}
	}
	for dots > 0 {
		trim, err := needsTrim()
		if err != nil {
			return CharCrop{}, err
		}
		if !trim {
			break
		}
		step, err := metric(font.Single('.'))
		if err != nil {
			return CharCrop{}, err
		}
		suffix, err = checked(suffix - step)
		if err != nil {
			return CharCrop{}, err
		}
		dots--
	}

	if dots == 0 {
		suffix = 0
	}
	total, err := checked(width + suffix)
	if err != nil {
		return CharCrop{}, err
	}
	return CharCrop{End: end, Dots: dots, Width: total, Cropped: true}, nil
}
