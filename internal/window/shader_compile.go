//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"fmt"
)

type ProgramCompilation uint8

const (
	ProgramUnavailable ProgramCompilation = iota
	ProgramLinked
	ProgramRejected
	ProgramDeviceShaderReady
)

type ProgramCompilerFamily uint8

const (
	ProgramCompilerGLES3            ProgramCompilerFamily = C.X5_SHADER_FAMILY_GLES3
	ProgramCompilerForwardClustered ProgramCompilerFamily = C.X5_SHADER_FAMILY_FORWARD_CLUSTERED
)

type ProgramCompileKey struct {
	Family         ProgramCompilerFamily
	Variant        int32
	Specialization uint64
}

func (key ProgramCompileKey) checkFamily() error {
	switch key.Family {
	case ProgramCompilerGLES3, ProgramCompilerForwardClustered:
		return nil
	default:
		return fmt.Errorf("unknown shader compiler family %d", key.Family)
	}
}

func (p *currentUnitProgram) CompileVariant(variant int32, specialization uint64) (ProgramCompilation, error) {
	return p.ObserveVariant(ProgramCompileKey{ProgramCompilerGLES3, variant, specialization})
}

func (p *currentUnitProgram) ObserveVariant(key ProgramCompileKey) (ProgramCompilation, error) {
	if err := p.check(); err != nil {
		return ProgramUnavailable, err
	}
	return p.pool.w.observeSpatialVariant(p.native, key)
}

func (w *Window) observeSpatialVariant(program *C.x5_unit_program, key ProgramCompileKey) (ProgramCompilation, error) {
	if err := key.checkFamily(); err != nil {
		return ProgramUnavailable, err
	}
	upload := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(upload)
	if C.x5_unit_program_observe_variant(program, C.int32_t(key.Family), C.int32_t(key.Variant),
		C.uint64_t(key.Specialization), &upload.shaderStatus, &upload.failure) == 0 {
		return ProgramUnavailable, errors.New(C.GoString(&upload.failure.text[0]))
	}
	return programCompilationFromNative(key.Family, int32(upload.shaderStatus))
}

func programCompilationFromNative(family ProgramCompilerFamily, status int32) (ProgramCompilation, error) {
	if err := (ProgramCompileKey{Family: family}).checkFamily(); err != nil {
		return ProgramUnavailable, err
	}
	switch status {
	case C.X5_SHADER_UNAVAILABLE:
		return ProgramUnavailable, nil
	case C.X5_SHADER_LINKED:
		if family == ProgramCompilerGLES3 {
			return ProgramLinked, nil
		}
	case C.X5_SHADER_REJECTED:
		if family == ProgramCompilerGLES3 {
			return ProgramRejected, nil
		}
	case C.X5_SHADER_DEVICE_READY:
		if family == ProgramCompilerForwardClustered {
			return ProgramDeviceShaderReady, nil
		}
	}

	return ProgramUnavailable, fmt.Errorf("native shader result %d does not belong to compiler family %d", status, family)
}
