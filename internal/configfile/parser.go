package configfile

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
)

var ErrUnsupportedINI = errors.New("selected INI is outside the qualified query profile")

type iniParser struct {
	groups []iniGroup
}

type iniGroup struct {
	name string
	keys []iniInt
}

type iniInt struct {
	name        string
	value       int32
	unavailable error
}

func (p *iniParser) load(input []byte) error {
	text, err := iniText(input)
	if err != nil {
		return err
	}
	group := -1
	for lineNumber := 1; len(text) != 0; lineNumber++ {
		line, rest := iniLine(text)
		text = rest
		line = bytes.Trim(line, " \t\n\v\f\r")
		if len(line) == 0 || line[0] == ';' {
			continue
		}
		if line[0] == '[' && line[len(line)-1] == ']' {

			name := strings.TrimRight(strings.TrimLeft(string(line), "["), "]")
			p.groups = append(p.groups, iniGroup{name: name})
			group = len(p.groups) - 1
			continue
		}
		if group < 0 {
			continue
		}
		equal := bytes.IndexByte(line, '=')
		if equal <= 0 || equal == len(line)-1 {
			continue
		}
		name := string(bytes.Trim(line[:equal], " \t\n\v\f\r"))
		value, unavailable := atoi32(string(bytes.Trim(line[equal+1:], " \t\n\v\f\r")))
		if unavailable != nil {
			unavailable = fmt.Errorf("INI line %d: %w", lineNumber, unavailable)
		}
		p.groups[group].keys = append(p.groups[group].keys, iniInt{name: name, value: value, unavailable: unavailable})
	}
	return nil
}

func (p *iniParser) queryInt(group, key string) (int32, bool, error) {
	for i := range p.groups {
		g := &p.groups[i]
		if err := iniName(g.name); err != nil {
			return 0, false, fmt.Errorf("INI group comparison: %w", err)
		}
		if !equalFold([]byte(g.name), []byte(group)) {
			continue
		}
		for _, entry := range g.keys {
			if err := iniName(entry.name); err != nil {
				return 0, false, fmt.Errorf("INI key comparison: %w", err)
			}
			if equalFold([]byte(entry.name), []byte(key)) {
				if entry.unavailable != nil {
					return 0, true, entry.unavailable
				}
				return entry.value, true, nil
			}
		}
		return 0, false, nil
	}
	return 0, false, nil
}

func iniName(name string) error {
	if strings.ContainsAny(name, "\r\n\x00") {
		return fmt.Errorf("%w: group and key must be single-line strings", ErrUnsupportedINI)
	}
	for i := range len(name) {
		if name[i] >= 0x80 {
			return fmt.Errorf("%w: non-ASCII group or key requires source locale behavior", ErrUnsupportedINI)
		}
	}
	return nil
}

func iniText(input []byte) ([]byte, error) {
	if bytes.IndexByte(input, 0) >= 0 ||
		bytes.HasPrefix(input, []byte{0xff, 0xfe}) ||
		bytes.HasPrefix(input, []byte{0xfe, 0xff}) {
		return nil, fmt.Errorf("%w: text is outside the eight-bit FTextFile codec", ErrUnsupportedINI)
	}
	return bytes.ReplaceAll(input, []byte{'\r'}, nil), nil
}

func iniLine(text []byte) ([]byte, []byte) {
	n := bytes.IndexByte(text, '\n')
	if n < 0 {
		return text, nil
	}
	return text[:n+1], text[n+1:]
}

func atoi32(text string) (int32, error) {
	text = strings.TrimLeft(text, " \t\n\v\f\r")
	if text == "" {
		return 0, nil
	}
	if text[0] >= 0x80 {
		return 0, fmt.Errorf("%w: atoi leading byte requires source locale behavior", ErrUnsupportedINI)
	}
	negative := text[0] == '-'
	start := 0
	if negative || text[0] == '+' {
		start++
	}
	var word uint32
	for end := start; end < len(text) && '0' <= text[end] && text[end] <= '9'; end++ {
		word = word*10 + uint32(text[end]-'0')
	}
	if negative {
		word = 0 - word
	}
	return int32(word), nil
}
