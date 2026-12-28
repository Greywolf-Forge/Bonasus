//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (w *Window) OrdinaryLightingState() OrdinaryLightingState {
	if err := w.check(); err != nil {
		return OrdinaryLightingState{}
	}
	return w.textures.ordinary
}

func (w *Window) InvalidateOrdinaryLighting() error {
	if err := w.check(); err != nil {
		return err
	}
	s := scene{w: w}
	stencilErr := w.invalidateSourceStencil()
	return errors.Join(stencilErr, w.invalidateOrdinaryLightingWith(func(part *spatialPart, name string, value bool) error {
		part.currentParameter(&s, name, value)
		return s.err
	}))
}

func (w *Window) invalidateOrdinaryLightingWith(write func(*spatialPart, string, bool) error) error {
	w.invalidateCurrentLightHistory(errors.New("ordinary graphics invalidation has an untracked CURRENT light-state writer"))
	w.textures.invalidateCurrentSamplerSRGB()
	return w.setOrdinaryLightingState(OrdinaryLightingState{}, write)
}

func (w *Window) invalidateOrdinaryLightingOnly() error {
	return w.SetOrdinaryLightingState(OrdinaryLightingState{})
}

func (w *Window) writeCurrentFogPropertyOff(shape *nap.RestShape) error {
	if err := w.check(); err != nil {
		return err
	}
	if shape == nil {
		return errors.New("CURRENT Fog property has no draw shape")
	}
	s := scene{w: w}
	return w.writeCurrentFogPropertyOffWith(shape.CurrentFogProperty, func(part *spatialPart, name string, value bool) error {
		part.currentParameter(&s, name, value)
		return s.err
	})
}

func (w *Window) writeCurrentFogPropertyOffWith(read func() (nap.CurrentFogPropertyState, bool, error), write func(*spatialPart, string, bool) error) error {
	fog, present, err := read()
	if err != nil {
		return err
	}
	if !present || fog.FlagsKnown&1 == 0 || fog.Flags&1 != 0 {
		return &nap.UnsupportedCurrent{Operation: "CURRENT inherited NiFogProperty has no observed fog-off branch"}
	}

	if w.textures.ordinary.DeviceFogObserved && !w.textures.ordinary.DeviceFogEnabled {
		return nil
	}
	next := w.textures.ordinary
	next.DeviceFogObserved, next.DeviceFogEnabled = true, false
	return w.setOrdinaryLightingState(next, write)
}

func (w *Window) ResetOrdinaryLighting() error {
	if err := w.invalidateOrdinaryLightingOnly(); err != nil {
		return err
	}

	actual, err := w.RendererIdentity()
	if err != nil {
		return err
	}
	ordered := actual.Backend == RendererForwardPlus
	if ordered {
		if _, err := w.sourceStencilState(sourceStencilInvalidate, 0, 0); err != nil {
			return err
		}
	}
	for _, write := range [...]struct{ state, value uint32 }{
		{28, 0}, {59, 0xffffffff}, {141, 1}, {142, 1}, {146, 2}, {185, 0},
	} {
		if write.state == 59 || write.state == 185 {
			if ordered {
				if _, err := w.sourceStencilState(sourceStencilWrite, write.state, write.value); err != nil {
					return err
				}
			}
			continue
		}
		if err := w.writeOrdinaryLightingRenderState(write.state, write.value); err != nil {
			return err
		}
	}
	state := w.OrdinaryLightingState()
	state.Observed = true
	return w.SetOrdinaryLightingState(state)
}

func (w *Window) writeOrdinaryLightingRenderState(state, value uint32) error {
	if err := w.check(); err != nil {
		return err
	}
	next := w.textures.ordinary
	switch {
	case state == 28 && value <= 1:
		next.DeviceFogObserved = true
		next.DeviceFogEnabled = value != 0
	case state == 141 && value <= 1:
		next.ColorVertex = value != 0
	case state == 142 && value <= 1:
		next.LocalViewer = value != 0
	case state == 146 && value <= 2:
		next.SpecularMaterialSource = value
	default:
		return errors.Join(fmt.Errorf("untracked ordinary lighting render-state write %d=%d", state, value), w.InvalidateOrdinaryLighting())
	}
	return w.SetOrdinaryLightingState(next)
}
