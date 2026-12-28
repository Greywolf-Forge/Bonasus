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

	"bonasusx5/internal/nap"
)

func (w *Window) newSourceDisplayType1MultiplyMaterial(part *spatialPart, sh *nap.RestShape,
	emission sourceDisplayType1MultiplyEmission) (nodeRef, int, error) {
	if part == nil || part.mesh == nil || part.node == nil ||
		emission.target.profile != sourceDisplayMIXTypedADD || !emission.target.domain {
		return nil, 0, unboundCurrentDecal("typed Type1 material lacks its actual mesh/target")
	}
	if err := w.checkCompanionTarget(part, emission.target, emission.clipped); err != nil {
		return nil, 0, err
	}
	code, priority, err := emission.materialCode(part, sh)
	if err != nil {
		return nil, 0, err
	}
	material, err := w.newMultiplyMaterial(part, code)
	return material, priority, err
}

func (w *Window) newPlotMultiplyMaterial(part *spatialPart, sh *nap.RestShape, code string) (nodeRef, error) {
	if part == nil || part.mesh == nil || part.currentLight == nil {
		return nil, unboundCurrentDecal("typed Plot multiply lacks its mesh or primary receiver")
	}
	code = part.retainedShader(code)
	if err := checkMultiplyCoverage(code, sh.Alpha); err != nil {
		return nil, err
	}
	return w.newMultiplyMaterial(part, code)
}

func (w *Window) newMultiplyMaterial(part *spatialPart, code string) (nodeRef, error) {
	if err := w.checkSpatialMaterialBudget(code); err != nil {
		return nil, err
	}
	var failure C.x5_win_error
	code, err := w.rigidPoseCompanion(part, code)
	if err != nil {
		return nil, err
	}
	text := C.CString(code)
	defer C.free(unsafe.Pointer(text))
	material := C.x5_unit_mesh_new_material_typed(part.mesh, text, C.X5_SPATIAL_PROGRAM_TYPE1_MULTIPLY, &failure)
	if material == nil {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	part.recordNormalPass(nodeRef(material), code)
	return nodeRef(material), w.bindRigidPage(part, nodeRef(material), code)
}
