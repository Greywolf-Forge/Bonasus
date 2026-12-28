// SPDX-License-Identifier: MIT
package window

import (
	"strings"
	"unicode/utf8"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/xmlhost"
)

var captionC1 = func() [32]rune {
	var table [32]rune
	for i := range table {
		b := byte(0x80 + i)
		table[i] = rune(b)
		if decoded, err := xmlhost.CommonACP.Decode([]byte{b}); err == nil {
			table[i], _ = utf8.DecodeRuneInString(decoded)
		}
	}
	return table
}()

func deviceCaptionRune(r rune) rune {
	if r >= 0x80 && r < 0xa0 {
		return captionC1[r-0x80]
	}
	return r
}

func projectGameCaption(text string, role int, banks *gametext.CaptionBanks, smallTag, largeTag string) string {
	return projectGameCaptionPass(text, role, banks, smallTag, largeTag, false)
}

func projectGameCaptionPass(text string, role int, banks *gametext.CaptionBanks, smallTag, largeTag string, shadow bool) string {
	font, cutoff, tag := gameCaptionBank(role, banks, smallTag, largeTag)
	if font == nil && !strings.Contains(text, "\xc2") {
		return text
	}
	var out strings.Builder
	start := -1
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		at := i
		i += size

		if r > 0xffff || (r == utf8.RuneError && size == 1) {
			continue
		}
		if font == nil || uint16(r) < cutoff {
			if ch := deviceCaptionRune(r); ch != r {
				out.WriteString(text[max(0, start):at])
				out.WriteRune(ch)
				start = i
			}
			continue
		}
		if start < 0 {
			start = 0
		}
		out.WriteString(text[start:at])
		requested, resolved := uint16(r), uint16(r)
		_, present := font.Glyphs[resolved]
		if !present {
			resolved = font.DefaultCode
			_, present = font.Glyphs[resolved]
		}
		if present {
			out.WriteString(tag)

			neutral := requested >= font.SymbolStart
			if neutral {
				if shadow {
					out.WriteString("[color=#00000000]")
				} else {
					out.WriteString("[color=#ffffffff]")
				}
			}
			out.WriteRune(rune(resolved))
			if neutral {
				out.WriteString("[/color]")
			}
			out.WriteString("[/font]")
		}

		start = i
	}
	if start < 0 {
		return text
	}
	out.WriteString(text[start:])
	return out.String()
}

func gameCaptionBank(role int, banks *gametext.CaptionBanks, smallTag, largeTag string) (*gametext.BitmapFont, uint16, string) {
	if banks == nil || banks.Large == nil || banks.Large.Font == nil || banks.Large.Font.SymbolStart == 0 {
		return nil, 0, ""
	}
	bank, tag := banks.Large, largeTag
	if role >= 0 && role < 3 {
		bank, tag = banks.Small, smallTag
	}
	if bank == nil || bank.Font == nil || tag == "" {
		return nil, 0, ""
	}
	return bank.Font, banks.Large.Font.SymbolStart, tag
}

func gameCaptionAdvance(g gametext.Glyph) int { return g.Width + 1 - g.Subtract }
