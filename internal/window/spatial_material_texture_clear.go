//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
#include <stdlib.h>
*/
import "C"

import (
	"errors"
	"unsafe"
)

func clearSpatialMaterialTexture(part *spatialPart, material nodeRef, name string) error {
	if part == nil || part.mesh == nil || material == nil || name == "" {
		return errors.New("spatial texture removal requires its existing material/mesh")
	}
	uniform := C.CString(name)
	defer C.free(unsafe.Pointer(uniform))
	var failure C.x5_win_error
	if C.x5_spatial_material_texture_clear(part.mesh, unsafe.Pointer(material), uniform, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	return nil
}
