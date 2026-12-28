package gametext

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

type NativeTextFinalizer func([]uint16) ([]uint16, error)

func (c *Catalog) NativeRawNoArgs(input []uint16, finish NativeTextFinalizer) ([]uint16, error) {
	if c == nil {
		return nil, errors.New("native translator lost its catalog owner")
	}
	raw := slices.Clone(input)
	key, scalarKey := rawTextScalarString(rawTextCString(raw))
	entry, known := c.Lookup(key)
	known = known && scalarKey
	var value []uint16
	if cached, ok := c.rawTemplates[key]; known && ok {
		value = slices.Clone(cached)
	} else {
		value = raw
		if known {
			if !utf8.ValidString(entry.Value) {
				return nil, errors.New("native catalog value is not valid SDK Unicode")
			}
			if strings.IndexByte(entry.Value, 0) >= 0 {
				return nil, errors.New("native catalog expansion across embedded NUL is not qualified")
			}
			value = utf16.Encode([]rune(entry.templateText()))
		}
		if slices.Contains(rawTextCString(value), uint16('[')) {
			if slices.Contains(value, uint16(0)) {
				return nil, errors.New("native raw markup helper spans across NUL are not qualified")
			}
			text, valid := rawTextScalarString(value)
			if !valid {
				return nil, errors.New("native raw markup contains non-scalar WORDs")
			}
			processed, err := c.phase0(key, text)
			if err != nil {
				return nil, err
			}
			if !utf8.ValidString(processed) {
				return nil, errors.New("native symbolic output is not valid SDK Unicode")
			}
			value = utf16.Encode([]rune(processed))
		}
		if err := rawTextRequireEmptyPlan(value); err != nil {
			return nil, err
		}
		if known {
			if c.rawTemplates == nil {
				c.rawTemplates = make(map[string][]uint16)
			}
			c.rawTemplates[key] = slices.Clone(value)
		}
	}

	value = collapseRawPercents(value)
	if finish == nil {
		return nil, errors.New("native translator phase1 receiver is absent")
	}
	result, err := finish(value)
	if err != nil {
		return nil, err
	}
	return slices.Clone(result), nil
}

func rawTextCString(value []uint16) []uint16 {
	if n := slices.Index(value, 0); n >= 0 {
		return value[:n]
	}
	return value
}

func rawTextScalarString(value []uint16) (string, bool) {
	for i := 0; i < len(value); i++ {
		u := value[i]
		if u >= 0xd800 && u <= 0xdbff {
			if i+1 == len(value) || value[i+1] < 0xdc00 || value[i+1] > 0xdfff {
				return "", false
			}
			i++
		} else if u >= 0xdc00 && u <= 0xdfff {
			return "", false
		}
	}
	return string(utf16.Decode(value)), true
}

func rawTextRequireEmptyPlan(value []uint16) error {
	prefix := rawTextCString(value)
	for i := 0; i < len(prefix); i++ {
		if prefix[i] != '%' {
			continue
		}
		if i+1 < len(prefix) && prefix[i+1] == '%' {
			i++
			continue
		}
		return fmt.Errorf("native no-argument translator reached unqualified directive at WORD %d", i)
	}
	return nil
}

func collapseRawPercents(value []uint16) []uint16 {
	out := make([]uint16, 0, len(value))
	for i := 0; i < len(value); i++ {
		out = append(out, value[i])
		if value[i] == '%' && i+1 < len(value) && value[i+1] == '%' {
			i++
		}
	}
	return out
}
