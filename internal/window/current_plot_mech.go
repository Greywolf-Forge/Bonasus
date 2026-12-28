//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

func plotSourceTextureReader(sh *nap.RestShape) (int, error) {
	if selected, ok := sh.CurrentShaderSelection(); ok {
		if isCurrentMechNonShader(selected.Technique) && movingMap(sh, 6) {
			return 6, nil
		}
		if isCurrentFlag(selected.Technique) && movingMap(sh, 0) {
			return 0, nil
		}
		return -1, nil
	}
	return plotRigidTextureReader(sh)
}

func plotFixedMechDecal(sh *nap.RestShape) (nap.NIFMatrix3Raw, bool, error) {
	if sh.Texturing == nil || len(sh.Texturing.Textures) <= 6 {
		return nap.NIFMatrix3Raw{}, false, nil
	}
	decal := &sh.Texturing.Textures[6]
	if !decal.Enabled || !decal.HasTransform {
		return nap.NIFMatrix3Raw{}, false, nil
	}
	m, err := decal.Transform.ReadCurrentTextureMatrix()
	return m, true, err
}

func (c currentDrawContext) appendPlotFixedMech(pass *currentUnitDrawPass, operands currentUnitNamedSkinOperands, item nap.CurrentDrawObject, key currentUnitGeometry, class int32, selection nap.CurrentShaderSelection) error {
	var row *nap.CurrentNamedSkinDrawObservation
	switch v := operands.(type) {
	case currentUnitNamedSkinTreeOperands:
		if v.pose.Viewpoint == nil || v.pose.CameraBasis == nil {
			return errors.New("map fixed Skin lost its camera")
		}
		if plot := pass.plotScene; plot != nil {
			if plot.released || plot.parent != v.tree {
				return errors.New("Plot fixed Skin lost its current execution")
			}
			source, err := plot.parentExecution.CapturePlotSourceDrawWithReader(plot.source.Parent, v.tree, item, *v.pose.Viewpoint, *v.pose.CameraBasis, plotSourceTextureReader)
			if err != nil {
				return err
			}
			row = source.NamedSkin()
			break
		}
		var err error
		if row, err = v.tree.CaptureCurrentNamedSkinDraw(item, *v.pose.Viewpoint, *v.pose.CameraBasis); err != nil {
			return err
		}
	case currentUnitNamedSkinObservationOperands:
		if pass.target == nil || !pass.context.waterPlot || pass.context.window != c.window {
			return errors.New("Plot fixed Skin lost the clipped target")
		}
		row = v.row
		c = pass.context
	}
	if row == nil || row.Occurrence() != item || row.ImportIdentity().IsNull() {
		return errors.New("Plot fixed Skin changed its physical occurrence")
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	sh := row.Shape()
	actual, ok, err := row.GeometryShaderSelection()
	if err != nil {
		return err
	}
	if !ok || actual != selection {
		return errors.New("Plot fixed Skin changed its selected effect")
	}
	params, err := c.mapFixedMech(item, &sh, selection)
	if err != nil {
		return err
	}
	if row.SkinInstance() == nil {
		c.mapObject, c.unitParent = true, c.parent
		return c.appendRigidMechPart(pass, row, item, &sh, class, params.read)
	}
	_, err = c.appendFixedMechSkin(pass, row, key, class, ordinarySceneLayer, params.read)
	return err
}

func (c currentDrawContext) mapFixedMech(item nap.CurrentDrawObject, sh *nap.RestShape, selection nap.CurrentShaderSelection) (*immediateMechParameters, error) {
	profile, err := currentMechNonShaderSelection(selection)
	if err != nil {
		return nil, err
	}
	pool, err := c.window.SharedGeometryResidency()
	if err != nil {
		return nil, err
	}
	if err = pool.checkShaderTechniqueOwner(selection.Technique); err != nil {
		return nil, err
	}
	if err = c.window.writeCurrentFogPropertyOff(sh); err != nil {
		return nil, err
	}
	if err = pool.retainCurrentMechNonShader(item.Source, sh.Shader, profile, sh.Raster.Depth, sh.Raster.Stencil, sh.Alpha); err != nil {
		return nil, err
	}
	params := &immediateMechParameters{technique: selection.Technique}
	return params, applyCurrentMechNonShaderPrefix(selection.Technique, params.capture, func() (nap.NIFMatrix3Raw, bool, error) { return plotFixedMechDecal(sh) })
}

func (c currentDrawContext) appendMapRigidMech(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, selection nap.CurrentShaderSelection, class int32) error {
	if err := pass.prepareMapDecal(pose, item, shape); err != nil {
		return err
	}
	params, err := c.mapFixedMech(item, shape, selection)
	if err != nil {
		return err
	}
	c.mapObject, c.unitParent = true, c.parent
	return c.appendRigidMechPart(pass, treeNamedRow{tree: tree, pose: pose, object: item.Object}, item, shape, class, params.read)
}

func (pass *currentUnitDrawPass) prepareMapDecal(pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape) error {
	return pass.prepareMapTexture(pose, item, shape, 6)
}

func (pass *currentUnitDrawPass) prepareMapTexture(pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, slot int) error {
	if !movingMap(shape, slot) {
		return nil
	}
	if pass.prepareTexture == nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary selected texture transform requires its actual owning getter"}
	}
	if err := pass.prepareTexture(item.View, item.Object, slot); err != nil {
		return err
	}
	return pose.ObserveShaderDraw()
}

func (c currentDrawContext) mapMech(pass *currentUnitDrawPass, operands currentUnitNamedSkinOperands, item nap.CurrentDrawObject, shape *nap.RestShape, program *currentUnitProgram) (currentUnitNamedSkinOperands, error) {
	if pass.mechLight == nil {
		return nil, &nap.UnsupportedCurrent{Operation: "Mech map object requires the application's Mech light"}
	}
	camera := pass.mapCamera
	switch v := operands.(type) {
	case currentUnitNamedSkinObservationOperands:
		camera = v.camera
	case currentUnitNamedSkinTreeOperands:
		if err := pass.prepareMapDecal(v.pose, item, shape); err != nil {
			return nil, err
		}
	}
	w, profile := c.window, program.rawSkin
	if err := w.writeCurrentFogPropertyOff(shape); err != nil {
		return nil, err
	}
	if err := requireCurrentUnitMechSamplerSRGB(profile.gloss, w.requireCurrentSamplerSRGB); err != nil {
		return nil, err
	}
	input := &immediateMechOperands{currentUnitNamedSkinOperands: operands, immediateMechParameters: immediateMechParameters{technique: profile.selection.Technique}}
	err := applyCurrentMechShaderPrefix(profile.gloss, input.technique, input.capture, func() ([16]uint32, error) {
		state, err := program.pool.currentShaderCameraState()
		if err != nil {
			return [16]uint32{}, err
		}
		return currentUnitViewProjection(camera.CurrentShaderDrawCamera(), state)
	}, operands.GlossInverseView, func() (nap.NIFMatrix3Raw, bool, error) { return plotFixedMechDecal(shape) })
	return input, err
}
