// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
	"math"
)

var ErrStaticEditCaretHorizontal = errors.New("StaticEdit horizontal caret geometry is not bound")

type StaticEditCaretLine struct{ X, Y, Height, DocumentHeight int32 }

func StaticEditEnsureLine(offset, client [2]int32, view [4]int32, g StaticEditCaretLine) ([2]int32, error) {
	out := offset
	if g.X < 0 || g.Y < 0 || g.Height <= 0 || g.DocumentHeight < 0 || int64(g.Y)+int64(g.Height) > int64(g.DocumentHeight) {
		return out, errors.New("invalid StaticEdit formatter geometry")
	}
	for _, n := range view {
		if n < 0 {
			return out, errors.New("negative StaticEdit ViewMargin")
		}
	}
	vw := int64(client[0]) - int64(view[0]) - int64(view[2])
	vh := int64(client[1]) - int64(view[1]) - int64(view[3])
	if vw < 0 || vh < 0 {
		vw, vh = 0, 0
	}
	right, bottom := vw-1, vh-1
	x, y, h := int64(g.X), int64(g.Y), int64(g.Height)
	ox, oy := int64(offset[0]), int64(offset[1])
	caretBottom := y + h - 1
	px, pt, pb := x-ox, y-oy, caretBottom-oy
	if px >= 0 && px <= right && pt >= 0 && pb <= bottom {
		return out, nil
	}

	if px < 0 || px > right {
		return out, ErrStaticEditCaretHorizontal
	}
	next := oy
	if vh <= h {
		doc := int64(g.DocumentHeight)
		if doc <= vh {
			next = 0
		} else {
			next = min(oy, doc-vh)
		}
	} else if pt < 0 {
		next = y - int64(view[1])
	} else if pb > bottom {
		next = caretBottom - bottom - 1
	}
	if next < math.MinInt32 || next > math.MaxInt32 {
		return out, fmt.Errorf("StaticEdit caret offset exceeds source coordinates")
	}
	out[1] = int32(next)
	return out, nil
}
