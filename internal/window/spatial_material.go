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
	"fmt"
	"strings"
	"unsafe"

	"bonasusx5/internal/nap"
)

func spatialProgramKind(code string) C.int {
	_, modes, _ := strings.Cut(code, "render_mode ")
	modes, _, _ = strings.Cut(modes, ";")
	for mode := range strings.SplitSeq(modes, ",") {
		if spatialConvertsOutput(strings.TrimSpace(mode)) {
			return C.X5_SPATIAL_PROGRAM_WEIGHTED
		}
	}
	return C.X5_SPATIAL_PROGRAM_NONE
}

func (w *Window) newSpatialMaterial(part *spatialPart, code string) (nodeRef, error) {
	code, err := w.prepareSpatialMaterial(part.retainedShader(code))
	if err != nil {
		return nil, err
	}
	code, err = w.rigidPoseCompanion(part, code)
	if err != nil {
		return nil, err
	}
	text := C.CString(code)
	defer C.free(unsafe.Pointer(text))
	var failure C.x5_win_error
	material := C.x5_unit_mesh_new_material(part.mesh, text, &failure)
	if material == nil {
		return nil, errors.New(C.GoString(&failure.text[0]))
	}
	part.recordNormalPass(nodeRef(material), code)
	return nodeRef(material), w.bindRigidPage(part, nodeRef(material), code)
}

func (w *Window) newShapeMaterial(part *spatialPart, sh *nap.RestShape, code string) (nodeRef, error) {
	material, err := w.newSpatialMaterial(part, code)
	if err != nil {
		mode, _, _ := strings.Cut(code, ";\n")
		return nil, fmt.Errorf("shape %q object %d alpha %+v textures %q program %.160q: %w", sh.Name, sh.Object, sh.Alpha, sh.TextureFiles, mode, err)
	}
	return material, nil
}

func (w *Window) newSourceDisplayEnvironmentMaterial(part *spatialPart, sh *nap.RestShape, emission sourceDisplayEnvironmentEmission) (nodeRef, int, error) {
	if part == nil || part.mesh == nil || part.node == nil || !emission.target.profile.admitsEnvironmentADD() || !emission.target.domain {
		return nil, 0, unboundCurrentEnvironment("typed ENV material has no matching mesh/target profile")
	}
	var failure C.x5_win_error
	if emission.clipped || part.displayTarget.owner != nil {
		if err := w.checkCompanionTarget(part, emission.target, emission.clipped); err != nil {
			return nil, 0, err
		}
	} else {

		port, err := emission.target.resolve(w)
		if err != nil {
			return nil, 0, err
		}
		if C.x5_unit_mesh_target_validate_profile(part.mesh, unsafe.Pointer(part.node), unsafe.Pointer(port), C.int(emission.target.profile), 0, &failure) == 0 {
			return nil, 0, errors.New(C.GoString(&failure.text[0]))
		}
	}
	code, priority, err := emission.materialCode(part, sh)
	if err != nil {
		return nil, 0, err
	}
	if err := w.checkSpatialMaterialBudget(code); err != nil {
		return nil, 0, err
	}
	code, err = w.rigidPoseCompanion(part, code)
	if err != nil {
		return nil, 0, err
	}
	text := C.CString(code)
	defer C.free(unsafe.Pointer(text))
	material := C.x5_unit_mesh_new_material_typed(part.mesh, text, C.X5_SPATIAL_PROGRAM_ENV_SRC_ALPHA_ADD_TEST_OFF, &failure)
	if material == nil {
		return nil, 0, errors.New(C.GoString(&failure.text[0]))
	}
	part.recordNormalPass(nodeRef(material), code)
	return nodeRef(material), priority, w.bindRigidPage(part, nodeRef(material), code)
}

func (w *Window) requireSourceDisplayMIXMaterial(part *spatialPart) error {
	if err := w.check(); err != nil {
		return err
	}
	if part == nil || part.mesh == nil || part.node == nil {
		return errors.New("source display MIX material lacks its live mesh/instance")
	}
	target, err := w.spatialMeshDisplayTarget(part)
	if err != nil {
		return err
	}
	if !target.domain || target.profile < sourceDisplayMIXProfile || target.profile > sourceDisplayMIXTypedADD {
		return &nap.UnsupportedCurrent{Operation: "Forward+ Flag requires its actual source display MIX target"}
	}
	return nil
}

func (w *Window) spatialMeshDisplayTarget(part *spatialPart) (spatialTargetBorrow, error) {
	if port, err := w.checkSpatialPartTarget(part, part.displayPending); err != nil {
		return spatialTargetBorrow{}, err
	} else if port != nil {
		return part.displayTarget, nil
	}
	s := scene{w: w}
	port := s.borrowedNode(part.node, "get_viewport")
	if s.err != nil {
		return spatialTargetBorrow{}, s.err
	}
	target, err := w.borrowSpatialTarget(port)
	if err != nil {
		return spatialTargetBorrow{}, err
	}
	upload := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(upload)
	if C.x5_unit_mesh_target_validate_profile(part.mesh, unsafe.Pointer(part.node), unsafe.Pointer(port), C.int(target.profile), 0, &upload.failure) == 0 {
		return spatialTargetBorrow{}, errors.New(C.GoString(&upload.failure.text[0]))
	}
	return target, nil
}

func (w *Window) checkSpatialMaterialBudget(code string) error {
	return w.checkSpatialMaterialBudgetProfile(code, nil)
}

func (w *Window) checkSpatialMaterialBudgetProfile(code string, partial *currentSymbolPartialMipProfile) error {
	execution, err := w.VertexExecutionState()
	if err != nil {
		return err
	}
	return w.admitSpatialMaterial(execution.Backend, code, partial)
}

func (w *Window) prepareSpatialMaterial(code string) (string, error) {
	execution, err := w.VertexExecutionState()
	if err != nil {
		return "", err
	}
	if execution.Backend == RendererForwardPlus {
		code = forwardMapFog(code)
	}
	return code, w.admitSpatialMaterial(execution.Backend, code, nil)
}

func (w *Window) admitSpatialMaterial(backend RendererBackend, code string, partial *currentSymbolPartialMipProfile) error {
	switch backend {
	case RendererCompatibility:
		return w.checkSpatialMipSamplerBudget(code)
	case RendererForwardPlus:
		return w.forwardLayouts.admit(code, partial, w.currentSourceVulkanLimits)
	default:
		return &nap.UnsupportedCurrent{Operation: "spatial material has no qualified renderer backend"}
	}
}

func (w *Window) checkSpatialMipSamplerBudget(code string) error {
	if !strings.HasPrefix(strings.TrimSpace(code), "shader_type spatial;") || !strings.Contains(code, "_mip_") {
		return nil
	}
	available, nativeUnits, err := w.currentShaderCapabilities()
	if err != nil {
		_, budgetErr := spatialMipSamplerBudget(code, nil)
		return errors.Join(budgetErr, err)
	}
	used, err := spatialMipSamplerBudget(code, &nativeUnits)
	if err != nil {
		return err
	}
	if !available {
		return &nap.UnsupportedCurrent{Operation: fmt.Sprintf("partial spatial sampler budget U=%d N=%d reserve=11: currentShaderCapabilities available=false", used, nativeUnits)}
	}
	return nil
}
