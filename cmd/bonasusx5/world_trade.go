//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"bonasusx5/internal/session"
)

type tradeGroup struct{ side, item int }
type tradeFolds map[tradeGroup]bool

func groupOf(item session.TradeChoice) tradeGroup {
	return tradeGroup{item.Side, item.Row.Item}
}

type tradeLine struct {
	index  int
	height int32
	branch bool
}

func tradePages(choices []session.TradeChoice, indices []int, folded tradeFolds, height int32) [][]tradeLine {
	const heading = 25
	pages := [][]tradeLine{nil}
	left := height
	put := func(line tradeLine) {
		i := len(pages) - 1
		pages[i] = append(pages[i], line)
		left -= line.height
	}
	var previous tradeGroup
	for j, i := range indices {
		item := choices[i]
		group := groupOf(item)
		branch := !item.Selected && item.Heading != ""
		first := branch && (j == 0 || group != previous)
		previous = group
		closed := branch && folded[group]
		if closed && !first {
			continue
		}
		size := int32(25)
		if item.Icon != "" {
			size = 32
		}
		need := size
		if closed {
			need = 0
		}
		if first {
			need += heading
		}
		if left < need && len(pages[len(pages)-1]) != 0 {
			pages = append(pages, nil)
			left = height
			first = branch
		}
		if first {
			put(tradeLine{index: i, height: heading, branch: true})
		}
		if !closed {
			put(tradeLine{index: i, height: size})
		}
	}
	return pages
}
