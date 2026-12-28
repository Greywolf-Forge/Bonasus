//go:build bts319 && libgodot && linux && amd64 && cgo

package main

import (
	"context"
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gametext"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/script"
	"bonasusx5/internal/window"
)

func startGameRenderer(geometry *window.GeometryResidency) error {
	return geometry.SetRendererClearColor([4]float32{0, 0, 0, 1})
}

func (a *menuApplication) prepareGraphics(w *window.Window) (presentation.SourceDeviceCapabilities, error) {
	if a == nil || w == nil || a.geometry != nil || a.detachTextureRelease != nil || a.detachPrivateImages != nil {
		return presentation.SourceDeviceCapabilities{}, errors.New("application graphics already bound or missing its owner")
	}
	if err := w.SetImageSource(a.catalog); err != nil {
		return presentation.SourceDeviceCapabilities{}, err
	}
	observed, err := w.ObserveSourceDeviceCapabilities()
	if err != nil {
		return observed, err
	}
	geometry, err := w.SharedGeometryResidency()
	if err != nil {
		return observed, err
	}
	if err := startGameRenderer(geometry); err != nil {
		return observed, err
	}
	detachTexture, err := a.link.bindSourceTextureTransport(geometry)
	if err != nil {
		return observed, err
	}

	a.geometry, a.detachTextureRelease = geometry, detachTexture
	detachImages, err := geometry.BindPrivateSceneImageTransport(a.link)
	if err != nil {

		detachTexture()
		a.geometry, a.detachTextureRelease = nil, nil
		return observed, err
	}

	a.detachPrivateImages = detachImages
	return observed, nil
}

func (a *menuApplication) bindGraphics(w *window.Window) error {
	if a == nil || w == nil || a.geometry == nil || a.detachTextureRelease == nil || a.detachPrivateImages == nil || a.graphicsWaited {
		return errors.New("application graphics already awaited or missing its owner")
	}
	geometry, err := w.SharedGeometryResidency()
	if err != nil {
		return err
	}
	if geometry != a.geometry {
		return errors.New("application graphics wait changed its Window pool")
	}
	a.graphicsWaited = true
	_, err = menuWorkWithGeometry(w, w.Step, a.link.textWidths, a.link.geometry, func(request geometryRequest, stopping bool) {
		if stopping {
			a.link.answerGeometryDuringStop(request, a.geometry)
		} else {
			request.answer(a.geometry)
		}
	}, func(context.Context) (struct{}, error) {
		err := a.call(func(_ *script.Runtime, _ gamecore.Provider, _ *gametext.Catalog) error {
			if a.detachGeometry == nil {
				return errors.New("application bootstrap returned without its graphics binding")
			}
			return nil
		})
		return struct{}{}, err
	})
	return err
}
