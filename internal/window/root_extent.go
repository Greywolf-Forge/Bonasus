//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "root_extent.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"math"
	"time"
	"unsafe"
)

func (w *Window) SetInputEnabled(enabled bool) error {
	if err := w.check(); err != nil {
		return err
	}
	var value C.int
	if enabled {
		value = 1
	}
	var failure C.x5_win_error
	if C.x5_root_input_enabled(w.native, value, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (w *Window) awaitFirstMapping() error {
	if w.observedMapping {
		return nil
	}
	_, _, _, err := w.awaitMappedClient()
	return err
}

func (w *Window) awaitMappedClient() (Bounds, []Output, RootExtent, error) {
	var deadline time.Time
	if !w.observedMapping {
		deadline = time.Now().Add(5 * time.Second)
	}
	var fitTarget Mode
	var fitDeadline time.Time
	var pending RootExtent
	var synchronized bool
	for {
		var mapped C.int
		var f C.x5_win_error
		if C.x5_window_viewable(w.native, &mapped, &f) == 0 {
			return Bounds{}, nil, RootExtent{}, errors.New(C.GoString(&f.text[0]))
		}
		var projectionErr error
		if mapped != 0 {
			client, outputs, err := displayInventory(w.native)
			if err != nil {
				return Bounds{}, nil, RootExtent{}, err
			}
			extent, err := w.ObserveExtent(nil)
			if err != nil {
				return Bounds{}, nil, RootExtent{}, err
			}
			matches := false
			if w.viewportScaled {
				matches = extent.ContentScaleMode == ContentScaleModeViewport &&
					extent.X11 == [2]int{client.Width, client.Height} &&
					extent.ClientProjectionMatches(w.viewport[0], w.viewport[1], false)

				if !matches && !w.observedMapping && !synchronized &&
					extent.staleFullscreenSize(client, w.viewport[0], w.viewport[1]) {
					if pending == extent {
						if err := w.syncFullscreenSize(client); err != nil {
							return Bounds{}, nil, RootExtent{}, err
						}
						synchronized = true
					}
					pending = extent
				} else {
					pending = RootExtent{}
				}
				if !matches {
					projectionErr = fmt.Errorf("scaled viewport projection does not match %dx%d on X11 client %dx%d: %+v",
						w.viewport[0], w.viewport[1], client.Width, client.Height, extent)
				}
			} else {
				matches = extent.ContentScaleMode == ContentScaleModeDisabled &&
					extent.ClientProjectionMatches(client.Width, client.Height, false)
				if !matches {
					projectionErr = fmt.Errorf("native client projection does not match X11 client %dx%d: %+v",
						client.Width, client.Height, extent)
				}
			}
			if matches && w.viewportScaled && !w.observedMapping && !w.initialFitDone {
				w.initialFitDone = true
				minW, minH := min(320, w.viewport[0]), min(240, w.viewport[1])
				if extent.WindowMode == 0 {
					usable, frameExtents, clientPos, workErr := w.windowFitArea(w.viewport[0], w.viewport[1])
					if workErr != nil {
						return Bounds{}, nil, RootExtent{}, workErr
					}
					outerW := client.Width + max(0, frameExtents[0]) + max(0, frameExtents[1])
					outerH := client.Height + max(0, frameExtents[2]) + max(0, frameExtents[3])
					fit := Mode{Width: client.Width, Height: client.Height}
					needResize := false
					if (usable.Width == w.viewport[0] && usable.Height == w.viewport[1]) || (usable.Width > 0 && usable.Height > 0 && (outerW > usable.Width || outerH > usable.Height)) {
						fit = FitWindowedSize(Mode{Width: w.viewport[0], Height: w.viewport[1]}, usable, frameExtents)
						needResize = fit.Width != client.Width || fit.Height != client.Height
					}
					x, y, moved := FitWindowedOrigin(clientPos, fit, usable, frameExtents)
					var resizeFlag, moveFlag C.int
					if needResize {
						resizeFlag = 1
					}
					if moved {
						moveFlag = 1
					}
					if C.x5_root_request_viewport_extent(w.native, C.int32_t(w.viewport[0]), C.int32_t(w.viewport[1]),
						resizeFlag, C.int32_t(fit.Width), C.int32_t(fit.Height),
						moveFlag, C.int32_t(x), C.int32_t(y),
						C.int32_t(minW), C.int32_t(minH), &f) == 0 {
						return Bounds{}, nil, RootExtent{}, errors.New(C.GoString(&f.text[0]))
					}
					if needResize || moved {
						fitTarget = fit
						fitDeadline = time.Now().Add(350 * time.Millisecond)
						if fitDeadline.After(deadline) {
							fitDeadline = deadline
						}
						matches = false
					}
				} else if w.resizable {
					if C.x5_root_request_viewport_extent(w.native, C.int32_t(w.viewport[0]), C.int32_t(w.viewport[1]),
						0, 0, 0, 0, 0, 0, C.int32_t(minW), C.int32_t(minH), &f) == 0 {
						return Bounds{}, nil, RootExtent{}, errors.New(C.GoString(&f.text[0]))
					}
				}
			}
			if matches && fitTarget.Width > 0 {
				if (client.Width != fitTarget.Width || client.Height != fitTarget.Height) && time.Now().Before(fitDeadline) {
					matches = false
				}
			}
			if matches {
				w.observedMapping = true
				return client, outputs, extent, nil
			}
		}

		if w.observedMapping || time.Now().After(deadline) {
			if projectionErr != nil {
				return Bounds{}, nil, RootExtent{}, projectionErr
			}
			return Bounds{}, nil, RootExtent{}, errors.New("native window failed to become viewable")
		}
		closed, err := w.Step()
		if err != nil {
			return Bounds{}, nil, RootExtent{}, err
		}
		if closed {
			return Bounds{}, nil, RootExtent{}, ErrClosed
		}
		time.Sleep(time.Millisecond)
	}
}

func (w *Window) syncFullscreenSize(client Bounds) error {
	if w.observedMapping || w.sourceRendererFrame != nil {
		return errors.New("initial fullscreen synchronization after renderer ownership")
	}
	var f C.x5_win_error
	if C.x5_root_request_viewport_extent(w.native, C.int32_t(w.viewport[0]), C.int32_t(w.viewport[1]),
		1, C.int32_t(client.Width), C.int32_t(client.Height), 0, 0, 0, 0, 0, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}

const (
	ContentScaleModeDisabled = 0
	ContentScaleModeCanvas   = 1
	ContentScaleModeViewport = 2

	ContentScaleAspectIgnore = 0
	ContentScaleAspectKeep   = 1
)

type RootExtent struct {
	HasWorldTexture, Mapped, Visible                          bool
	X11, Display, Root, Content, Texture, WorldTexture        [2]int
	Rect                                                      [4]float32
	Transform                                                 [6]float32
	WindowID, TextureID                                       int64
	WindowMode                                                int
	ContentScaleMode, ContentScaleAspect, ContentScaleStretch int
	ContentScaleFactor                                        float32
}

func (v RootExtent) Matches(w, h int, world bool) bool {
	return v.ClientProjectionMatches(w, h, world) && v.Content == [2]int{w, h}
}

func (v RootExtent) ClientProjectionMatches(w, h int, world bool) bool {
	if w < 1 || h < 1 || !v.Mapped || !v.Visible || v.WindowID == 0 || v.TextureID == 0 {
		return false
	}
	wanted := [2]int{w, h}
	switch v.ContentScaleMode {
	case ContentScaleModeDisabled:
		return v.X11 == wanted && v.Display == wanted && v.Root == wanted && v.Texture == wanted &&
			(!world || v.WorldTexture == wanted) && v.Rect == [4]float32{0, 0, float32(w), float32(h)} &&
			v.Transform == [6]float32{1, 0, 0, 1, 0, 0}
	case ContentScaleModeViewport:
		return v.Display == v.X11 && v.Root == v.X11 && v.scaledProjectionMatches(w, h, world)
	default:
		return false
	}
}

func (v RootExtent) staleFullscreenSize(client Bounds, w, h int) bool {
	return (v.WindowMode == 3 || v.WindowMode == 4) &&
		v.ContentScaleMode == ContentScaleModeViewport && !v.HasWorldTexture &&
		v.Mapped && v.Visible && v.WindowID != 0 && v.TextureID != 0 &&
		client.Width > 0 && client.Height > 0 && v.X11 == [2]int{client.Width, client.Height} &&
		v.Display == v.Root && v.Root != v.X11 && v.scaledProjectionMatches(w, h, false)
}

func godotApproxEqual32(a, b float32) bool {
	if a == b {
		return true
	}
	tol := float32(1e-5) * float32(math.Abs(float64(a)))
	if tol < 1e-5 {
		tol = 1e-5
	}
	return float32(math.Abs(float64(a-b))) < tol
}

func (v RootExtent) scaledProjectionMatches(w, h int, world bool) bool {
	wanted := [2]int{w, h}
	if w < 1 || h < 1 || v.Root[0] < 1 || v.Root[1] < 1 ||
		v.ContentScaleAspect != ContentScaleAspectKeep || v.ContentScaleStretch != 0 || v.ContentScaleFactor != 1 ||
		v.Content != wanted || v.Texture != wanted || (world && v.WorldTexture != wanted) ||
		v.Rect != [4]float32{0, 0, float32(w), float32(h)} ||
		v.Transform[1] != 0 || v.Transform[2] != 0 {
		return false
	}
	winW, winH := float32(v.Root[0]), float32(v.Root[1])
	vpW, vpH := float32(w), float32(h)
	vpAspect := vpW / vpH
	winAspect := winW / winH
	var screenW, screenH float32
	switch {
	case godotApproxEqual32(vpAspect, winAspect):
		screenW, screenH = winW, winH
	case vpAspect < winAspect:
		screenW = float32(math.Floor(float64(winH * vpAspect)))
		screenH = winH
	default:
		screenW = winW
		screenH = float32(math.Floor(float64(winW / vpAspect)))
	}
	if screenW < 1 || screenH < 1 {
		return false
	}
	var marginX, marginY float32
	if screenW < winW {
		marginX = float32(math.Round(float64(winW-screenW) / 2.0))
	}
	if screenH < winH {
		marginY = float32(math.Round(float64(winH-screenH) / 2.0))
	}
	if marginX < 0 || marginY < 0 || marginX+screenW > winW+0.5 || marginY+screenH > winH+0.5 {
		return false
	}
	wantSX, wantSY := screenW/vpW, screenH/vpH
	if !(wantSX > 0) || !(wantSY > 0) {
		return false
	}
	return v.Transform[4] == marginX && v.Transform[5] == marginY &&
		math.Abs(float64(v.Transform[0]-wantSX)) <= 1e-5 &&
		math.Abs(float64(v.Transform[3]-wantSY)) <= 1e-5
}

func (v RootExtent) PhysicalToViewport(x, y float64) (vx, vy float64, ok bool) {
	sx, sy := float64(v.Transform[0]), float64(v.Transform[3])
	if v.Transform[1] != 0 || v.Transform[2] != 0 || !(sx > 0) || !(sy > 0) ||
		math.IsNaN(sx) || math.IsInf(sx, 0) || math.IsNaN(sy) || math.IsInf(sy, 0) {
		return 0, 0, false
	}
	return (x - float64(v.Transform[4])) / sx, (y - float64(v.Transform[5])) / sy, true
}

func (v RootExtent) PhysicalSizeToViewport(w, h int) (vw, vh int, ok bool) {
	sx, sy := float64(v.Transform[0]), float64(v.Transform[3])
	if w < 1 || h < 1 || v.Transform[1] != 0 || v.Transform[2] != 0 || !(sx > 0) || !(sy > 0) ||
		math.IsNaN(sx) || math.IsInf(sx, 0) || math.IsNaN(sy) || math.IsInf(sy, 0) {
		return 0, 0, false
	}
	return max(1, int(math.Round(float64(w)/sx))), max(1, int(math.Round(float64(h)/sy))), true
}

func (w *Window) windowFitArea(width, height int) (Bounds, [4]int, [2]int, error) {
	var rawUsable C.x5_box
	var rawFrame [4]C.int32_t
	var rawPos [2]C.int32_t
	var f C.x5_win_error
	if C.x5_window_fit_area(w.native, C.int32_t(width), C.int32_t(height), &rawUsable, &rawFrame[0], &rawPos[0], &f) == 0 {
		return Bounds{}, [4]int{}, [2]int{}, errors.New(C.GoString(&f.text[0]))
	}
	usable := Bounds{X: int(rawUsable.x), Y: int(rawUsable.y), Width: int(rawUsable.w), Height: int(rawUsable.h)}
	frame := [4]int{int(rawFrame[0]), int(rawFrame[1]), int(rawFrame[2]), int(rawFrame[3])}
	pos := [2]int{int(rawPos[0]), int(rawPos[1])}
	return usable, frame, pos, nil
}

func (w *Window) RequestExtent(width, height int) error {
	if e := w.check(); e != nil {
		return e
	}
	if width < 1 || height < 1 || width > math.MaxInt32 || height > math.MaxInt32 {
		return errors.New("invalid client dimensions")
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return err
	}
	if err = r.beforeExtentChange(); err != nil {
		return err
	}
	var f C.x5_win_error
	if w.viewportScaled {
		before, err := w.ObserveExtent(nil)
		if err != nil {
			return err
		}
		var resizeFlag, moveFlag C.int
		var winW, winH, winX, winY, minW, minH int
		if before.WindowMode == 0 {
			usable, frameExtents, clientPos, err := w.windowFitArea(width, height)
			if err != nil {
				return err
			}
			fit := FitWindowedSize(Mode{Width: width, Height: height}, usable, frameExtents)
			winW, winH = fit.Width, fit.Height
			minW, minH = min(320, width), min(240, height)
			resizeFlag = 1
			var moved bool
			winX, winY, moved = FitWindowedOrigin(clientPos, fit, usable, frameExtents)
			if moved {
				moveFlag = 1
			}
		}
		if C.x5_root_request_viewport_extent(w.native, C.int32_t(width), C.int32_t(height),
			resizeFlag, C.int32_t(winW), C.int32_t(winH),
			moveFlag, C.int32_t(winX), C.int32_t(winY),
			C.int32_t(minW), C.int32_t(minH), &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}
	} else {
		if C.x5_root_request_extent(w.native, C.int32_t(width), C.int32_t(height), &f) == 0 {
			return errors.New(C.GoString(&f.text[0]))
		}

		deadline := time.Now().Add(time.Second)
		for {
			applied, err := w.ObserveExtent(nil)
			if err != nil {
				return err
			}
			if applied.Root == [2]int{width, height} {
				break
			}
			if time.Now().After(deadline) {
				return fmt.Errorf("client resize to %dx%d still has root %v", width, height, applied.Root)
			}
			if err = w.PollInput(); err != nil {
				return err
			}
			time.Sleep(time.Millisecond)
		}
	}
	if err := r.finishExtentChange(uint32(width), uint32(height)); err != nil {
		applied, observeErr := w.ObserveExtent(nil)
		return errors.Join(fmt.Errorf("renderer after resize %+v: %w", applied, err), observeErr)
	}
	if w.viewportScaled {
		w.viewport = [2]int{width, height}
	}
	return nil
}
func (w *Window) ObserveExtent(land *Land) (RootExtent, error) {
	if e := w.check(); e != nil {
		return RootExtent{}, e
	}
	var native C.x5_root_extent
	var f C.x5_win_error
	var sub unsafe.Pointer
	if land != nil && land.units != nil {
		sub = unsafe.Pointer(land.units.port)
	}
	if C.x5_root_observe_extent(w.native, sub, &native, &f) == 0 {
		return RootExtent{}, errors.New(C.GoString(&f.text[0]))
	}
	v := RootExtent{
		HasWorldTexture:     sub != nil,
		Mapped:              native.mapped != 0,
		Visible:             native.visible_root != 0,
		WindowID:            int64(native.window_id),
		TextureID:           int64(native.texture_id),
		WindowMode:          int(native.window_mode),
		ContentScaleMode:    int(native.content_scale_mode),
		ContentScaleAspect:  int(native.content_scale_aspect),
		ContentScaleStretch: int(native.content_scale_stretch),
		ContentScaleFactor:  float32(native.content_scale_factor),
	}
	for i := 0; i < 2; i++ {
		v.X11[i], v.Display[i], v.Root[i], v.Content[i], v.Texture[i], v.WorldTexture[i] = int(native.x11[i]), int(native.display[i]), int(native.root[i]), int(native.content[i]), int(native.texture[i]), int(native.world_texture[i])
	}
	for i := range v.Rect {
		v.Rect[i] = float32(native.visible[i])
	}
	for i := range v.Transform {
		v.Transform[i] = float32(native.transform[i])
	}
	return v, nil
}
