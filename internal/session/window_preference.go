//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func BindInitialFullscreen(p gamecore.Provider, fullscreen bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.initialFullscreen != nil {
		return nil
	}
	if len(h.graphicsPreferences) <= 8 {
		return errors.New("active graphics options omit the fullscreen ABI ordinal")
	}
	h.initialFullscreen = &fullscreen
	h.graphicsPreferences[8] = fullscreen
	return nil
}

func (h *services) changeFullscreenPreference(value bool) error {
	text := "0"
	if value {
		text = "1"
	}
	_, err := h.changeINIValue("CONFIG", "FullScreen", text)
	return err
}
