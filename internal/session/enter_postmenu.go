//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/gamecore"
	"errors"
)

func preMenuOwner(p gamecore.Provider) (*services, error) {
	if err := Check(p); err != nil {
		return nil, err
	}
	h := activeClient.Load().host
	if !h.preMenu {
		return nil, errors.New("operation requires loaded pre-menu globals")
	}
	return h, nil
}

func EnterPostMenu(p gamecore.Provider, loadingFromMain bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.soundtrack.main && !loadingFromMain {
		h.stopSoundtrack()
		h.soundtrack.main = false
	}
	if h.postMenu {
		return nil
	}
	_, err := h.enterPostMenu(p)
	return err
}
func (h *services) enterPostMenu(p gamecore.Provider) (PostMenuResult, error) {
	if !h.preMenu {
		return PostMenuResult{}, errors.New("post-menu requires live pre-menu globals")
	}
	result, err := readPostMenuGlobals(p, h)
	if err == nil {
		h.postMenu = true
	}
	return result, err
}
