package gametext

import (
	"strconv"
	"strings"
)

type grammar struct {
	gender int
	plural bool
}

func (c *Catalog) grammar(arg Argument, form uint32) grammar {
	g := grammar{gender: 2}
	if arg.IsText {
		e, ok := c.Lookup(arg.Text)
		if !ok {
			return g
		}
		gender := selectForm(e.Gender, form)
		plural := selectForm(e.Plural, form)
		if gender != "" {
			switch gender[0] {
			case 'm', 'M':
				g.gender = 0
			case 'f', 'F':
				g.gender = 1
			}
		}
		g.plural = plural == "1" || plural == "true"
	} else if !arg.IsFloat {
		g.plural = arg.Number != 1
	}
	return g
}
func numberChoice(body string, grammarFor func(int) (grammar, bool)) (string, bool) {
	digits := 0
	for digits < len(body) && body[digits] >= '0' && body[digits] <= '9' {
		digits++
	}
	if digits == 0 || body[0] == '0' || digits == len(body) || body[digits] != ':' {
		return "", false
	}
	idx, e := strconv.Atoi(body[:digits])
	if e != nil {
		return "", false
	}
	g, have := grammarFor(idx)
	if !have {
		return "", false
	}
	var forms [6]string
	count := 0
	for tail := body[digits+1:]; len(tail) > 0; {
		if count == len(forms) {
			return "", false
		}
		part, rest, more := strings.Cut(tail, ":")
		if part == "" {
			part, more = tail, false
		}
		if strings.ContainsRune(part, '[') {
			return "", false
		}
		forms[count] = part
		count++
		if !more {
			break
		}
		tail = rest
	}
	plural := 0
	if g.plural {
		plural = 1
	}
	switch count {
	case 2:
		return forms[plural], true
	case 4:
		i := 2 * plural
		if g.gender == 1 {
			i++
		}
		return forms[i], true
	case 6:
		return forms[3*plural+g.gender], true
	}
	return "", false
}
func numberForms(source string, grammarFor func(int) (grammar, bool)) string {
	if !strings.Contains(source, "[NUM") {
		return source
	}
	var out strings.Builder
	for {
		lead, tail, ok := strings.Cut(source, "[NUM")
		out.WriteString(lead)
		if !ok {
			return out.String()
		}
		body, rest, closed := strings.Cut(tail, "]")
		if !closed {
			out.WriteString("[NUM")
			out.WriteString(tail)
			return out.String()
		}
		if v, ok := numberChoice(body, grammarFor); ok {
			out.WriteString(v)
		} else {
			out.WriteString("[NUM")
			out.WriteString(body)
			out.WriteByte(']')
		}
		source = rest
	}
}
