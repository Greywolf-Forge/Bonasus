package gametext

import (
	"errors"
	"strings"
)

func paragraphCounts(token string) (lines, tabs int, err error) {
	lines, tabs = 1, 1
	if strings.ContainsRune(token[1:], '[') {
		return 0, 0, errors.New("nested PARAGRAPH requires an earlier formatting pass")
	}
	_, fields, found := strings.Cut(token[:len(token)-1], ":")
	if !found {
		return
	}
	args := 0
	for fields != "" {
		field, rest, more := strings.Cut(fields, ":")
		if field == "" {
			field, more = fields, false
		}
		n, e := paragraphNumber(field)
		if e != nil {
			return 0, 0, e
		}
		if args == 0 {
			lines = n
		} else if args == 1 {
			tabs = n
		}
		args++
		if !more {
			break
		}
		fields = rest
	}
	if args > 2 {
		return 1, 1, nil
	}
	return
}

func paragraphNumber(field string) (int, error) {
	field = strings.TrimLeft(field, " \t\n\v\f\r")
	negative := strings.HasPrefix(field, "-")
	if negative || strings.HasPrefix(field, "+") {
		field = field[1:]
	}
	var n uint32
	for i := 0; i < len(field); i++ {
		b := field[i]
		if b >= 128 {
			return 0, errors.New("non-ASCII paragraph number needs the original CRT locale")
		}
		if b < '0' || b > '9' {
			break
		}
		n = n*10 + uint32(b-'0')
	}
	if negative {
		n = 0 - n
	}
	if int32(n) <= 0 {
		return 0, nil
	}
	return int(n), nil
}
