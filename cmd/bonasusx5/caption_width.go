package main

import (
	"strings"

	"bonasusx5/internal/gametext"
	"bonasusx5/internal/gfc/theme"
)

const captionWidthBudget = 256 << 10
const captionEntryCost = 64

type captionWidthCache struct {
	face   *theme.FontFace
	banks  *gametext.CaptionBanks
	values map[string]int32
	used   int
}

func (c *captionWidthCache) lookup(face *theme.FontFace, banks *gametext.CaptionBanks, text string) (int32, bool) {
	if c.face != face || c.banks != banks {
		clear(c.values)
		c.used, c.face, c.banks = 0, face, banks
	}
	width, ok := c.values[text]
	return width, ok
}

func (c *captionWidthCache) remember(text string, width int32) {
	if len(text) > captionWidthBudget-captionEntryCost {
		return
	}
	cost := len(text) + captionEntryCost
	if c.used+cost > captionWidthBudget {
		clear(c.values)
		c.used = 0
	}
	if c.values == nil {
		c.values = make(map[string]int32)
	}
	c.values[strings.Clone(text)] = width
	c.used += cost
}
