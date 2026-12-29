package caption

import (
	"fmt"
	"strconv"
	"strings"

	"bonasusx5/internal/gametext"
)

func Format(text string, justify int32) (string, string) {
	return FormatText(text, justify, false, nil)
}

func Segments(text string) ([]string, string) {
	formatted, plain := FormatText(text, 1, true, nil)
	return strings.Split(formatted, "\x00"), plain
}

func FormatText(text string, justify int32, objects bool, project func(string, int) string) (string, string) {
	return FormatStyled(text, justify, objects, project, nil)
}

type FontSpan func(role int, style string) (opening, closing string)

func splitTag(raw string) (string, string) {
	end := len(raw)
	if i := strings.IndexByte(raw, '='); i >= 0 {
		end = i + 1
	}
	name := strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, raw[:end])
	return name, raw[end:]
}

func FormatStyled(text string, justify int32, objects bool, project func(string, int) string, face FontSpan) (string, string) {
	return formatStyled(text, justify, objects, project, face, nil, nil, colorAsWritten)
}

func FormatForcedColor(text string, justify int32, objects bool, project func(string, int) string, face FontSpan) (string, string) {
	return formatStyled(text, justify, objects, project, face, nil, nil, colorForced)
}

type colorPaint uint8

const (
	colorAsWritten colorPaint = iota
	colorForced
	colorSourceAlpha
)

func FormatSourceAlpha(text string, justify int32, objects bool, project func(string, int) string, face FontSpan) (string, string) {
	return formatStyled(text, justify, objects, project, face, nil, nil, colorSourceAlpha)
}

type LinkSpan func(opening int) (before, after string)

func FormatLinked(text string, justify int32, objects bool, project func(string, int) string, face FontSpan, link LinkSpan) (string, string) {
	return formatStyled(text, justify, objects, project, face, link, nil, colorAsWritten)
}

func formatStyled(text string, justify int32, objects bool, project func(string, int) string, face FontSpan, link LinkSpan, capture *linkCapture, colorMode colorPaint) (string, string) {
	return formatStyledCapture(text, justify, objects, project, face, link, capture, colorMode, nil)
}

func formatStyledCapture(text string, justify int32, objects bool, project func(string, int) string, face FontSpan, link LinkSpan, capture *linkCapture, colorMode colorPaint, word *wordCapture) (string, string) {
	var b, plain strings.Builder
	var active []sourceSpan
	symbolRole, linkOpening := -1, 0
	writePlain := func(part string) {
		plain.WriteString(part)
		if word != nil {
			word.text(part, active, symbolRole)
		}
		if capture != nil {
			capture.text(part)
		}
	}
	writeText := func(part string) {
		writePlain(part)
		if project != nil {
			part = project(part, symbolRole)
		}
		b.WriteString(part)
	}
	open := func(tag, prefix, closing string) {
		b.WriteString(prefix)
		active = append(active, sourceSpan{tag: tag, opening: prefix, closing: closing})
	}
	indexOf := func(tag string) int {
		for i := len(active) - 1; i >= 0; i-- {
			if active[i].tag == tag {
				return i
			}
		}
		return -1
	}
	closeTag := func(tag string) bool {
		i := indexOf(tag)
		if i < 0 {
			return false
		}

		for j := len(active) - 1; j >= i; j-- {
			b.WriteString(active[j].closing)
		}
		if tag == "link" && capture != nil {
			capture.close(plain.String())
		}
		active = append(active[:i], active[i+1:]...)
		for j := i; j < len(active); j++ {
			b.WriteString(active[j].opening)
		}
		return true
	}
	resetFont := func() { closeTag("font"); closeTag("b"); closeTag("i") }
	if justify&4 != 0 {
		open("align", "[center]", "[/center]")
	} else if justify&2 != 0 {
		open("align", "[right]", "[/right]")
	}
	special := "<[&"
	if objects {
		special += "\x00"
	}
	for len(text) != 0 {
		i := strings.IndexAny(text, special)
		if i < 0 {
			writeText(text)
			break
		}
		writeText(text[:i])
		text = text[i:]
		if objects && text[0] == 0 {
			for j := len(active) - 1; j >= 0; j-- {
				b.WriteString(active[j].closing)
			}
			b.WriteByte(0)
			for _, span := range active {
				b.WriteString(span.opening)
			}
			text = text[1:]
			continue
		}
		if text[0] == '&' {

			literal, n, err := gametext.EntityPrefix(text[1:])
			if err == gametext.ErrEmptyEntityNumber {

				literal = "\x00"
			} else if err != nil {

				literal = "&"
			}
			switch literal {
			case "[":
				b.WriteString("[lb]")
				writePlain("[")
			case "\x00":

				writeText("\n")
			case "":
			default:
				writeText(literal)
			}
			text = text[1+n:]
			continue
		}
		if text[0] == '[' {
			b.WriteString("[lb]")
			writePlain("[")
			text = text[1:]
			continue
		}
		end := strings.IndexByte(text, '>')
		if end < 0 || strings.ContainsRune(text[1:end], '<') {
			b.WriteByte('<')
			writePlain("<")
			text = text[1:]
			continue
		}
		t, operand := splitTag(text[1:end])

		if t == "font" {
			text = text[end+1:]
			continue
		}
		if capture != nil {
			capture.tag(t)
		}
		handled := true
		switch {
		case t == "tab":
			b.WriteByte('\t')
			writePlain("\t")
		case t == "u":
			if indexOf(t) < 0 {
				open(t, "[u]", "[/u]")
			}
		case t == "/u":
			closeTag("u")
		case t == "b" || t == "i":
			if indexOf("font") < 0 && indexOf(t) < 0 {
				open(t, "["+t+"]", "[/"+t+"]")
			}
		case t == "/font":
			resetFont()
		case t == "/b" || t == "/i":
			if indexOf("font") < 0 {
				closeTag(t[1:])
			}
		case t == "/color":

			if i := indexOf("color"); i >= 0 {
				handled = active[i].hasColor
				closeTag("color")
			}
		case strings.HasPrefix(t, "/"):
			handled = closeTag(t[1:])
		case t == "font=":
			role := strings.TrimRight(operand, "bi")
			sizes := [...]int{14, 12, 14, 16, 22}
			n, err := strconv.Atoi(role)
			style := strings.TrimPrefix(operand, role)
			if err != nil || n < 0 || n >= len(sizes) || (style != "" && style != "b" && style != "i" && style != "bi") {
				handled = false
				break
			}
			symbolRole = n
			var before, after string
			if face != nil {
				before, after = face(n, style)
			}
			if before == "" {
				before, after = fmt.Sprintf("[font_size=%d]", sizes[n]), "[/font_size]"
				for _, attr := range style {
					before += "[" + string(attr) + "]"
					after = "[/" + string(attr) + "]" + after
				}
			}
			resetFont()
			open("font", before, after)
			active[len(active)-1].fontRole, active[len(active)-1].fontStyle = n, style
		case t == "color=":
			channels := strings.Split(operand, ",")

			if len(channels) != 3 && len(channels) != 4 {
				handled = false
				break
			}
			var rgba [4]byte
			for j, c := range channels {
				u, e := strconv.ParseUint(strings.TrimSpace(c), 10, 8)
				if e != nil {
					handled = false
					break
				}
				rgba[j] = byte(u)
			}
			if handled {
				if colorMode == colorForced {
					open("color", "", "")
				} else {
					if colorMode == colorSourceAlpha {
						rgba[3] = 255
					}
					open("color", fmt.Sprintf("[color=#%02x%02x%02x%02x]", rgba[0], rgba[1], rgba[2], rgba[3]), "[/color]")
				}
				active[len(active)-1].color, active[len(active)-1].hasColor = rgba, true
			}
		case t == "link=":
			if capture != nil {
				capture.open(linkOpening, operand, plain.Len())
			}
			var before, after string
			if link != nil {
				before, after = link(linkOpening)
			}
			open("link", before, after)
			linkOpening++
		default:
			handled = false
		}
		if !handled {
			if t == "color=" {
				open("color", "", "")
			}
			writePlain(text[:end+1])
			b.WriteString(strings.ReplaceAll(text[:end+1], "[", "[lb]"))
		}
		text = text[end+1:]
	}
	if word != nil {
		word.endStyle = captureWordStyle(active, symbolRole)
	}
	if capture != nil && capture.current >= 0 {

		capture.balanced = false
	}
	for len(active) > 0 {
		closeTag(active[len(active)-1].tag)
	}
	return b.String(), plain.String()
}
