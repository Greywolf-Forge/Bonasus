//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import "errors"

func (p *currentUnitProgram) rebindCurrentUnitPart(part *spatialPart) error {
	if err := p.check(); err != nil {
		return err
	}
	if part == nil || part.mesh == nil || part.material == nil || part.currentProgram == nil {
		return errors.New("Unit program rebind requires its existing material/mesh")
	}
	before := part.currentProgram
	if p.pool != before.pool || p.currentMaterialBase() != before.currentMaterialBase() {
		return errors.New("Unit program rebind changed its retained material selection")
	}
	if err := before.check(); err != nil {
		return err
	}
	if !before.same(part) {
		return errors.New("Unit program rebind lost its actual previous Shader lease")
	}
	if p == before {
		return nil
	}

	var prepareErr error
	if p.symbol != nil {
		prepareErr = p.prepareSelectedBind(p.symbol.selection.Technique)
	} else if p.mechFixed != nil {
		prepareErr = p.prepareSelectedBind(p.mechFixed.selection.Technique)
	} else {
		prepareErr = p.prepareRawBind()
	}
	if prepareErr != nil {
		return prepareErr
	}
	var failure C.x5_win_error
	p.pool.w.invalidateCurrentLightHistory(errors.New("named program rebind is outside the tracked CURRENT light bind"))
	if C.x5_unit_mesh_rebind_program(part.mesh, p.native, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	part.currentProgram = p
	return nil
}
