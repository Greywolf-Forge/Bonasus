//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (h *services) currentDetailMode() (uint32, error) {
	manager, err := h.borrowCurrentDetailManager()
	if err != nil {
		return 0, err
	}
	return manager.mode, nil
}

func (h *services) borrowCurrentDetailManager() (*detailManager, error) {
	if h == nil || !h.unitFrame.initialized {
		return nil, errors.New("Detail mode read before application construction")
	}
	manager := h.unitFrame.detailManager
	if manager == nil || manager.retired {
		return nil, errors.New("DetailManager has no live constructor owner")
	}
	return manager, nil
}

func (h *services) loadDetailSource(name string) (presentation.DetailFaderSource, error) {
	sources, err := presentation.ReadDetailFaders(h.catalog, h.codePage, []string{name})
	if err != nil {
		return presentation.DetailFaderSource{}, err
	}
	return sources[name], nil
}

func (h *services) detailFader(p gamecore.Provider, name string) (*sourceDetailFader, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return nil, err
	}
	return h.unitFrame.detailManager.lookup(name, h.loadDetailSource)
}

func (h *services) detailCurves(p gamecore.Provider, names []string) (map[string]presentation.DetailCurve, error) {
	result := make(map[string]presentation.DetailCurve, len(names))
	for _, name := range names {
		fader, err := h.detailFader(p, name)
		if err != nil {
			return nil, err
		}
		keys, err := fader.keysNow()
		if err != nil {
			return nil, err
		}
		result[name] = keys
	}
	return result, nil
}

func (h *services) currentDetailAt(p gamecore.Provider, name string, at float32) (float64, error) {
	f, err := h.detailFader(p, name)
	if err != nil {
		return 0, err
	}
	return f.At(at)
}

func (h *services) checkDetailOwner(p gamecore.Provider) error {
	if err := Check(p); err != nil {
		return err
	}
	if h == nil || activeClient.Load().host != h || !h.unitFrame.initialized {
		return errors.New("DetailManager read from a foreign application owner")
	}
	_, err := h.unitFrame.detailManager.currentMode()
	return err
}

func (h *services) currentDetailValue(p gamecore.Provider, name string) (float64, error) {
	return h.detailValueForCamera(p, name, func() (presentation.WorldFrame, error) {
		if h.unitFrame.activeFrame == nil {
			return presentation.WorldFrame{}, &nap.UnsupportedCurrent{Operation: "detail update requires the queued camera"}
		}
		return h.unitFrame.activeFrame.Camera, nil
	})
}

func (h *services) detailValueForCamera(p gamecore.Provider, name string, camera func() (presentation.WorldFrame, error)) (float64, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return 0, err
	}
	return h.unitFrame.detailManager.currentValue(name, detailCurrentPorts{
		ordinaryDistance: func() (float32, error) {
			frame, err := camera()
			if err != nil {
				return 0, err
			}
			return frame.UnitScaleDistance()
		},
		globeDistance: func() (float32, error) {
			frame, err := camera()
			if err != nil {
				return 0, err
			}
			return h.unitFrame.detailManager.globeCameraDistance(frame, func() (float32, error) {
				return detailFloat(p, "CAMERA_MIN_DISTANCE")
			})
		},
		curve: h.loadDetailSource,
	})
}

func (h *services) updateCurrentDetail(p gamecore.Provider, frame presentation.WorldFrame) error {
	if err := h.checkDetailOwner(p); err != nil {
		return err
	}
	if !h.render.live {
		return errors.New("Detail update has no live graphics owner")
	}
	camera := func() (presentation.WorldFrame, error) { return frame, nil }
	m := h.unitFrame.detailManager
	if h.mainCamera != nil {
		if !frame.PhysicalMain {
			return errors.New("Detail update received a reconstructed camera for physical Main")
		}

	} else {
		if frame.PhysicalMain {
			return errors.New("Detail update lost the physical Main named by its frame")
		}
		if err := m.refreshCameraMaximum(frame.MaximumDistance); err != nil {
			return err
		}
	}
	return m.updateMode(detailModePorts{
		camera:       camera,
		globeEnabled: func() (bool, error) { return h.unitFrame.globeEnabled, nil },
		globeRenderer: func() (bool, error) {
			current, err := h.currentGlobeRenderer()
			return current != nil, err
		},
		curve: h.loadDetailSource,
		disableCloseZoom: func() (bool, error) {
			value, err := getDefineInt(p, "DISABLE_CLOSE_ZOOM_MODE")
			return value != 0, err
		},
		dirty: func(bit int32) error {
			if err := h.checkDetailOwner(p); err != nil {
				return err
			}
			h.setDirty(bit, true)
			return nil
		},
		layers: func(old, next uint32) error { return h.updateGlobeLayerMode(p, old, next) },
		scale: func() error {
			return m.updateScales(detailScalePorts{
				current:    func(name string) (float64, error) { return h.detailValueForCamera(p, name, camera) },
				singleUnit: func() (bool, error) { return ClientOption(p, true, 0) },
				extraScale: func() (float32, error) { return detailFloat(p, "SINGLE_UNIT_GFX_EXTRA_SCALE") },
			})
		},
	})
}
