//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (w *Window) invalidateSourceStencil() error {
	actual, err := w.RendererIdentity()
	if err != nil || actual.Backend != RendererForwardPlus {
		return err
	}
	_, err = w.sourceStencilState(sourceStencilInvalidate, 0, 0)
	return err
}

func (c currentDrawContext) routeSourceStencil(pass *currentUnitDrawPass, raster *nap.InlineRaster) error {
	if raster.Stencil == nil || !raster.Stencil.Enabled {
		return nil
	}
	if pass.sourceCapture == nil || c.displayProfile != sourceDisplayMIXTypedADD || c.target.owner != c.window || !c.target.domain {
		return &nap.UnsupportedCurrent{Operation: "stencil requires ordered native source capture on a Forward+ target"}
	}
	if pass.sourceStencil != ([11]uint32{}) {
		return errors.New("unconsumed stencil property before next source occurrence")
	}
	state, err := c.window.sourceStencilState(sourceStencilObserve, 0, 0)
	if err != nil {
		return err
	}
	words, err := sourceStencilWords(*raster.Stencil, state)
	if err != nil {
		return err
	}
	pass.sourceStencil = words
	raster.Stencil = &nap.NIFStencilPropertyRaw{DrawMode: words[8]}
	return nil
}

func sourceStencilWords(s nap.NIFStencilPropertyRaw, state [3]uint32) ([11]uint32, error) {
	if !s.Enabled || s.TestFunction > 7 || s.FailAction > 5 || s.ZFailAction > 5 || s.PassAction > 5 || s.DrawMode > 3 {
		return [11]uint32{}, &nap.UnsupportedCurrent{Operation: "invalid enabled source stencil property"}
	}
	if state[0] != 3 || state[2] != 0 {
		return [11]uint32{}, &nap.UnsupportedCurrent{Operation: "enabled stencil requires observed RS59 and single-sided RS185"}
	}
	return [11]uint32{1 | state[0]<<1, 1, s.TestFunction, s.StencilRef, s.StencilMask, s.FailAction, s.ZFailAction, s.PassAction, s.DrawMode, state[1], state[2]}, nil
}
