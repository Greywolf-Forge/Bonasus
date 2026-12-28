//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) currentSunCapture(p gamecore.Provider) (*nap.CurrentLightCapture, error) {
	owner, err := preMenuOwner(p)
	if err != nil {
		return nil, err
	}
	if owner != h {
		return nil, errors.New("Sun capture has a foreign session owner")
	}
	manager := h.graphicsLights
	if manager == nil && h.graphicsAssets == nil {
		return nil, nil
	}
	if manager != nil && manager.failure != nil {
		return nil, errors.Join(errors.New("Sun capture follows a failed graphics bootstrap"), manager.failure)
	}
	if manager == nil || h.graphicsAssets == nil || manager.sun.asset == nil || manager.sun.asset.Origin == nil {
		return nil, errors.New("Sun capture has an incomplete graphics bootstrap")
	}
	value, err := manager.sun.asset.Origin.Tree().CaptureCurrentLight(manager.sun.object)
	if err != nil {
		return nil, err
	}
	if !value.Equal(manager.sunCapture) {
		manager.sunCapture = value
	}
	return manager.sunCapture, nil
}

func (h *services) currentUnitLightCapture(p gamecore.Provider) (*nap.CurrentLightCapture, error) {
	unit, _, err := h.currentNamedLightCaptures(p)
	return unit, err
}

func (h *services) currentNamedLightCaptures(p gamecore.Provider) (unit, mech *nap.CurrentLightCapture, err error) {
	owner, err := preMenuOwner(p)
	if err != nil {
		return nil, nil, err
	}
	if owner != h {
		return nil, nil, errors.New("UnitLight capture has a foreign session owner")
	}
	if manager := h.graphicsLights; manager != nil && manager.failure != nil {
		return nil, nil, errors.Join(errors.New("UnitLight capture follows a failed graphics bootstrap"), manager.failure)
	}
	return h.graphicsLights.captureNamed()
}
