//go:build libgodot && (linux || windows) && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/gfc/theme"

type fontProfile struct {
	faces        []SystemFontSource
	replacements map[string]string
	matched      map[fontRequest]SystemFontSource
}

type fontRequest struct {
	family, style string
	size          int
}

func (p *fontProfile) match(face theme.FontFace) (SystemFontSource, error) {
	key := fontRequest{face.Family, face.Style, face.Size}
	if src, ok := p.matched[key]; ok {
		return src, nil
	}
	src, err := findSystemFont(face)
	if err != nil {
		return SystemFontSource{}, err
	}
	if p.matched == nil {
		p.matched = make(map[fontRequest]SystemFontSource)
	}
	p.matched[key] = src
	return src, nil
}
