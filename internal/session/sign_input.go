//go:build bts319 && linux && amd64 && cgo

package session

import (
	"unsafe"

	"bonasusx5/internal/gamecore"
)

const signMode = 2

func (h *services) targetMapSign(p gamecore.Provider, plot unsafe.Pointer, x, y int32) error {
	return h.editMapSign(p, plot, x, y, false)
}

func (h *services) editMapSign(p gamecore.Provider, plot unsafe.Pointer, x, y int32, createOnly bool) error {
	if visible, err := activePlotRevealed(p, plot); err != nil || !visible {
		return err
	}
	q := signGraphQueries{host: h, provider: p, world: h.signs.world}
	player, err := q.activePlayer()
	if err != nil {
		return err
	}
	at, err := h.signs.find(x, y, player)
	if err != nil {
		return err
	}
	if at >= 0 && createOnly {
		return nil
	}
	if at >= 0 {

		player, err = q.activePlayer()
		if err != nil {
			return err
		}
		if err = RemoveMapSign(p, x, y, player); err != nil {
			return err
		}
		return h.finishInput(p)
	}

	if blocked, err := h.landmarkBlocked(p, x, y); err != nil || blocked {
		return err
	}
	player, err = q.activePlayer()
	if err != nil {
		return err
	}
	return h.openSignPopup(p, x, y, player)
}
