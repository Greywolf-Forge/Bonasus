//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (h *services) bareMapMode() bool {
	if !h.plots.live && h.mapProfile != nil {
		return h.mapProfile.Map
	}
	return h.bareMap
}

func (h *services) toggleBareMap() error {
	next := !h.bareMapMode()
	if profile := h.mapProfile; profile != nil {
		if err := displayPublication(profile.SetDisplayFlag(&profile.Map, next)); err != nil {
			return err
		}
	}
	h.bareMap = next
	h.setDirty(1, true)
	h.setDirty(20, true)
	h.setDirty(21, true)
	return nil
}

func (h *services) mapDisplay() presentation.MapDisplay {

	bare := h.bareMapMode()
	return presentation.MapDisplay{BareMap: bare, HideUnitFigures: bare || h.cityScreen || !h.render.mask.Shows(presentation.RenderUnitFigures)}
}

func MapDisplay(p gamecore.Provider) (presentation.MapDisplay, error) {
	if err := Check(p); err != nil {
		return presentation.MapDisplay{}, err
	}
	return activeClient.Load().host.mapDisplay(), nil
}
