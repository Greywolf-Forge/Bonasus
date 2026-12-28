//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "source_draw_native.h"
*/
import "C"

import (
	"errors"
	"unsafe"
)

func (w *Window) observeSourceMaterialRID(part *spatialPart) (SourceRSMaterialRID, error) {
	if err := w.check(); err != nil {
		return 0, err
	}
	if part == nil || part.mesh == nil || part.node == nil || part.material == nil {
		return 0, errors.New("source material RID requires a retained mesh and material")
	}
	if _, err := w.checkSpatialPartTarget(part, false); err != nil {
		return 0, err
	}
	var rid C.uint64_t
	var failure C.x5_win_error
	var ok C.int
	unwind := w.withNativeCall(func() {
		ok = C.x5_source_draw_material_rid_v1(w.native, part.mesh,
			unsafe.Pointer(part.node), unsafe.Pointer(part.material), &rid, &failure)
	})
	if err := errors.Join(privateSceneNativeResult(ok, &failure, unwind), w.check()); err != nil {
		return 0, err
	}
	if rid == 0 {
		return 0, errors.New("source material has no actual RenderingServer RID")
	}
	return SourceRSMaterialRID(rid), nil
}
