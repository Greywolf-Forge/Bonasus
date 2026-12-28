//go:build libgodot && cgo

// SPDX-License-Identifier: MIT
package window

/*
#cgo LDFLAGS: -ldwrite -lgdi32
#include "font_windows.h"
*/
import "C"

import (
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"bonasusx5/internal/gfc/theme"
)

func (w *Window) systemFontProfile() (*fontProfile, error) {
	if w.fontProfile == nil {
		w.fontProfile = &fontProfile{matched: make(map[fontRequest]SystemFontSource)}
	}
	return w.fontProfile, nil
}

func findSystemFont(face theme.FontFace) (SystemFontSource, error) {
	family, err := syscall.UTF16FromString(face.Family)
	if err != nil || len(family) <= 1 || len(family) > C.X5_FONT_FAMILY || face.Size <= 0 || face.Size > 0x7fffffff {
		return SystemFontSource{}, fmt.Errorf("invalid Win32 device font request %q at %d", face.Family, face.Size)
	}
	var match C.x5_font_match
	weight := C.int32_t(400)
	if strings.Contains(face.Style, "Bold") {
		weight = 700
	}
	var italic C.int32_t
	if strings.Contains(face.Style, "Italic") {
		italic = 1
	}
	hr := C.x5_device_font((*C.uint16_t)(unsafe.Pointer(&family[0])), C.int32_t(face.Size), weight, italic, &match)
	if hr != 0 {
		return SystemFontSource{}, fmt.Errorf("match system font %q / %q: GDI/DirectWrite HRESULT 0x%08x", face.Family, face.Style, uint32(hr))
	}
	name := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&match.family[0])), len(match.family)))
	file := syscall.UTF16ToString(unsafe.Slice((*uint16)(unsafe.Pointer(&match.file[0])), len(match.file)))
	if name == "" || !filepath.IsAbs(file) || match.index >= 0x7fff {
		return SystemFontSource{}, fmt.Errorf("invalid device font match %q in %q (index %d)", name, file, match.index)
	}
	style := deviceStyle(theme.FontFace{Bold: match.bold != 0, Italic: match.italic != 0})
	return SystemFontSource{Family: name, Style: style, File: file, Index: int(match.index)}, nil
}
