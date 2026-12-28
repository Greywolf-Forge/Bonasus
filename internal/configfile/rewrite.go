package configfile

import (
	"bytes"
	"errors"
	"strings"
)

func rewrite(input []byte, group, key, value string) ([]byte, bool, error) {
	if group == "" || key == "" || strings.ContainsAny(group+key+value, "\r\n\x00") {
		return nil, false, errors.New("INI mutation requires single-line group, key and value")
	}
	for _, c := range []byte(group + key) {
		if c >= 0x80 {
			return nil, false, errors.New("INI mutation requires ASCII group and key")
		}
	}
	if bytes.IndexByte(input, 0) >= 0 || bytes.HasPrefix(input, []byte{0xff, 0xfe}) || bytes.HasPrefix(input, []byte{0xfe, 0xff}) {
		return nil, false, errors.New("selected INI is outside the eight-bit FTextFile codec")
	}
	text := bytes.ReplaceAll(input, []byte{'\r'}, nil)
	header := []byte("[" + group + "]\n")
	replacement := []byte(key + " = " + value + "\n")
	var out []byte
	var inGroup, matched bool
	for len(text) != 0 {
		n := bytes.IndexByte(text, '\n')
		if n < 0 {
			n = len(text)
		} else {
			n++
		}
		line := text[:n]
		text = text[n:]

		if space := bytes.IndexByte(line, ' '); inGroup && space >= 0 && space <= len(key) && equalFold(line[:space], []byte(key[:space])) {
			line = replacement
			matched = true
		}
		out = append(out, line...)

		if line[0] == '[' {
			inGroup = equalFold(line, header)
		}
	}
	return bytes.ReplaceAll(out, []byte{'\n'}, []byte{'\r', '\n'}), matched, nil
}

func equalFold(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i, c := range a {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		d := b[i]
		if d >= 'A' && d <= 'Z' {
			d += 'a' - 'A'
		}
		if c != d {
			return false
		}
	}
	return true
}
