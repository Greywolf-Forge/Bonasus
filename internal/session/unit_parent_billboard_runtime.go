//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (runtime *unitBodyRuntime) updateParentBillboard(call unitSubCall) error {
	h, p := runtime.host, call.queries.provider
	main := func() (presentation.WorldFrame, error) {
		if !h.unitFrame.initialized || h.unitFrame.activeFrame == nil {
			return presentation.WorldFrame{}, errors.New("Parent billboard lost the queued applied Engine+8")
		}
		return h.unitFrame.activeFrame.Camera, nil
	}
	current := func(name string) (float64, error) {
		reader, ok := any(h).(interface {
			currentDetailValue(gamecore.Provider, string) (float64, error)
		})
		if !ok {
			return 0, &nap.UnsupportedCurrent{Operation: "Parent billboard reached absent shared DetailManager Current receiver"}
		}
		return reader.currentDetailValue(p, name)
	}
	return updateUnitParentBillboard(runtime.tree, runtime.parentRoot, func() *nap.CurrentHealthModel { return runtime.healthModel }, unitParentBillboardCalls{
		current: current, mode: h.parentHealthDetailMode,
		cameraWords: func() (presentation.WorldCameraCurrent, error) {
			frame, err := main()
			return frame.Current, err
		},
		maximumYaw: func() (float32, error) { return detailFloat(p, "CAMERA_MAX_YAW") },
		minimumYaw: func() (float32, error) { return detailFloat(p, "CAMERA_MIN_YAW") },
		eye: func() ([3]float32, error) {
			frame, err := main()
			return [3]float32{float32(frame.Eye[0]), float32(frame.Eye[1]), float32(frame.Eye[2])}, err
		},
		at: func(name string, input float32) (float64, error) {
			reader, ok := any(h).(interface {
				currentDetailAt(gamecore.Provider, string, float32) (float64, error)
			})
			if !ok {
				return 0, &nap.UnsupportedCurrent{Operation: "Parent billboard reached absent shared DetailManager direct At receiver"}
			}
			return reader.currentDetailAt(p, name, input)
		},
		divisor: func(position [3]float32) (float64, error) {
			if call.drawCameras == nil {
				return 0, &nap.UnsupportedCurrent{Operation: "unit billboard has no camera range"}
			}

			frame, err := main()
			if err != nil {
				return 0, err
			}
			return presentation.HealthBillboardDivisor(position, call.drawCameras, frame.Width)
		},
	})
}
