//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/userprofile"
)

func SetGraphicsLevel(p gamecore.Provider, profile *userprofile.Profile, level int32) error {
	if err := Check(p); err != nil {
		return err
	}
	return activeClient.Load().host.setGraphicsLevel(profile, level)
}

func (h *services) setGraphicsLevel(profile *userprofile.Profile, level int32) error {
	if profile == nil || h.mapProfile != profile {
		return errors.New("graphics level requires the current profile owner")
	}
	h.graphicsLevel = &profile.GraphicsLevel
	h.plots.renderQuality = &profile.Render
	return profile.SetGraphicsLevel(level)
}
