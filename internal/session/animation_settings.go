//go:build bts319 && linux && amd64 && cgo

package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/terrain"
)

func (h *services) initAnimationDefaults(p gamecore.Provider) error {
	value, err := getDefineInt(p, "DEFAULT_ANIM_PAGE_MAX")
	if err != nil {
		return err
	}
	h.defaultAnimationPageMax, h.animationDefaultsKnown = value, true
	return nil
}

func (r *entityRegistry) initializeAnimationTextReceiver() {
	if r.unitTextDisabled == nil {
		disabled := false
		r.unitTextDisabled = &disabled
	}
}

func (h *services) plotHostState(sun, unitLight, mechLight *nap.CurrentLightCapture) *terrain.PlotHostState {
	state := &terrain.PlotHostState{AnimationDisabled: h.plotAnimationDisabled, Sun: sun, UnitLight: unitLight, MechLight: mechLight}
	if h.entities.unitTextDisabled != nil {
		state.TextReceiverReady = true
		state.TextCallbacksDisabled = *h.entities.unitTextDisabled
	}
	return state
}

func (h *services) plotAnimationServices(body *terrain.PlotBody) terrain.PlotAnimationServices {
	return terrain.PlotAnimationServices{
		InitializeCallbacks: func() error {
			if body == nil || body.Host == nil {
				return errors.New("Plot callback singleton lacks its current host publication")
			}
			h.entities.initializeAnimationTextReceiver()
			body.Host.TextReceiverReady = true
			body.Host.TextCallbacksDisabled = *h.entities.unitTextDisabled
			return nil
		},
		PageMax: func() (int32, error) {
			if !h.animationDefaultsKnown {
				return 0, errors.New("Plot wrapper default was not initialized by WORLD graphics")
			}
			return h.defaultAnimationPageMax, nil
		},
	}
}
