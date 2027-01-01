// SPDX-License-Identifier: MIT

package caption

import (
	"errors"
	"fmt"
	"math"
	"unicode/utf16"

	"bonasusx5/internal/gametext"
)

func BitmapWidth(banks *gametext.CaptionBanks, text string) (int32, error) {
	if banks == nil || banks.Small == nil || banks.Large == nil || banks.Small.Font == nil || banks.Large.Font == nil {
		return 0, errors.New("simulation needs both GameFont banks")
	}
	var width int64
	var issue error
	FormatText(text, 0, false, func(part string, role int) string {
		if issue != nil {
			return part
		}
		font := banks.Large.Font
		if role >= 0 && role < 3 {
			font = banks.Small.Font
		}
		for _, code := range utf16.Encode([]rune(part)) {
			g, ok := font.Glyphs[code]
			if !ok {
				g, ok = font.Glyphs[font.DefaultCode]
			}
			if !ok && banks.Large.Font.SymbolStart != 0 && code >= banks.Large.Font.SymbolStart {

				continue
			}
			if !ok {
				issue = fmt.Errorf("no GameFont cell for U+%04X", code)
				break
			}
			width += int64(g.Width) + 1 - int64(g.Subtract)
			if width < 0 || width > math.MaxInt32 {
				issue = errors.New("caption width outside SDK range")
				break
			}
		}
		return part
	})
	if issue != nil {
		return 0, issue
	}
	return int32(width), nil
}
