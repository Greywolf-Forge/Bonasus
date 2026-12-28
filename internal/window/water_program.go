//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include <stdlib.h>
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"unsafe"
)

type waterProgram struct {
	window *Window
	native *C.x5_unit_program
}

func (p *waterProgram) retain(w *Window, code string) error {
	if p.native != nil || p.window != nil {
		return errors.New("Water program already owns a constructor prefix")
	}
	if err := w.check(); err != nil {
		return err
	}
	p.window = w
	text := C.CString(code)
	defer C.free(unsafe.Pointer(text))
	var failure C.x5_win_error
	var nativeErr error
	err := w.withNativeCall(func() {
		p.native = C.x5_unit_program_retain(w.native, text, C.X5_SPATIAL_PROGRAM_NONE, &failure)
		if p.native == nil {
			nativeErr = errors.New(C.GoString(&failure.text[0]))
		}
	})
	if err = errors.Join(nativeErr, err); err != nil {
		return err
	}

	key := ProgramCompileKey{ProgramCompilerForwardClustered, currentForwardColorVariant, 0}
	var status C.int32_t
	err = w.withNativeCall(func() {
		if C.x5_unit_program_observe_variant(p.native, C.int32_t(key.Family),
			C.int32_t(key.Variant), C.uint64_t(key.Specialization), &status, &failure) == 0 {
			nativeErr = errors.New(C.GoString(&failure.text[0]))
		}
	})
	if err = errors.Join(nativeErr, err); err != nil {
		return err
	}
	observed, err := programCompilationFromNative(key.Family, int32(status))
	if err != nil {
		return err
	}
	if observed != ProgramDeviceShaderReady {
		return fmt.Errorf("Water constructor lacks its actual Forward color device shader: %d", observed)
	}
	return nil
}

func (p *waterProgram) requireMaterial(part *spatialPart) error {
	if p.window == nil || p.native == nil || part == nil || part.mesh == nil || part.material == nil {
		return errors.New("Water material has no live constructor Shader lease")
	}
	if err := p.window.check(); err != nil {
		return err
	}
	var same bool
	err := p.window.withNativeCall(func() {
		same = C.x5_unit_program_same(p.native, part.mesh) != 0
	})
	if !same {
		return errors.Join(errors.New("Water region material differs from its constructor Shader"), err)
	}
	return err
}

func (p *waterProgram) release() error {
	if p.native == nil {
		p.window = nil
		return nil
	}
	if p.window == nil {
		return errors.New("Water Shader retirement lost its actual Window")
	}
	if err := p.window.check(); err != nil {
		return err
	}
	return p.window.withNativeCall(func() {
		C.x5_unit_program_drop(p.native)
		p.native = nil
		p.window = nil
	})
}
