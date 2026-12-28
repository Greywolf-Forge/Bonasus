package configfile

import (
	"bytes"
	"fmt"
	"strings"
)

func insert(input []byte, group, key, description, fallback string) ([]byte, error) {
	if err := iniName(group); err != nil {
		return nil, err
	}
	if err := iniName(key); err != nil {
		return nil, err
	}
	if strings.ContainsAny(description+fallback, "\r\n\x00") {
		return nil, fmt.Errorf("%w: description and fallback must be single-line strings", ErrUnsupportedINI)
	}
	text, err := iniText(input)
	if err != nil {
		return nil, err
	}
	header := []byte("[" + group + "]\n")
	writtenDefault := fallback
	if writtenDefault == "" {
		writtenDefault = "0"
	}
	block := []byte("\n; " + description + "\n" + key + " = " + writtenDefault + "\n")
	var output []byte
	matched := false
	for len(text) != 0 {
		line, rest := iniLine(text)
		text = rest
		output = append(output, line...)
		if bytes.Equal(line, header) {
			output = append(output, block...)
			matched = true
		}
	}
	if !matched {
		output = append(output, '\n')
		output = append(output, header...)
		output = append(output, block...)
	}
	return bytes.ReplaceAll(output, []byte{'\n'}, []byte{'\r', '\n'}), nil
}
