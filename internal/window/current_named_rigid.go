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

	"bonasusx5/internal/nap"
)

func (c currentDrawContext) bindCurrentNamedRigid(tree *nap.CurrentTree, pose *nap.Pose, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram, class int32) error {
	if c.window == nil || tree == nil || pose == nil || shape == nil || part == nil ||
		program == nil || (program.flag == nil && program.mechFixed == nil) || part.currentProgram != program {
		return errors.New("named rigid draw lacks its actual CURRENT/program owner")
	}
	if err := program.check(); err != nil {
		return err
	}
	pool := program.pool
	if pool.w != c.window {
		return errors.New("named rigid program belongs to another Window")
	}
	member := false
	for i := range pose.Shapes {
		if &pose.Shapes[i] == shape {
			member = true
			break
		}
	}
	if !member {
		return errors.New("named rigid shape is not the reached pose member")
	}
	shader, err := tree.GeometryShader(int(shape.Object))
	if err != nil {
		return err
	}
	if shader == nil || shader != shape.CurrentShader() {
		return errors.New("named rigid draw lost its physical BC identity")
	}
	skin, err := tree.GeometrySkin(int(shape.Object))
	if err != nil {
		return err
	}
	if skin != nil || shape.Bones != 0 {
		return &nap.UnsupportedCurrent{Operation: "named rigid draw requires the actual NULL B8 receiver"}
	}
	selection, selected, err := tree.GeometryShaderSelection(int(shape.Object))
	if err != nil {
		return err
	}
	if !selected || selection != program.rigidSelection() || (program.mechFixed == nil && selection.Palette != (nap.CurrentShaderPalette{})) {
		return errors.New("named rigid draw changed its actual shader selection")
	}
	data, err := tree.GeometryData(int(shape.Object))
	if err != nil {
		return err
	}
	if data != shape.CurrentGeometryData() {
		return errors.New("named rigid draw changed its captured physical Data")
	}
	return c.bindNamedRow(treeNamedRow{tree: tree, pose: pose, object: int(shape.Object)}, c.unitParent, shape, part, program, class)
}

func (c currentDrawContext) bindCurrentNamedRigidResident(parent nodeRef, shape *nap.RestShape, part *spatialPart, program *currentUnitProgram,
	selection nap.CurrentShaderSelection, resident *residentGeometry, world [12]float64,
	class int32) error {
	if c.window == nil || parent == nil || shape == nil || part == nil || program == nil || part.currentProgram != program {
		return errors.New("named rigid bind lost its existing part/program owner")
	}
	if err := program.check(); err != nil {
		return err
	}
	pool := program.pool
	if pool.w != c.window || resident == nil || resident.pool != pool || resident.native == nil || !resident.GeometryReady() {
		return unboundCurrentSymbol("named rigid bind requires its ready physical SOURCE Data lease")
	}
	if resident.vertices != int(shape.Data.VertexCount) || len(shape.Data.TriangleIndices)%3 != 0 {
		return errors.New("named rigid bind changed its SOURCE layout metadata")
	}

	if err := pool.setCurrentUnitVertexProcessing(selection.SoftwareVertexProcessingRequested); err != nil {
		return err
	}
	if program.symbol != nil {
		if selection != program.symbol.selection || selection.Declaration != nil || selection.Palette != (nap.CurrentShaderPalette{}) {
			return unboundCurrentSymbol("fixed-function draw lost its NULL declaration/selection")
		}
		if resident.uvSets != 3 {
			return unboundCurrentSymbol("COUNT2 stages require the actual SOURCE TEXCOORD0/1/2 carrier")
		}
	} else if program.mechFixed != nil {
		if selection != program.mechFixed.selection || selection.Declaration != nil || !currentMechFixedPalette(selection.Palette) {
			return unboundCurrentMechNonShader("fixed-function draw lost its NULL declaration/selection")
		}
		if resident.uvSets < 1 {
			return unboundCurrentMechNonShader("requires actual SOURCE TEXCOORD0 for both stages")
		}
	} else {

		bindings := make([]CurrentVertexBinding, 0, 3)
		for _, element := range selection.Declaration.Elements() {
			var slot uint32
			switch element.Usage {
			case 0:
				slot = 0
			case 3:
				slot = 6
			case 5:
				slot = 4
			case 6:
				slot = 8
			case 7:
				slot = 7
			case 10:
				slot = 9
			default:
				return &nap.UnsupportedCurrent{Operation: "named rigid declaration has no qualified SOURCE carrier"}
			}
			if element.UsageIndex != 0 {
				return &nap.UnsupportedCurrent{Operation: "named rigid declaration requires its actual index0 streams"}
			}
			bindings = append(bindings, CurrentVertexBinding{Usage: element.Usage, UsageIndex: element.UsageIndex, ArraySlot: slot})
		}
		if err := pool.ValidateCurrentVertexDeclaration(resident, selection.Declaration, bindings); err != nil {
			return err
		}
	}

	if part.resident != nil || part.currentParticle != nil || part.mesh != nil && !part.retainedProgramMesh {
		return errors.New("named rigid part belongs to another vertex receiver")
	}
	part.renderLayer, part.bodyClass, part.deferAlpha = plotUnitLayer, int(class), c.deferAlpha
	if c.privateCamera != nil || c.privateModel != nil || c.mapObject {
		part.renderLayer = ordinarySceneLayer
	}
	if part.mesh == nil {
		if err := program.texture.checkUpload(); err != nil {
			return err
		}
		if err := program.prepareSelectedBind(selection.Technique); err != nil {
			return err
		}
		s := scene{w: c.window}
		part.node = s.add(parent, "MeshInstance3D")
		s.set(part.node, "set_layer_mask", s.w.unitLayer(part.renderLayer))
		s.set(part.node, "set_visible", false)
		part.visible = false
		if s.err != nil {
			return s.err
		}
		target, err := c.window.prepareSpatialPartTarget(part, c.target)
		if err != nil {
			return err
		}
		var material unsafe.Pointer
		var failure C.x5_win_error
		c.window.untrackedLightWrite("named rigid material publication is outside the tracked CURRENT light bind")
		part.mesh = C.x5_unit_mesh_data_bind_program(resident.native, unsafe.Pointer(part.node), unsafe.Pointer(target), program.texture.ref, program.native, &material, &failure)
		if part.mesh == nil {
			return errors.New(C.GoString(&failure.text[0]))
		}
		part.retainedProgramMesh = true
		part.material = nodeRef(material)
	}
	if part.displayTarget != c.target || !resident.sameNativeData(part) || !program.same(part) {
		return errors.New("named rigid draw replaced its actual Data/Shader lease")
	}
	c.window.untrackedLightWrite("named rigid material publication is outside the tracked CURRENT light bind")
	s := scene{w: c.window}
	s.set(part.node, "set_visible", false)
	part.visible = false
	s.set(part.material, "set_render_priority", worldBodyPriorityMode(shape, part.bodyClass, part.deferAlpha))
	if s.err != nil {
		return s.err
	}

	if c.legacyMap == nil {
		return c.publishTransform(part, world)
	}
	matrix, err := c.space.matrix(world)
	if err != nil {
		return err
	}
	return c.window.publishCurrentNativeTransform(part, matrix, parent)
}
