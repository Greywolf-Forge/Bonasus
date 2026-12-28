//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "window.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (p *GeometryResidency) currentSkinDrawScope() error {
	if err := p.check(); err != nil {
		return err
	}
	w := p.w
	if w.drawFailure != nil {
		return w.drawFailure
	}
	if scope := w.privateSceneScope; scope != nil {
		return p.checkPrivateSceneDrawScope(scope)
	}
	if !w.drawRunning {
		return errors.New("Skin palette requires the reached renderer pre-draw consumer")
	}
	if err := w.checkSynchronousRenderer(); err != nil {
		return err
	}

	if w.drawFrame.Begun != w.drawFrame.Completed+1 {
		return errors.New("Skin palette lost synchronous renderer completion order")
	}
	return nil
}

func (p *GeometryResidency) SkinPaletteEpoch() (uint32, error) {
	if err := p.currentSkinDrawScope(); err != nil {
		return 0, err
	}
	if p.w.privateSceneScope == nil {
		if err := p.w.observeSourceSceneCompletion(p.w.drawFrame); err != nil {
			return 0, err
		}
	}
	return p.w.sourceSceneCompletion.epoch, nil
}

func (p *GeometryResidency) SetSkinPaletteScaleRequired(value bool) error {
	if err := p.currentSkinDrawScope(); err != nil {
		return err
	}
	p.w.skinPaletteScaleRequired = value
	return nil
}

func (w *Window) checkSynchronousRenderer() error {
	if w.rendererSynchronous == nil {
		var same C.int
		var failure C.x5_win_error
		if C.x5_window_on_render_thread_v1(w.native, &same, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		observed := same != 0
		w.rendererSynchronous = &observed
	}
	if !*w.rendererSynchronous {
		return &nap.UnsupportedCurrent{Operation: "Skin palette completion requires qualified synchronous renderer submission"}
	}
	return nil
}
