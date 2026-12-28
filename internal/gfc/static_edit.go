// SPDX-License-Identifier: MIT
package gfc

import (
	"fmt"
	"math"
)

type StaticEditPresence struct{ Horizontal, Vertical bool }

func StaticEditBars(client, content, bar [2]int32, old StaticEditPresence) (next [2]int32, presence StaticEditPresence, err error) {
	for i := range 2 {
		if client[i] <= 0 || content[i] <= 0 || bar[i] <= 0 {
			return next, presence, fmt.Errorf("StaticEdit requires positive client/provider/bar metrics")
		}
	}
	if bar[0] != bar[1] {
		return next, presence, fmt.Errorf("nonsquare StaticEdit scrollbar geometry is not qualified")
	}
	cw, ch, sw, sh := int64(client[0]), int64(client[1]), int64(bar[0]), int64(bar[1])
	width, height := cw, ch
	if old.Vertical {
		width += sw
	}
	if old.Horizontal {
		height += sh
	}
	if width > math.MaxInt32 || height > math.MaxInt32 || width <= sw || height <= sh {
		return next, presence, fmt.Errorf("StaticEdit full client outside ordinary scrollbar domain")
	}
	if old.Vertical && ch+sh > math.MaxInt32 || old.Horizontal && cw+sw > math.MaxInt32 {
		return next, presence, fmt.Errorf("StaticEdit lookahead exceeds signed source arithmetic")
	}
	x, y := cw, ch
	if old.Vertical && int64(content[1]) <= ch+sh {
		x += sw
	}
	if old.Horizontal && int64(content[0]) <= cw+sw {
		y += sh
	}
	presence.Horizontal = int64(content[0]) > x
	presence.Vertical = presence.Horizontal && int64(content[1]) > height-sh
	if !presence.Vertical && int64(content[1]) > y {
		presence.Vertical = true
		if int64(content[0]) > width-sw {
			presence.Horizontal = true
		}
	}
	if presence.Vertical {
		width -= sw
	}
	if presence.Horizontal {
		height -= sh
	}
	return [2]int32{int32(width), int32(height)}, presence, nil
}

func StaticEditContentOffset(offset, old, content, entryClient [2]int32) [2]int32 {
	for i := range 2 {
		if content[i] < old[i] {
			offset[i] = min(offset[i], max(0, content[i]-entryClient[i]))
		}
	}
	return offset
}

func StaticEditWheel(offset, client, content [2]int32, bars StaticEditPresence, control, forward bool) ([2]int32, error) {
	axis := 1
	if content[0] > client[0] && bars.Horizontal && (!bars.Vertical || control) {
		axis = 0
	}
	return staticEditPercentCount(offset, client, content, axis, 1, 15, forward)
}
