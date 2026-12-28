//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"
	"time"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

type MainCameraNavigationInput struct {
	Incarnation   uint32
	Input         presentation.MapNavigation
	Alt           bool
	Width, Height int32
	Seconds       float32
	Scroll        *MainCameraScrollSamples
}

type MainCameraScrollSamples struct {
	Ordinal, Request uint64
	Steps            []MainCameraScrollSample
	Lens             presentation.CameraZoomCurrent
	Target           [3]float32
	Dwell            bool
}

type MainCameraScrollSample struct {
	Input   presentation.MapNavigation
	Seconds float32
}

const (
	MaxScrollGap  = time.Second / 10
	MaxScrollSpan = 3 * time.Second / 4
)

func (s *MainCameraScrollSamples) matches(in MainCameraNavigationInput, state *unitFrameState) bool {
	if s == nil || in.Alt || len(s.Steps) < 2 || s.Ordinal == 0 || state.incarnation != in.Incarnation ||
		state.ordinal != s.Ordinal || state.cameraRequestFrontier != s.Request ||
		s.Steps[len(s.Steps)-1].Input != in.Input {
		return false
	}
	var elapsed float64
	for _, step := range s.Steps {
		if !(step.Seconds > 0 && step.Seconds <= float32(MaxScrollGap.Seconds())) || !step.Input.PlainScroll(in.Width, in.Height) {
			return false
		}
		elapsed += float64(step.Seconds)
	}
	return float32(elapsed) <= float32(MaxScrollSpan.Seconds())
}

func HandleMainCameraNavigation(p gamecore.Provider, input MainCameraNavigationInput) (bool, error) {
	return ObserveMainCameraNavigation(p, input, nil)
}

func MainCameraNavigationAllowed(p gamecore.Provider) (bool, error) {
	h, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	return h.cameraNavigationAllowed(), nil
}

func (h *services) cameraNavigationAllowed() bool {
	return h.input != nil && !h.navigationBlocked(h.cityScreen, h.hasOpenForm() || h.input.focused.Load()) && h.pointer.flyout.view == nil
}

func ObserveMainCameraNavigation(p gamecore.Provider, input MainCameraNavigationInput, scroll *presentation.MainCameraScroll) (bool, error) {
	if scroll != nil {
		*scroll = presentation.MainCameraScroll{}
	}
	h, err := postMenuOwner(p)
	if err != nil {
		return false, err
	}
	if h.keyProjection != nil || h.input == nil {
		return false, errors.New("camera navigation lacks the ordinary input owner")
	}
	incarnation, err := UnitFrameIncarnation(p)
	if err != nil {
		return false, err
	}
	if input.Incarnation == 0 || incarnation != input.Incarnation {
		return false, nil
	}
	if !h.cameraNavigationAllowed() {
		return false, nil
	}
	if input.Width <= 0 || input.Height <= 0 || input.Seconds < 0 ||
		math.IsNaN(float64(input.Seconds)) || math.IsInf(float64(input.Seconds), 0) {
		return false, errors.New("camera navigation lacks actual dimensions or a finite frame interval")
	}

	if !input.Input.Inside || !(input.Input.X >= 0 && input.Input.X < float64(input.Width) &&
		input.Input.Y >= 0 && input.Input.Y < float64(input.Height)) {
		return false, nil
	}
	control := h.mainCamera
	check := func() error {
		owner, err := postMenuOwner(p)
		if err != nil {
			return err
		}
		if owner != h || control == nil || h.mainCamera != control || h.input == nil {
			return errors.New("camera navigation lost the actual Main/input/SDK owner")
		}
		current, err := UnitFrameIncarnation(p)
		if err != nil {
			return err
		}
		if current != input.Incarnation {
			return errors.New("camera navigation callback changed WORLD incarnation")
		}
		return control.MainCameraControlReady()
	}
	if err = check(); err != nil {
		return false, err
	}
	defer h.input.useEventModifiers(input.Alt, input.Input.Ctrl, input.Input.Shift)()
	zoom, err := h.mainCameraZoomCalls(p, control)
	if err != nil {
		return false, err
	}
	scalar := func(name string) func() (float32, error) {
		return func() (float32, error) {
			if err := check(); err != nil {
				return 0, err
			}
			value, err := detailFloat(p, name)
			if err != nil {
				return value, err
			}
			return value, check()
		}
	}
	var limits presentation.ScrollLimits
	if scroll != nil {
		defer func() {
			if scroll.Sampled || scroll.Lens.Known {
				scroll.Limits = limits
			}
		}()
	}
	calls := presentation.MainCameraNavigationCalls{
		ScrollObservation: scroll,
		Zoom: presentation.MainCameraRelativeZoomCalls{
			Zoom: zoom,
			ShiftDown: func() (bool, error) {
				if err := check(); err != nil {
					return false, err
				}
				return h.input.modifier(modifierShift) != 0, nil
			},
		},
		MaximumScroll: scalar("CAMERA_MAX_SCROLL_SPEED"),
		MinimumScroll: scalar("CAMERA_MIN_SCROLL_SPEED"),
		WindowScrolling: func() (bool, error) {
			if err := check(); err != nil {
				return false, err
			}
			value, err := h.mainCameraConfiguration("MouseScrolling", "Allow Mouse Scrolling in Windowed mode")
			if err != nil {
				return false, err
			}
			return value != 0, check()
		},
		KeyDown: func(key int32) (bool, error) {
			if err := check(); err != nil {
				return false, err
			}
			switch key {
			case presentation.MainCameraKeyUp:
				return input.Input.Up, nil
			case presentation.MainCameraKeyDown:
				return input.Input.Down, nil
			case presentation.MainCameraKeyLeft:
				return input.Input.Left, nil
			case presentation.MainCameraKeyRight:
				return input.Input.Right, nil
			case presentation.MainCameraKeyPageUp:
				return input.Input.PageUp, nil
			case presentation.MainCameraKeyPageDown:
				return input.Input.PageDown, nil
			}
			return false, errors.New("camera navigation reached an unbound physical key")
		},
		MinimapPoint: func(point [3]float32, current func() ([3]float32, error)) ([3]float32, error) {
			return h.mainCameraMinimapPoint(p, point, current, check, &limits)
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
	}

	samples := input.Scroll
	valid := samples.matches(input, &h.unitFrame)
	if valid && !samples.Dwell && control.CanStepScrollAt(samples.Lens) {
		for i, step := range samples.Steps {
			input.Input = step.Input
			changed, err := control.NavigateMainCamera(step.Input, input.Width, input.Height, step.Seconds, calls)
			if err != nil || !changed {
				return changed, err
			}
			if i+1 == len(samples.Steps) {
				h.unitFrame.scrollStep = mainScrollStep{camera: control, incarnation: incarnation,
					ordinal: samples.Ordinal + 1, request: samples.Request, seconds: step.Seconds}
				if samples.Lens.Known {
					h.unitFrame.scrollStep.lens = &presentation.MainLensSamples{Zoom: samples.Lens.Value}
				}
				return changed, check()
			}
			if err := control.StepMainScrollAt(step.Seconds, samples.Lens); err != nil {
				return false, err
			}
			if err := check(); err != nil {
				return false, err
			}
		}
	}
	changed, err := control.NavigateMainCamera(input.Input, input.Width, input.Height, input.Seconds, calls)
	if err != nil {
		return changed, err
	}
	if changed && valid && samples.Dwell && samples.Lens.Known && scroll != nil && scroll.Lens == samples.Lens && scroll.Desired == samples.Target {
		lens := &presentation.MainLensSamples{Zoom: samples.Lens.Value, Target: samples.Target, Intervals: make([]float32, len(samples.Steps))}
		for i, step := range samples.Steps {
			lens.Intervals[i] = step.Seconds
		}
		h.unitFrame.scrollStep = mainScrollStep{camera: control, incarnation: incarnation,
			ordinal: samples.Ordinal + 1, request: samples.Request, lens: lens}
	}
	return changed, check()
}
