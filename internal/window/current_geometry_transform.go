//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

/*
#include "unit_mesh.h"
*/
import "C"

import (
	"errors"
	"unsafe"

	"bonasusx5/internal/silvestris"
)

func currentSourceTransform(world [12]float64) [12]float64 {
	return [12]float64{world[0], world[2], -world[1],
		world[6], world[8], -world[7],
		-world[3], -world[5], world[4],
		world[9], world[11], -world[10]}
}

func (w *Window) publishCurrentObjectTransform(part *spatialPart, world [12]float64) error {
	matrix, err := currentSourceDrawSpace().matrix(world)
	if err != nil {
		return err
	}
	if err := w.publishCurrentNativeTransform(part, matrix, nil); err != nil {
		return err
	}
	if part.resident != nil {
		part.resident.transform = world
	}
	return nil
}

type currentPlacement struct {
	root, node nodeRef
	mesh       *C.x5_unit_mesh
	words      [12]uint32
	immutable  bool
}

func (part *spatialPart) hasUnitPlacement() bool {
	return part.renderLayer == plotUnitLayer && part.placement.immutable && (part.resident != nil || part.retainedProgramMesh) &&
		part.node != nil && part.mesh != nil && part.placement.node == part.node && part.placement.mesh == part.mesh
}

func (part *spatialPart) nextPlacement(matrix [12]float32, root nodeRef) (currentPlacement, bool) {
	if !silvestris.X2() || root == nil || part.node == nil || part.mesh == nil ||
		part.currentParticle != nil || part.currentGenerated != nil {
		return currentPlacement{}, false
	}
	value := currentPlacement{
		root: root, node: part.node, mesh: part.mesh,
		words:     *(*[12]uint32)(unsafe.Pointer(&matrix)),
		immutable: part.resident != nil || part.retainedProgramMesh,
	}
	return value, !part.poseMoving && part.placement == value
}

func (w *Window) publishCurrentNativeTransform(part *spatialPart, matrix [12]float32, root nodeRef) error {
	if w == nil || part == nil {
		return errors.New("CURRENT transform has no native owner or part")
	}
	next, hit := part.nextPlacement(matrix, root)
	if hit {
		return nil
	}
	part.poseMoving = false
	part.placement = currentPlacement{}
	buf := w.borrowSceneCall("", 0)
	defer w.releaseSceneCall(buf)
	buf.matrix = matrix
	values := (*C.float)(unsafe.Pointer(&buf.matrix[0]))
	var ok C.int
	if part.resident == nil && !part.retainedProgramMesh {
		ok = C.x5_unit_mesh_dynamic_transform(part.mesh, unsafe.Pointer(part.node), values, &buf.failure)
	} else {
		ok = C.x5_unit_mesh_transform(part.mesh, unsafe.Pointer(part.node), values, &buf.failure)
	}
	if ok == 0 {
		return errors.New(C.GoString(&buf.failure.text[0]))
	}
	part.placement = next
	return nil
}
