//go:build bts319 && linux && amd64 && cgo

package session

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
	"errors"
)

func (h *services) battleZoomView(p gamecore.Provider, point [3]float32) (*presentation.BattleZoom, error) {
	if h.landscape == nil {
		return nil, errors.New("combat lens requires a mapped landscape")
	}
	z, err := h.landscape.HeightAt(point, true)
	if err != nil {
		return nil, err
	}
	v := presentation.BattleZoom{TargetHeight: z + 30}
	if v.Distance, err = detailFloat(p, "CAMERA_BATTLE_ZOOM_IN_DISTANCE"); err != nil {
		return nil, err
	}
	if v.MinimumDistance, err = detailFloat(p, "CAMERA_MIN_DISTANCE"); err != nil {
		return nil, err
	}
	if override := h.catalog.CameraFieldOfView(); override > 0 {
		v.FieldOfView = float32(override)
	} else if v.FieldOfView, err = detailFloat(p, "FIELD_OF_VIEW"); err != nil {
		return nil, err
	}
	fader, err := h.detailFader(p, "DF_GLOBE_TERRAIN")
	if err != nil {
		return nil, err
	}
	keys, err := fader.keysNow()
	if err != nil {
		return nil, err
	}
	v.GlobeFirstKey = keys[0].At
	if !v.Valid() {
		return nil, errors.New("invalid active combat lens settings")
	}
	return &v, nil
}
