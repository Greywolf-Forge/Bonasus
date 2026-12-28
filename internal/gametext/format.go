package gametext

import (
	"fmt"
	"strconv"
	"strings"
)

type Argument struct {
	Number  int32
	Text    string
	IsText  bool
	Real    float32
	IsFloat bool
}

func (c *Catalog) Integers(key string, args []int32) (string, error) {
	values := make([]Argument, len(args))
	for i, n := range args {
		values[i].Number = n
	}
	return c.Format(key, values)
}

func (c *Catalog) Format(key string, args []Argument) (string, error) {
	return c.format(key, args, false)
}

func (c *Catalog) PythonText(key string, args []Argument) (string, error) {
	return c.format(key, args, true)
}
func (c *Catalog) format(key string, args []Argument, python bool) (string, error) {
	return c.formatActors(key, args, python, nil)
}
func (c *Catalog) formatActors(key string, args []Argument, python bool, word ActorWord) (string, error) {
	source, err := c.actorTemplate(key, false, word != nil)
	if err != nil {
		return "", err
	}
	type slot struct {
		start, end, index int
		kind              byte
		form              uint32
	}
	var slots []slot
	last := make(map[int]int)
	for at := 0; at < len(source); {
		if source[at] != '%' {
			at++
			continue
		}
		start := at
		at++
		if at < len(source) && source[at] == '%' {
			at++
			continue
		}
		if at == len(source) || (source[at] != '[' && !annotationByte(source[at])) {
			continue
		}
		bracket := source[at] == '['
		if bracket {
			at++
		}
		if at >= len(source) || (source[at] != 'd' && source[at] != 'D' && source[at] != 'F' && source[at] != 's' && (!python || source[at] != 'f')) {
			return "", fmt.Errorf("unqualified directive at %s byte %d", key, start)
		}
		kind := source[at]
		at++
		digits := at
		for at < len(source) && source[at] >= '0' && source[at] <= '9' {
			at++
		}
		if at == digits {
			if python && !bracket {
				continue
			}
			return "", fmt.Errorf("missing argument index at %s byte %d", key, start)
		}
		index, err := strconv.Atoi(source[digits:at])
		if python && err == nil && index == 0 && !bracket {
			continue
		}
		if err != nil || index < 1 || !python && index > len(args) {
			return "", fmt.Errorf("invalid argument index at %s byte %d", key, start)
		}
		if !python && ((kind == 's') != args[index-1].IsText || args[index-1].IsFloat) {
			return "", fmt.Errorf("argument %d has wrong type for %s", index, key)
		}
		var form uint32
		if at+1 < len(source) && source[at] == ':' && source[at+1] >= '0' && source[at+1] <= '9' {
			at++
			startForm := at
			for at < len(source) && source[at] >= '0' && source[at] <= '9' {
				at++
			}
			f, err := strconv.ParseUint(source[startForm:at], 10, 31)
			if err != nil || f == 0 {
				return "", fmt.Errorf("invalid object form in %s", key)
			}
			form = uint32(f - 1)
		}
		for at < len(source) && annotationByte(source[at]) {
			at++
		}
		if bracket {
			if at == len(source) || source[at] != ']' {
				return "", fmt.Errorf("unclosed text placeholder in %s", key)
			}
			at++
		}
		last[index] = len(slots)
		slots = append(slots, slot{start, at, index, kind, form})
	}
	if len(slots) == 0 {
		return actorFragment(strings.ReplaceAll(source, "%%", "%"), word)
	}
	var out strings.Builder
	offset := 0
	for i, s := range slots {
		if last[s.index] != i {
			continue
		}
		literal, err := actorFragment(source[offset:s.start], word)
		if err != nil {
			return "", err
		}
		out.WriteString(literal)
		if s.index > len(args) {
			out.WriteString("???")
			offset = s.end
			continue
		}
		v := args[s.index-1]

		if python && s.kind == 's' && !v.IsText && !v.IsFloat {
			out.WriteString(source[s.start:s.end])
			offset = s.end
			continue
		}
		if (s.kind == 's') != v.IsText || (s.kind == 'f') != v.IsFloat {
			return "", fmt.Errorf("argument %d has wrong type for %s", s.index, key)
		}
		if s.kind == 'f' {
			out.WriteString(strconv.FormatFloat(float64(v.Real), 'f', 6, 64))
			out.WriteString(".1")
		} else if s.kind == 'F' {
			glyph, e := c.font.glyph(v.Number)
			if e != nil {
				return "", fmt.Errorf("font argument %d in %s: %w", s.index, key, e)
			}
			out.WriteString(glyph)
		} else if s.kind == 's' {
			value := v.Text
			if entry, known := c.Lookup(value); known {
				value = selectForm(entry.Value, s.form)
			}
			value, err = c.phase0(key, value)
			if err != nil {
				return "", err
			}
			out.WriteString(value)
		} else {
			if s.kind == 'D' && v.Number >= 0 {
				out.WriteByte('+')
			}
			out.WriteString(strconv.FormatInt(int64(v.Number), 10))
		}
		offset = s.end
	}
	rest, err := actorFragment(source[offset:], word)
	if err != nil {
		return "", err
	}
	out.WriteString(rest)
	value := numberForms(out.String(), func(index int) (grammar, bool) {
		which, found := last[index]
		if !found {
			return grammar{}, false
		}
		if index > len(args) {
			return grammar{gender: 2}, true
		}
		return c.grammar(args[index-1], slots[which].form), true
	})
	return strings.ReplaceAll(value, "%%", "%"), nil
}
func annotationByte(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}
