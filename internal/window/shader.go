//go:build libgodot && linux && amd64 && cgo

package window

/*
#include <stdlib.h>
#include "lighting.h"
*/
import "C"
import (
	"errors"
	"unsafe"
)

func (w *Window) canvasShader(source string) (*C.x5_shader, error) {
	w.textures.shaderRequests++
	var f C.x5_win_error
	shader := w.textures.shaders[source]
	if shader == nil {
		text := C.CString(source)
		shader = C.x5_shader_new(w.native, text, &f)
		C.free(unsafe.Pointer(text))
		if shader == nil {
			return nil, errors.New(C.GoString(&f.text[0]))
		}
		if w.textures.shaders == nil {
			w.textures.shaders = make(map[string]*C.x5_shader)
		}
		w.textures.shaders[source] = shader
	}
	return shader, nil
}

func (w *Window) bindShader(draw *C.x5_canvas_world, source string) error {
	shader, err := w.canvasShader(source)
	if err != nil {
		return err
	}
	var f C.x5_win_error
	if C.x5_canvas_bind_shader(draw, shader, &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}

func (w *Window) panelPatch(node nodeRef, image cachedTexture, region [4]int, source string) error {
	var shader *C.x5_shader
	if source != "" {
		var err error
		shader, err = w.canvasShader(source)
		if err != nil {
			return err
		}
	}
	var failure C.x5_win_error
	if C.x5_panel_patch(w.native, unsafe.Pointer(node), image.ref, C.int(region[0]), C.int(region[1]), C.int(region[2]), C.int(region[3]), shader, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (w *Window) panelFactor(node nodeRef, rgba [4]uint8) error {
	var factor [4]C.float
	for i, v := range rgba {
		factor[i] = C.float(float32(v) / 255)
	}
	var failure C.x5_win_error
	if C.x5_panel_factor(w.native, unsafe.Pointer(node), &factor[0], &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}

func (s *scene) guardedNativeCall(use func() error) error {
	if !s.checkNativeGuard() {
		return s.err
	}
	var callErr error
	unwindErr := s.w.withNativeCall(func() { callErr = use() })
	s.err = errors.Join(s.err, callErr, unwindErr)
	s.checkNativeGuard()
	return s.err
}

func (s *scene) panelPatch(node nodeRef, image cachedTexture, region [4]int, source string) error {
	return s.guardedNativeCall(func() error { return s.w.panelPatch(node, image, region, source) })
}

func (s *scene) panelFactor(node nodeRef, factor [4]uint8) error {
	return s.guardedNativeCall(func() error { return s.w.panelFactor(node, factor) })
}

func canvasNumber(draw *C.x5_canvas_world, key string, v float64) error {
	var f C.x5_win_error
	name := C.CString(key)
	defer C.free(unsafe.Pointer(name))
	if C.x5_canvas_number_uniform(draw, name, C.double(v), &f) == 0 {
		return errors.New(C.GoString(&f.text[0]))
	}
	return nil
}
