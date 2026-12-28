//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

func BindMainCameraMinimap(p gamecore.Provider, borrow func() (gfc.MinimapCameraBorrow, bool), firstCopy func() error) error {
	if err := Check(p); err != nil {
		return err
	}
	h := activeClient.Load().host
	if h.python == nil || borrow == nil || firstCopy == nil ||
		h.mainCameraMinimapBorrow != nil || h.mainCameraMinimapFirstCopy != nil {
		return errors.New("invalid or duplicate Main camera minimap owner")
	}
	h.mainCameraMinimapBorrow, h.mainCameraMinimapFirstCopy = borrow, firstCopy
	return nil
}

func (h *services) selectMainCameraTarget(p gamecore.Provider, point [3]float32, kind int32, readBattleDirection func() ([3]float32, error)) error {
	control := h.mainCamera
	if control == nil {
		return &nap.UnsupportedCurrent{Operation: "camera target update has no active camera"}
	}
	if control.MainCameraFlying() {
		return nil
	}
	startup, err := h.mainCameraInterpolationCalls(p, control)
	if err != nil {
		return err
	}

	if prior := h.camera; prior != nil && prior.Incarnation == h.render.epoch {
		frontier := uint64(0)
		if h.unitFrame.cameraRequestIncarnation == prior.Incarnation {
			frontier = h.unitFrame.cameraRequestFrontier
		}
		if prior.SourceSerial > frontier {
			return &nap.UnsupportedCurrent{Operation: "previous camera target update is still pending"}
		}
	}
	check := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || h.mainCamera != control {
			return errors.New("camera target update lost its SDK session")
		}
		return control.MainCameraControlReady()
	}
	targetFloat := func(key string) (float32, error) {
		if err := check(); err != nil {
			return 0, err
		}
		value, err := detailFloat(p, key)
		if err != nil {
			return value, err
		}
		return value, check()
	}
	calls := presentation.MainCameraTargetCalls{
		Startup: startup,
		CityNoPitch: func() (int32, error) {
			if err := check(); err != nil {
				return 0, err
			}
			value, err := getDefineInt(p, "CAMERA_CITY_NO_PITCH")
			if err != nil {
				return value, err
			}
			return value, check()
		},
		CityDistance: func() (float32, error) {
			return targetFloat("CAMERA_CITY_ZOOM_IN_DISTANCE")
		},
		CityTurn: func() (float32, error) {
			return targetFloat("CAMERA_CITY_TURN")
		},
		ShrineDistance: func() (float32, error) {
			return targetFloat("CAMERA_SHRINE_ZOOM_IN_DISTANCE")
		},
		BattleDistance: func() (float32, error) {
			return targetFloat("CAMERA_BATTLE_ZOOM_IN_DISTANCE")
		},
		BattleDirection: func() ([3]float32, error) {
			if err := check(); err != nil {
				return [3]float32{}, err
			}
			if readBattleDirection == nil {
				return [3]float32{}, &nap.UnsupportedCurrent{Operation: "synchronous battle direction is missing"}
			}
			value, err := readBattleDirection()
			if err != nil {
				return value, err
			}
			return value, check()
		},
		NumDirections: func() (int32, error) {
			if err := check(); err != nil {
				return 0, err
			}
			value, err := cameraNumDirections(p)
			if err != nil {
				return value, err
			}
			return value, check()
		},
		TargetPoint: func(point [3]float32, kind int32) ([3]float32, error) {
			if err := check(); err != nil {
				return point, err
			}
			relief, ok := h.landscape.(*terrain.Relief)
			if !ok {
				return point, &nap.UnsupportedCurrent{Operation: "camera target has no terrain"}
			}
			height, err := relief.HeightAt(point, true)
			if err != nil {
				return point, err
			}

			if kind != presentation.CameraLookCity {
				height = float32(pc24.Add(float64(height), 30))
			}
			if math.IsNaN(float64(height)) || math.IsInf(float64(height), 0) {
				return point, errors.New("camera target elevation must be finite")
			}
			point[2] = height
			return point, check()
		},
		MinimapPoint: func(point [3]float32, readCurrent func() ([3]float32, error)) ([3]float32, error) {
			return h.mainCameraMinimapPoint(p, point, readCurrent, check, nil)
		},
		NearestPoint: func(point [3]float32) ([3]float32, error) {
			if err := check(); err != nil {
				return point, err
			}
			next, err := h.nearestCameraImage(point)
			if err != nil {
				return next, err
			}
			return next, check()
		},
		FirstCopyMinimap: func() error {
			if err := check(); err != nil {
				return err
			}
			if h.mainCameraMinimapFirstCopy == nil {
				return &nap.UnsupportedCurrent{Operation: "minimap cannot be invalidated"}
			}
			if err := h.mainCameraMinimapFirstCopy(); err != nil {
				return err
			}
			return check()
		},
	}
	changed, err := control.SelectMainCameraTarget(point, kind, calls)
	if err != nil {
		return err
	}
	if changed {
		h.cameraLooked = true
	}
	return nil
}

func (h *services) mainCameraMinimapPoint(p gamecore.Provider, point [3]float32, readCurrent func() ([3]float32, error), check func() error, limits *presentation.ScrollLimits) ([3]float32, error) {
	if err := check(); err != nil {
		return point, err
	}
	if h.mainCameraMinimapBorrow == nil {
		return point, &nap.UnsupportedCurrent{Operation: "selected screen has no main camera"}
	}
	borrow, present := h.mainCameraMinimapBorrow()
	if err := check(); err != nil {
		return point, err
	}
	if !present {
		return point, nil
	}
	null, err := borrow.ExternalSourceKnownNull()
	if err != nil {
		return point, err
	}
	if !null {
		return point, &nap.UnsupportedCurrent{Operation: "minimap texture has no update handler"}
	}
	if readCurrent == nil {
		return point, &nap.UnsupportedCurrent{Operation: "minimap camera target is missing"}
	}

	current, err := readCurrent()
	if err != nil {
		return point, err
	}
	if err := check(); err != nil {
		return point, err
	}
	relief, ok := h.landscape.(*terrain.Relief)
	if !ok {
		return point, &nap.UnsupportedCurrent{Operation: "minimap projection has no terrain"}
	}
	next, err := relief.ObserveCameraMinimapPoint(point, current,
		func() ([4]float32, error) {
			if err := check(); err != nil {
				return [4]float32{}, err
			}
			edges, err := borrow.Requested()
			if err != nil {
				return [4]float32{}, err
			}
			return [4]float32{edges.Left, edges.Right, edges.Bottom, edges.Top}, check()
		},
		func(axis int) (bool, error) {
			if err := check(); err != nil {
				return false, err
			}
			wrap, err := h.currentMapWrap(p, axis)
			if err != nil {
				return wrap, err
			}
			return wrap, check()
		},
		limits,
	)
	if err != nil {
		return next, err
	}
	return next, check()
}
