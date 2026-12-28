//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

type RestoredPython struct {
	Bytes  int
	Called bool
}

func RestoreSavedPython(p gamecore.Provider, load func([]byte) error) (RestoredPython, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return RestoredPython{}, err
	}
	if h.cold == nil || !h.cold.statistics || h.cold.python || !h.appInitialized || load == nil {
		return RestoredPython{}, errors.New("saved Python requires the application interpreter and a freshly restored SDK world")
	}
	c := h.cold
	c.python = true
	data := c.envelope.Python
	if len(data) == 0 {
		return RestoredPython{}, nil
	}
	if err := load(data); err != nil {
		h.fail(err)
		return RestoredPython{}, err
	}
	if err := Check(p); err != nil {
		return RestoredPython{}, err
	}
	return RestoredPython{len(data), true}, nil
}
