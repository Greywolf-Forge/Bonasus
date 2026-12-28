// SPDX-License-Identifier: MIT
package nap

import "strings"

func currentFactorySemantic(value string) (uint32, error) {
	value = shaderCString(value)
	for _, b := range []byte(value) {
		if b >= 128 {
			return 0, unsupportedCurrent("shader factory semantic requires its native non-ASCII case mapping")
		}
	}
	lookup := func(name string) (uint32, error) {

		if len(name) > 259 {
			name = name[:259]
		}
		if end := strings.LastIndexByte(name, '_'); end >= 0 && len(name) == end+2 && name[end+1] >= '0' && name[end+1] <= '9' {
			if strings.IndexByte(name, '_') != end {
				return 0, unsupportedCurrent("shader semantic %s requires its multiple-underscore tokenizer", value)
			}
			name = name[:end]
		}
		switch shaderAnnotationName(name) {
		case "bonematrix3":
			return 0x21, nil
		case "bonematrix4":
			return 0x22, nil
		case "skinbonematrix3":
			return 0x23, nil
		case "skinbonematrix4":
			return 0x24, nil
		case "time":
			return 0x52, nil
		case "sin_time":
			return 0x53, nil
		case "cos_time":
			return 0x54, nil
		case "tan_time":
			return 0x55, nil
		case "time_sin_cos_tan":
			return 0x56, nil
		}
		return 0, nil
	}
	if kind, err := lookup(value); err != nil || kind != 0 {
		return kind, err
	}

	name := shaderAnnotationName(value)
	inverse, transpose := false, false
	switch {
	case len(name) > 2 && strings.HasSuffix(name, "it"):
		name = name[:len(name)-2]
		inverse, transpose = true, true
	case len(name) > 5 && strings.HasSuffix(name, "trans"):
		name = name[:len(name)-5]
		transpose = true
	case len(name) > 9 && strings.HasSuffix(name, "transpose"):
		name = name[:len(name)-9]
		transpose = true
	}
	switch {
	case len(name) > 3 && strings.HasPrefix(name, "inv"):
		name = name[3:]
		inverse = true
	case len(name) > 1 && strings.HasSuffix(name, "i"):
		name = name[:len(name)-1]
		inverse = true
	case len(name) > 7 && strings.HasSuffix(name, "inverse"):
		name = name[:len(name)-7]
		inverse = true
	}
	if inverse {
		name = "Inv" + name
	}
	for _, toggle := range []bool{false, true} {
		candidate := name
		if transpose != toggle {
			candidate += "Transpose"
		}
		kind, err := lookup(candidate)
		if err != nil {
			return 0, err
		}
		if kind != 0 {
			return 0, unsupportedCurrent("shader semantic %s requires its reached matrix-class normalization argument", value)
		}
	}
	return 0, nil
}
