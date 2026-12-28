package xmlhost

import (
	"fmt"
	"strings"
)

type CodePage uint16

const (
	CommonACP   CodePage = 0
	Windows1250 CodePage = 1250
	Windows1252 CodePage = 1252
)

func (cp CodePage) valid() bool { return cp == CommonACP || cp == Windows1250 || cp == Windows1252 }

func (cp CodePage) high(b byte) (rune, bool) {
	i := b - 128
	switch cp {
	case Windows1250:
		return cp1250[i], true
	case Windows1252:
		return cp1252[i], true
	case CommonACP:
		return cp1250[i], cp1250[i] == cp1252[i]
	default:
		return 0, false
	}
}

func (cp CodePage) Decode(data []byte) (string, error) {
	if !cp.valid() {
		return "", fmt.Errorf("unsupported SDK code page %d", cp)
	}
	var text strings.Builder
	text.Grow(len(data))
	for i, b := range data {
		if b < 128 {
			text.WriteByte(b)
			continue
		}
		r, ok := cp.high(b)
		if !ok {
			return "", fmt.Errorf("byte %#x at offset %d requires an explicit SDK code page", b, i)
		}
		text.WriteRune(r)
	}
	return text.String(), nil
}

var encodings = func() map[CodePage]map[rune]byte {
	m := map[CodePage]map[rune]byte{}
	for _, cp := range []CodePage{CommonACP, Windows1250, Windows1252} {
		chars := make(map[rune]byte)
		for i := 128; i <= 255; i++ {
			if r, ok := cp.high(byte(i)); ok {
				chars[r] = byte(i)
			}
		}
		m[cp] = chars
	}
	return m
}()

func (cp CodePage) Encode(text string) (string, error) {
	return cp.encode(text, "")
}

const nameFits1252 = "AaAaAaCcCcCcCcDd\xd0dEeEeEeEeEeGgGg" +
	"GgGgHhHhIiIiIiIiIi??JjKk?LlLlLl?" +
	"?LlNnNnNn???OoOoOo\x8c\x9cRrRrRrSsSsSs" +
	"\x8a\x9aTtTtTtUuUuUuUuUuUuWwYy\x9fZzZz\x8e\x9e?"

func (cp CodePage) encode(text, fits string) (string, error) {
	table, ok := encodings[cp]
	if !ok {
		return "", fmt.Errorf("unsupported SDK code page %d", cp)
	}
	for i, b := range []byte(text) {
		if b < 128 {
			continue
		}
		var out strings.Builder
		out.Grow(len(text))
		out.WriteString(text[:i])
		for _, r := range text[i:] {
			if r < 128 {
				out.WriteByte(byte(r))
				continue
			}
			v, found := table[r]
			if i := int(r) - 0x100; !found && i >= 0 && i < len(fits) && fits[i] != '?' {
				v, found = fits[i], true
			}
			if !found {
				return "", fmt.Errorf("%U cannot round-trip through SDK code page %d", r, cp)
			}
			out.WriteByte(v)
		}
		return out.String(), nil
	}
	return text, nil
}
