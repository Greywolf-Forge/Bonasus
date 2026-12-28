//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
)

func (h *services) entityWorldAudioAllowed() (bool, error) {
	if h == nil {
		return false, errors.New("world audio has no session owner")
	}
	return !h.worldAudio.namedDisabled, nil
}

func EnableWorldSounds(p gamecore.Provider, enabled bool) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	return h.worldAudio.enable(h.output, h.soundtrack.current, enabled)
}
