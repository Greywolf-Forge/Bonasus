//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (h *services) flagHighlightAlpha(selected, hovered bool) (float32, error) {
	if h == nil || !h.unitFrame.initialized {
		return 0, errors.New("flag: highlight lost its application context")
	}
	sample := h.unitFrame.highlightProcess()
	return presentation.HighlightAlpha(*sample, selected, hovered), nil
}
