//go:build bts319 && (linux || windows) && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "sdk_wide.h"
*/
import "C"

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"
	"unsafe"
)

const sdkUnitBytes = C.sizeof_x5_wide

func sdkUnits(runes []rune) []C.x5_wide {
	if sdkUnitBytes == 2 {
		units := utf16.Encode(runes)
		return unsafe.Slice((*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(units))), len(units))
	}
	return unsafe.Slice((*C.x5_wide)(unsafe.Pointer(unsafe.SliceData(runes))), len(runes))
}

func sdkRunes(data unsafe.Pointer, n int) ([]rune, error) {
	if sdkUnitBytes == 2 {
		units := unsafe.Slice((*uint16)(data), n)
		for i := 0; i < len(units); i++ {
			if !utf16.IsSurrogate(rune(units[i])) {
				continue
			}
			if i+1 == len(units) || utf16.DecodeRune(rune(units[i]), rune(units[i+1])) == utf8.RuneError {
				return nil, errors.New("invalid UTF-16 pair in SDK text")
			}
			i++
		}
		return utf16.Decode(units), nil
	}
	src := unsafe.Slice((*rune)(data), n)
	for _, r := range src {
		if !utf8.ValidRune(r) {
			return nil, errors.New("invalid UTF-32 scalar in SDK text")
		}
	}
	return src, nil
}
