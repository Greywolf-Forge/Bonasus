// SPDX-License-Identifier: MIT
package configfile

import (
	"bytes"
	"fmt"
	"strconv"
)

func putProfileInt(input []byte, section, key string, value int32, defaults bool) []byte {
	return putProfileValue(input, section, key, strconv.FormatInt(int64(value), 10), defaults)
}

func putProfileValue(input []byte, section, key, value string, defaults bool) []byte {
	inGroup := false
	offset := 0
	separator := "="
	if defaults {

		separator = " = "
	}
	line := []byte(key + separator + value + "\r\n")
	for offset < len(input) {
		raw, _ := iniLine(input[offset:])
		body := raw
		if offset == 0 {
			body = bytes.TrimPrefix(body, []byte{0xef, 0xbb, 0xbf})
		}
		body = bytes.TrimSpace(body)
		if len(body) > 1 && body[0] == '[' && body[len(body)-1] == ']' {
			if inGroup {
				break
			}
			inGroup = equalFold(body[1:len(body)-1], []byte(section))
		} else if field, _, ok := bytes.Cut(body, []byte("=")); inGroup && ok && equalFold(bytes.TrimSpace(field), []byte(key)) {
			if defaults {
				return input
			}
			return bytes.Join([][]byte{input[:offset], line, input[offset+len(raw):]}, nil)
		}
		offset += len(raw)
	}
	var out bytes.Buffer
	out.Write(input[:offset])
	if offset > 0 && input[offset-1] != '\n' {
		out.WriteString("\r\n")
	}
	if !inGroup {
		fmt.Fprintf(&out, "[%s]\r\n", section)
	}
	out.Write(line)
	out.Write(input[offset:])
	return out.Bytes()
}
