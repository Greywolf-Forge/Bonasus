//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type OrdinaryLightingState struct {
	Observed               bool
	ColorVertex            bool
	LocalViewer            bool
	SpecularMaterialSource uint32

	DeviceFogObserved bool
	DeviceFogEnabled  bool
}

func (w *Window) SetOrdinaryLightingState(state OrdinaryLightingState) error {
	if err := w.check(); err != nil {
		return err
	}
	s := scene{w: w}
	return w.setOrdinaryLightingState(state, func(part *spatialPart, name string, value bool) error {
		part.currentParameter(&s, name, value)
		return s.err
	})
}

func (w *Window) setOrdinaryLightingState(state OrdinaryLightingState, write func(*spatialPart, string, bool) error) error {
	var validation error
	if state.Observed && state.SpecularMaterialSource > 2 {
		validation = errors.New("ordinary specular material source is outside D3DMATERIALCOLORSOURCE")
	}
	if validation == nil && state.Observed && state == w.textures.ordinary {
		return nil
	}
	if owner := w.currentLightOwnerOrNil(); owner != nil && (!state.Observed || validation != nil) {
		owner.bodyTail = bodyMaterialTail{}
	}
	w.textures.ordinary = OrdinaryLightingState{}
	disabled := w.visitCurrentLightParts(func(part *spatialPart) error {
		current := part.currentLight
		if !current.specularProgram || part.currentProgram != nil {
			return nil
		}
		current.initialized = false
		if err := write(part, "current_specular_enabled", false); err != nil {
			return err
		}
		current.specularEnabled = false
		return nil
	})
	if err := errors.Join(validation, disabled); err != nil {
		return err
	}
	w.textures.ordinary = state
	return nil
}
