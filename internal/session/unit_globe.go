//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "unit_globe.h"
*/
import "C"

import (
	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/platform"
	"bonasusx5/internal/presentation"
	"errors"
)

type globeConstruction struct {
	object     *nap.CurrentGlobe
	registered bool
	failure    error
}

func (h *services) currentGlobeRenderer() (*nap.CurrentGlobe, error) {
	if h == nil || !h.unitFrame.initialized {
		return nil, errors.New("Globe pointer read before Engine constructor")
	}

	return h.globeRenderer, nil
}

func (h *services) initCurrentGlobe(p gamecore.Provider) (err error) {
	if err = h.checkDetailOwner(p); err != nil {
		return err
	}
	if err = h.globeLayers.textureBoundary("Globe construction"); err != nil {
		return err
	}
	if h.globeRenderer != nil || h.globePending != nil {
		var cause error
		if h.globePending != nil {
			cause = h.globePending.failure
		}
		return errors.Join(errors.New("Globe construction already attempted in this graphics lifetime"), cause)
	}
	pending := &globeConstruction{}
	h.globePending = pending
	defer func() { pending.failure = err }()
	pending.object, err = nap.NewCurrentGlobe(h.graphicsAssets, nap.ProcessEffects(), nap.ProcessGlobeFields())
	if err != nil {
		return err
	}

	if err = h.unitFrame.detailManager.appendReloadPair(detailGlobeReload, 0, func() error {
		if e := h.globeLayers.textureBoundary("Globe reload"); e != nil {
			return e
		}
		current, e := h.currentGlobeRenderer()
		if e != nil {
			return e
		}
		if current == nil {
			return errors.New("unit globe is null")
		}
		return current.Reload()
	}); err != nil {
		return err
	}
	pending.registered = true
	if err = pending.object.Initialize(h.currentGlobeInputs(p)); err != nil {
		return err
	}
	h.globeRenderer = pending.object
	h.globePending = nil
	return nil
}

func (h *services) currentGlobeInputs(p gamecore.Provider) nap.CurrentGlobeInputs {
	return nap.CurrentGlobeInputs{
		DetailFirstKey: func(name string) (float32, error) {
			f, err := h.detailFader(p, name)
			if err != nil {
				return 0, err
			}
			keys, err := f.keysNow()
			if err != nil {
				return 0, err
			}
			return keys[0].Value, nil
		},
		Landscape: func() (nap.GlobeLandscapeSource, error) {
			source, ok := h.landscape.(interface {
				GlobeSource() (nap.GlobeLandscapeSource, error)
			})
			if !ok {
				return nap.GlobeLandscapeSource{}, &nap.UnsupportedCurrent{Operation: "Globe needs its existing retained full Landscape raster"}
			}
			return source.GlobeSource()
		},
		Quality: func() (int32, error) {
			if err := h.checkDetailOwner(p); err != nil {
				return 0, err
			}
			if h.mapProfile == nil {
				return 0, &nap.UnsupportedCurrent{Operation: "Globe quality has no active physical user profile"}
			}
			return int32(h.mapProfile.Globe), nil
		},
		Current:   h.currentGlobeRenderer,
		PlotSize:  func() (float32, error) { return h.currentGlobePlotSize(p) },
		WrapX:     func() (bool, error) { return h.currentMapWrap(p, 0) },
		WrapY:     func() (bool, error) { return h.currentMapWrap(p, 1) },
		MapWidth:  func() (int32, error) { return h.currentGlobeMapDimension(p, 0) },
		MapHeight: func() (int32, error) { return h.currentGlobeMapDimension(p, 1) },
		MiscPath:  func(name string) (string, error) { return MiscPath(p, name) },
		FileTexture: func(filename string) (nap.CurrentSourceTextureReference, error) {

			receiver, ok := any(h.graphicsAssets).(interface {
				AcquireFileSourceTexture(string, *nap.SourceTexturePreferences, uint32) (nap.CurrentSourceTextureReference, error)
			})
			if !ok {
				return nap.CurrentSourceTextureReference{}, &nap.UnsupportedCurrent{Operation: "unit texture loader is unavailable"}
			}
			return receiver.AcquireFileSourceTexture(filename, nil, 0)
		},
		FogTexture: func() (nap.CurrentSourceTextureReference, error) {
			receiver, ok := any(h).(interface {
				currentFogSourceTexture() (nap.CurrentSourceTextureReference, error)
			})
			if !ok {
				return nap.CurrentSourceTextureReference{}, &nap.UnsupportedCurrent{Operation: "Globe needs the existing WORLD Fog owner borrow"}
			}
			return receiver.currentFogSourceTexture()
		},
		TextureDimension: fogEffectTextureDimension,
		RendererPrepare:  func() error { return h.graphicsAssets.SetRendererWord3E4(0) },
		Dirty: func(bit int32, value bool) error {
			if err := h.checkDetailOwner(p); err != nil {
				return err
			}
			h.setDirty(bit, value)
			return nil
		},
	}
}

func (h *services) currentGlobeMapDimension(p gamecore.Provider, axis int) (int32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h {
		return 0, errors.New("Globe map read has a foreign Engine owner")
	}
	var value C.int32_t
	var failure C.x5_failure
	if C.x5_globe_map_dimension_v1(p.Handle, p.Base, C.int32_t(axis), &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return int32(value), Check(p)
}

func (h *services) retireCurrentGlobe(p gamecore.Provider) error {

	owner := activeClient.Load()
	if h == nil || owner == nil || owner.host != h || owner.provider != p ||
		h.tid != platform.ThreadID() || !h.unitFrame.initialized {
		return errors.New("Globe retirement is outside its application owner")
	}
	if _, err := h.unitFrame.detailManager.currentMode(); err != nil {
		return err
	}
	if err := h.globeLayers.textureBoundary("Globe retirement"); err != nil {
		return err
	}
	object, registered := h.globeRenderer, h.globeRenderer != nil
	if object == nil && h.globePending != nil {
		object = h.globePending.object
		registered = h.globePending.registered
	}
	if object == nil {
		h.globePending = nil
		return nil
	}
	err := object.Retire(func() error {
		if !registered {
			return nil
		}
		return h.unitFrame.detailManager.removeReloadPair(detailGlobeReload, 0)
	})
	if err != nil {
		return err
	}
	h.globeRenderer, h.globePending = nil, nil
	return nil
}

func (h *services) currentGlobePlotSize(p gamecore.Provider) (float32, error) {
	owner, err := postMenuOwner(p)
	if err != nil {
		return 0, err
	}
	if owner != h {
		return 0, errors.New("Globe plot-size read has a foreign Engine owner")
	}
	var value C.float
	var failure C.x5_failure
	if C.x5_globe_plot_size_v1(p.Handle, p.Base, &value, &failure) == 0 {
		return 0, errors.New(C.GoString(&failure.text[0]))
	}
	return float32(value), Check(p)
}

func (h *services) publishGlobeLayers(p gamecore.Provider, pub *presentation.UnitFramePublication) error {
	terrain, err := h.currentDetailValue(p, "DF_GLOBE_TERRAIN")
	if err != nil {
		return err
	}
	sky, err := h.currentDetailValue(p, "DF_SKY")
	if err != nil {
		return err
	}
	enabled, err := getDefineInt(p, "RENDER_GLOBEVIEW_CLOUDS")
	if err != nil {
		return err
	}
	if enabled == 0 {
		sky = 0
	}
	if sky == 0 && terrain == 0 {
		return nil
	}
	globe, err := h.currentGlobeRenderer()
	if err != nil {
		return err
	}
	var stars uint8
	round, err := h.currentGlobeViewConfiguration(p, &stars)
	if err != nil {
		return err
	}
	var morph float64
	if round != 0 {
		if morph, err = h.currentDetailValue(p, "DF_GLOBE_MORPH"); err != nil {
			return err
		}
	}
	if h.mainCamera == nil {
		return errors.New("globe draw lost the current Main camera")
	}
	surface, err := globe.ObserveSurface(morph, stars != 0, h.mainCamera.MainCameraFlying())
	if err != nil {
		return err
	}
	pub.Clouds, err = globe.ObserveClouds(presentation.ProcessPresentationSeconds(), float32(sky), float32(terrain))
	if err != nil {
		return err
	}
	pub.Clouds.Surface = surface
	if surface == nil || surface.Curvature == 0 {
		return nil
	}
	light, e := h.currentSunCapture(p)
	if e != nil {
		return e
	}
	ambient, e := h.currentDetailValue(p, "GLOBE_MATERIAL_AMBIENT_DAMPING")
	if e != nil {
		return e
	}
	diffuse, e := h.currentDetailValue(p, "GLOBE_MATERIAL_DIFFUSE_DAMPING")
	if e != nil {
		return e
	}
	pub.Clouds.Light, e = globe.SurfaceLight(light, float32(ambient), float32(diffuse))
	return e
}
