//go:build libgodot && linux && amd64 && cgo

package window

/*
#include "cursor.h"
#include <stdlib.h>
*/
import "C"

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"runtime"
	"unsafe"

	"bonasusx5/internal/assets"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
)

type CursorReport struct {
	Type, Path, SHA256                string
	Source                            assets.Source
	Index, Frames, Steps, NativeSteps int
	CycleJiffies                      uint64
	Hotspot                           image.Point
	Changes                           uint64
}
type deviceCursor struct {
	owner       *gfc.ControlRuntimeCursor
	unpublished C.uint64_t
	report      CursorReport
	failure     error
}
type loadedDeviceCursor struct {
	handle C.uint64_t
	report CursorReport
}
type deviceCursors struct {
	bank    map[string]*deviceCursor
	current C.uint64_t
	changes uint64
	hidden  bool
}
type windowCursorDevice struct{ window *Window }

func (d windowCursorDevice) CheckCursorThread() error {
	if d.window == nil {
		return errors.New("cursor lost its Window owner")
	}
	return d.window.check()
}
func (d windowCursorDevice) DestroyCursor(handle uint32) (gfc.ControlRuntimeCursorDestroyResult, error) {
	if err := d.CheckCursorThread(); err != nil {
		return gfc.ControlRuntimeCursorDestroyResult{}, err
	}
	value := C.x5_cursor_free(d.window.native, C.uint64_t(handle))
	return gfc.ControlRuntimeCursorDestroyResult{Normal: true, Value: value != 0}, nil
}

func (w *Window) SetCursorHidden(hidden bool) error {
	if err := w.check(); err != nil {
		return err
	}
	if hidden == w.cursors.hidden {
		return nil
	}
	var failure C.x5_win_error
	var conceal C.int
	if hidden {
		conceal = 1
	}
	if C.x5_cursor_hidden(w.native, conceal, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	w.cursors.hidden = hidden
	return nil
}
func (w *Window) clearCursors() error {
	if err := w.check(); err != nil {
		return err
	}
	if w.cursors.hidden {
		if err := w.SetCursorHidden(false); err != nil {
			return err
		}
	}
	if w.cursors.current != 0 {
		var failure C.x5_win_error
		if C.x5_cursor_define(w.native, 0, &failure) == 0 {
			return errors.New(C.GoString(&failure.text[0]))
		}
		w.cursors.current = 0
	}
	for name, c := range w.cursors.bank {
		if err := c.retire(w); err != nil {
			return err
		}
		delete(w.cursors.bank, name)
	}
	w.cursors = deviceCursors{}
	return nil
}

func (c *deviceCursor) retire(w *Window) error {

	if c.unpublished != 0 {
		C.x5_cursor_free(w.native, c.unpublished)
		c.unpublished = 0
	}
	return c.owner.Retire()
}

func makeCursorPixels(f nap.CursorFrame) []uint32 {
	src := f.Pixels.Pix
	out := make([]uint32, len(src)/4)
	for i := range out {
		rgb := src[i*4:]
		a := uint32(rgb[3])
		out[i] = a<<24 | (uint32(rgb[0])*a/255)<<16 | (uint32(rgb[1])*a/255)<<8 | uint32(rgb[2])*a/255
	}
	return out
}
func (w *Window) loadCursor(index int, name, path string) (loadedDeviceCursor, error) {
	var out loadedDeviceCursor
	if w.textures.catalog == nil {
		return out, errors.New("cursor requires a mounted asset profile")
	}
	r, source, e := w.textures.catalog.Open(path)
	if e != nil {
		return out, e
	}
	bytes, e := io.ReadAll(r)
	if e = errors.Join(e, r.Close()); e != nil {
		return out, e
	}
	a, e := nap.DecodeCursor(bytes)
	if e != nil {
		return out, fmt.Errorf("%s (%s): %w", name, path, e)
	}
	w.textures.warmCursors(path)
	steps := a.MillisecondSteps()

	if runtime.GOOS == "linux" && len(steps) > 1 && steps[0].Milliseconds > 1 {
		first := steps[0]
		first.Milliseconds = 1
		steps[0].Milliseconds--
		steps = append([]nap.NativeCursorStep{first}, steps...)
	}
	if len(steps) > math.MaxInt32 {
		return out, errors.New("cursor sequence does not fit Xcursor ABI")
	}
	var f C.x5_win_error
	sourceFrames := make([]C.uint64_t, len(a.Frames))

	defer func() {
		for _, id := range sourceFrames {
			if id != 0 && id != out.handle {
				C.x5_cursor_free(w.native, id)
			}
		}
	}()
	for i, frame := range a.Frames {
		size := frame.Pixels.Rect.Size()
		pixels := makeCursorPixels(frame)
		if C.x5_cursor_image(w.native, C.int(size.X), C.int(size.Y), C.int(frame.Hotspot.X), C.int(frame.Hotspot.Y), (*C.uint32_t)(unsafe.Pointer(&pixels[0])), &sourceFrames[i], &f) == 0 {
			return out, errors.New(C.GoString(&f.text[0]))
		}
	}
	ids := make([]C.uint64_t, len(steps))
	millis := make([]C.uint32_t, len(steps))
	for i, step := range steps {
		ids[i] = sourceFrames[step.Frame]
		millis[i] = C.uint32_t(step.Milliseconds)
	}
	tag := C.CString(name)
	defer C.free(unsafe.Pointer(tag))
	if C.x5_cursor_sequence(w.native, &ids[0], &millis[0], C.int(len(steps)), tag, &out.handle, &f) == 0 {
		return out, errors.New(C.GoString(&f.text[0]))
	}
	out.report = CursorReport{Type: name, Path: path, SHA256: fmt.Sprintf("%x", sha256.Sum256(bytes)), Source: source, Index: index, Frames: len(a.Frames), Steps: len(a.Steps), NativeSteps: len(steps), CycleJiffies: a.CycleJiffies, Hotspot: a.Frames[0].Hotspot}
	return out, nil
}
func (w *Window) ApplyCursor(index int, name, path string) (*CursorReport, error) {
	if e := w.check(); e != nil {
		return nil, e
	}
	if w.cursors.bank == nil {
		w.cursors.bank = make(map[string]*deviceCursor)
	}
	c, ok := w.cursors.bank[name]
	if !ok {
		c = &deviceCursor{}
		w.cursors.bank[name] = c
		var err error
		c.owner, err = gfc.NewControlRuntimeCursor(windowCursorDevice{w})
		if err == nil {
			var loaded loadedDeviceCursor
			loaded, err = w.loadCursor(index, name, path)
			c.unpublished = loaded.handle
			c.report = loaded.report
			if err == nil {
				err = c.owner.AdoptNativeHandle(uint64(c.unpublished))
				if err == nil {
					c.unpublished = 0
				}
			}
		}
		c.failure = err
	}
	if c.failure != nil {

		cleanup := c.retire(w)
		if cleanup == nil {
			delete(w.cursors.bank, name)
		}
		return nil, errors.Join(c.failure, cleanup)
	}
	handle, err := c.owner.NativeHandle(0)
	if err != nil {
		return nil, err
	}
	native := C.uint64_t(handle)

	if native != w.cursors.current {
		var f C.x5_win_error
		if C.x5_cursor_define(w.native, native, &f) == 0 {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		w.cursors.current = native
		w.cursors.changes++
	}
	report := c.report
	report.Changes = w.cursors.changes
	return &report, nil
}
