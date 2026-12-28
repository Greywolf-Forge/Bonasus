//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func BindMainCameraPixels(p gamecore.Provider, read func() (int32, int32, error)) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if read == nil || h.mainCameraPixels != nil {
		return errors.New("Main pixels require one actual application client binding")
	}
	h.mainCameraPixels = read
	return nil
}

func (h *services) readMainCameraPixels(p gamecore.Provider) (int32, int32, error) {
	if err := h.checkDetailOwner(p); err != nil {
		return 0, 0, err
	}
	if h.mainCameraPixels == nil {
		return 0, 0, &nap.UnsupportedCurrent{Operation: "camera startup requires the viewport dimensions"}
	}
	return h.mainCameraPixels()
}

func (h *services) mainCameraConfiguration(key, description string) (int32, error) {
	if h.applicationINI == nil {
		return 0, &nap.UnsupportedCurrent{Operation: "selected application settings are unavailable"}
	}
	value := int32(0)
	_, err := h.applicationINI.QueryInt("CONFIG", key, &value, description, "0")
	return value, err
}

func (h *services) mainCameraStartupCalls(p gamecore.Provider) presentation.MainCameraStartupCalls {
	scalar := func(kind mainCameraScalar) func() (float32, error) {
		return func() (float32, error) { return readMainCameraScalar(p, kind) }
	}
	return presentation.MainCameraStartupCalls{
		Configuration: func() error { _, err := h.mainCameraConfiguration("AllowFlying", "Allow Camera Flying"); return err },
		Maximum:       &h.unitFrame.detailManager.cameraMaximum,
		StartDistance: scalar(mainCameraStartDistance), Minimum: scalar(mainCameraMinimumDistance),
		MaximumTurn: scalar(mainCameraMaximumTurn), SpecialPitch: scalar(mainCameraSpecialPitch),
		UpperPitch: scalar(mainCameraUpperPitch), LowerPitch: scalar(mainCameraLowerPitch),
		MaximumYaw: scalar(mainCameraMaximumYaw), MinimumYaw: scalar(mainCameraMinimumYaw),
		FieldOfView: scalar(mainCameraFieldOfView),
		FieldOfViewOverride: func() (int32, error) {
			return h.mainCameraConfiguration("FIELD_OF_VIEW", "A non-zero value overrides the FIELD_OF_VIEW parameter from GlobalDefines.xml")
		},
		Pixels: func() (int32, int32, error) { return h.readMainCameraPixels(p) },
		GlobeFirst: func() (float32, error) {
			f, err := h.detailFader(p, "DF_GLOBE_TERRAIN")
			if err != nil {
				return 0, err
			}
			keys, err := f.keysNow()
			if err != nil {
				return 0, err
			}
			return keys[0].At, nil
		},
		Correction: func() ([9]float32, error) {
			if err := h.checkDetailOwner(p); err != nil {
				return [9]float32{}, err
			}
			return privateSceneInitialOrbit, nil
		},
	}
}

func (h *services) startMainCamera(p gamecore.Provider) (err error) {
	if err = h.checkDetailOwner(p); err != nil {
		return err
	}
	if h.mainCameraFailure != nil {
		return h.mainCameraFailure
	}
	if h.mainCamera != nil || h.mainCameraPending != nil {
		return errors.New("Main construction already reached in this WORLD lifetime")
	}
	if !h.render.live || h.render.spatial == nil || h.graphicsAssets == nil || h.landscape != nil {
		return errors.New("Main birth requires reached spatial/application graphics and not-yet-published Land")
	}
	defer func() {
		if err != nil && h.mainCameraFailure == nil {
			h.mainCameraFailure = err
		}
	}()

	h.mainCameraTree, err = h.graphicsAssets.NewPlotTree()
	if err != nil {
		return err
	}
	control := new(presentation.OrdinaryZoom)
	h.mainCameraPending = control
	calls := mainCameraRegistryCalls(h.unitFrame.detailManager, mainCameraReloadPorts{
		enabled: func() (bool, error) {
			if err := h.checkDetailOwner(p); err != nil {
				return false, err
			}
			return h.landscape != nil, nil
		},
		reload: func(control *presentation.OrdinaryZoom) error {
			return h.reloadMainCameraMaximum(p, control)
		},
	})
	if err = control.ConstructMainCamera(h.mainCameraTree, calls); err != nil {

		if control.MainCameraFailure() == nil {
			h.mainCameraPending = nil
		}
		return err
	}
	h.mainCamera = control
	h.mainCameraPending = nil
	return control.InitializeMainCamera(h.mainCameraStartupCalls(p))
}

func (h *services) retireMainCamera() error {
	control := h.mainCamera
	if control == nil {
		control = h.mainCameraPending
	}
	if control == nil {
		return nil
	}
	if err := control.RetireMainCamera(); err != nil {
		return err
	}
	if h.mainCameraFailure == nil {
		h.mainCameraFailure = control.MainCameraFailure()
	}
	h.mainCamera, h.mainCameraPending = nil, nil
	return nil
}

func (h *services) reloadMainCameraMaximum(p gamecore.Provider, control *presentation.OrdinaryZoom) error {
	if err := h.checkDetailOwner(p); err != nil {
		return err
	}
	if control == nil || h.mainCamera != control {
		return errors.New("active camera was lost during reload")
	}
	if err := control.MainCameraControlReady(); err != nil {
		return err
	}
	force, err := getDefineInt(p, "CAMERA_FORCE_TO_SMALLEST_MAX_DISTANCE")
	if err != nil {
		return err
	}
	if err := Check(p); err != nil {
		return err
	}
	if force == 0 {
		return control.FitMainCameraMaximum(presentation.MainCameraFitCalls{
			MaximumFader: func() (float32, error) {
				f, err := h.detailFader(p, "CAMERA_MAX_DISTANCE_FADER")
				if err != nil {
					return 0, err
				}
				keys, err := f.keysNow()
				if err != nil {
					return 0, err
				}
				return keys[0].Value, nil
			},
			ViewConfiguration: func(stars *uint8) (uint8, error) {
				return h.currentGlobeViewConfiguration(p, stars)
			},
			FirstCapBaselineRadius: func() (float32, error) {
				if err := h.checkDetailOwner(p); err != nil {
					return 0, err
				}

				globe, err := h.currentGlobeRenderer()
				if err != nil {
					return 0, err
				}
				if globe == nil {
					return 0, &nap.UnsupportedCurrent{Operation: "active globe is missing"}
				}
				return globe.FirstCapBaselineRadius()
			},
			Contour: func() ([4]float32, error) {
				if err := h.checkDetailOwner(p); err != nil {
					return [4]float32{}, err
				}
				source, ok := h.landscape.(interface {
					CameraFitContour() ([4]float32, error)
				})
				if !ok {
					return [4]float32{}, &nap.UnsupportedCurrent{Operation: "camera fit requires terrain"}
				}
				return source.CameraFitContour()
			},
			SmallestMaximum: func() (float32, error) {
				return detailFloat(p, "CAMERA_SMALLEST_MAX_DISTANCE")
			},
			CommitMaximum: func(value float32) error {
				return h.unitFrame.detailManager.storeCameraMaximumAndRefresh(value)
			},
		})
	}
	maximum, err := detailFloat(p, "CAMERA_SMALLEST_MAX_DISTANCE")
	if err != nil {
		return err
	}
	if err := h.unitFrame.detailManager.storeCameraMaximumAndRefresh(maximum); err != nil {
		return err
	}
	return control.ForcedCameraMaximumApplied()
}
