package sfnt

import (
	"encoding/binary"
	"errors"
	"unicode"
)

func LatinAliases(data []byte, letters string) (map[rune]rune, error) {
	tables, _, err := Tables(data, 0, "cmap")
	if err != nil {
		return nil, err
	}
	chars, err := unicodeSegments(tables["cmap"])
	if err != nil || chars == nil {
		return nil, err
	}
	ids := map[uint16]rune{}
	for _, letter := range letters {
		if letter <= 255 || letter > 0xffff || !unicode.IsLetter(letter) {
			continue
		}
		glyph := chars.glyph(uint16(letter))
		if glyph == 0 || glyph == chars.glyph('?') || glyph == chars.glyph(0xfffd) {
			continue
		}
		if _, ok := ids[glyph]; ok {
			ids[glyph] = 0
		} else {
			ids[glyph] = letter
		}
	}
	var aliases map[rune]rune
	for legacy := rune(0xc0); legacy <= 255; legacy++ {
		target := ids[chars.glyph(uint16(legacy))]
		if target == 0 || !unicode.IsLetter(legacy) || unicode.IsUpper(legacy) != unicode.IsUpper(target) {
			continue
		}
		if aliases == nil {
			aliases = make(map[rune]rune)
		}
		aliases[legacy] = target
	}
	return aliases, nil
}

type segments []byte

func unicodeSegments(cmap []byte) (segments, error) {
	u16, u32 := binary.BigEndian.Uint16, binary.BigEndian.Uint32
	if len(cmap) < 4 || u16(cmap) != 0 || int(u16(cmap[2:])) > (len(cmap)-4)/8 {
		return nil, errors.New("invalid cmap directory")
	}
	for i := range int(u16(cmap[2:])) {
		rec := cmap[4+8*i:]
		if u16(rec) != 3 || u16(rec[2:]) != 1 {
			continue
		}
		off := uint64(u32(rec[4:]))
		if off+2 > uint64(len(cmap)) {
			return nil, errors.New("truncated cmap offset")
		}
		sub := cmap[off:]
		if u16(sub) != 4 {
			continue
		}
		if len(sub) < 16 || int(u16(sub[2:])) > len(sub) {
			return nil, errors.New("truncated cmap format 4")
		}
		n := int(u16(sub[6:])) / 2
		if n == 0 || sub[7]&1 != 0 || 16+8*n > int(u16(sub[2:])) {
			return nil, errors.New("invalid cmap segment count")
		}
		sub = sub[:u16(sub[2:])]
		last := -1
		for i := range n {
			start, end := int(u16(sub[16+2*n+2*i:])), int(u16(sub[14+2*i:]))
			pos := 16 + 6*n + 2*i
			offset := int(u16(sub[pos:]))
			if start <= last || end < start || offset != 0 && (offset%2 != 0 || pos+offset < 16+8*n || pos+offset+2*(end-start+1) > len(sub)) {
				return nil, errors.New("invalid cmap segment range")
			}
			last = end
		}
		if last != 0xffff {
			return nil, errors.New("missing cmap terminator")
		}
		return sub, nil
	}
	return nil, nil
}

func (s segments) glyph(code uint16) uint16 {
	u16 := binary.BigEndian.Uint16
	n := int(u16(s[6:])) / 2
	for i := range n {
		if code > u16(s[14+2*i:]) {
			continue
		}
		start := u16(s[16+2*n+2*i:])
		if code < start {
			return 0
		}
		delta := u16(s[16+4*n+2*i:])
		pos := 16 + 6*n + 2*i
		if off := int(u16(s[pos:])); off != 0 {
			code = u16(s[pos+off+2*int(code-start):])
			if code == 0 {
				return 0
			}
		}
		return code + delta
	}
	return 0
}
