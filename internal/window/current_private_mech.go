//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
)

type immediateMechOperands struct {
	currentUnitNamedSkinOperands
	immediateMechParameters
}

type immediateMechParameters struct {
	technique *nap.CurrentShaderTechnique
	prefix    [9]nap.CurrentShaderParameterSnapshot
}

func (v *immediateMechParameters) capture(index int) error {
	if index < 6 || index > 14 || v.prefix[index-6].Words != nil {
		return errors.New("synchronous Mech reached an invalid or repeated descriptor")
	}
	value, err := v.technique.ParameterSnapshot(index)
	if err != nil {
		return err
	}
	v.prefix[index-6] = value
	return nil
}

func (v *immediateMechOperands) ShaderParameterSnapshot(technique *nap.CurrentShaderTechnique, index int, legacy *nap.CurrentShaderParameterObservation) (nap.CurrentShaderParameterSnapshot, error) {
	if legacy != nil {
		return nap.CurrentShaderParameterSnapshot{}, errors.New("synchronous Mech cannot read a WORLD snapshot")
	}
	return v.read(technique, index)
}

func (v *immediateMechParameters) read(technique *nap.CurrentShaderTechnique, index int) (nap.CurrentShaderParameterSnapshot, error) {
	if technique != v.technique || index < 6 || index > 14 || v.prefix[index-6].Words == nil {
		return nap.CurrentShaderParameterSnapshot{}, errors.New("synchronous Mech did not capture this technique and parameter")
	}
	return v.prefix[index-6], nil
}

func (v *immediateMechOperands) ApplyObservedGlobalVector(technique *nap.CurrentShaderTechnique, index int, legacy *nap.CurrentShaderGlobalObservation) error {
	if technique != v.technique || legacy != nil || index != 13 {
		return errors.New("synchronous Mech lost its team GLOBAL descriptor")
	}
	return technique.ApplyGlobalVector(index)
}

func (c currentDrawContext) privateMechProgram(item nap.CurrentDrawObject, selection nap.CurrentShaderSelection, operands currentUnitNamedSkinOperands) (*currentUnitProgram, *immediateMechOperands, error) {
	tree, ok := operands.(currentUnitNamedSkinTreeOperands)
	fixed := isCurrentMechNonShader(selection.Technique)
	if !ok || tree.tree == nil || c.privateModel == nil || !fixed && c.privateModel.MechLight == nil {
		return nil, nil, errors.New("private Mech requires the selected scene and its lighting inputs")
	}
	pool, err := c.window.SharedGeometryResidency()
	if err != nil {
		return nil, nil, err
	}
	input := &immediateMechOperands{currentUnitNamedSkinOperands: tree, immediateMechParameters: immediateMechParameters{technique: selection.Technique}}
	var program *currentUnitProgram
	err = tree.tree.WithCurrentSourceDrawMaterial(item, func(material nap.CurrentSourceDrawMaterial) error {
		return material.WithGeometryTextureExecution(func(execution nap.CurrentGeometryTextureExecution) error {
			actual, selected, err := execution.Selection()
			if err != nil {
				return err
			}
			if !selected || actual != selection {
				return errors.New("private Mech changed its physical shader selection")
			}
			if fixed {
				return pool.applyCurrentMechNonShader(item, execution, actual, input.capture)
			}
			program, err = pool.prepareCurrentMechShader(item, execution, actual, c.privateModel.Camera, input.capture)
			return err
		})
	})
	if err != nil {
		return nil, nil, err
	}
	return program, input, nil
}

func (c currentDrawContext) appendPrivateFixedMech(pass *currentUnitDrawPass, tree *nap.CurrentTree, item nap.CurrentDrawObject, input *immediateMechOperands, key currentUnitGeometry, class int32) error {
	view := c.privateModel.Camera
	eye := nap.NIFVec3{X: view.Eye[0], Y: view.Eye[1], Z: view.Eye[2]}
	row, err := tree.CaptureCurrentNamedSkinDraw(item, eye, nap.NIFMatrix3Raw(view.Basis))
	if err != nil {
		return err
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	_, err = c.appendFixedMechSkin(pass, row, key, class, ordinarySceneLayer, input.read)
	return err
}

func (c currentDrawContext) appendPrivateRigidMech(pass *currentUnitDrawPass, tree *nap.CurrentTree, pose *nap.Pose, item nap.CurrentDrawObject, shape *nap.RestShape, selection nap.CurrentShaderSelection, class int32) error {
	if pass.sourceCapture == nil || shape.CurrentShader() == nil || shape.Bones != 0 {
		return unboundCurrentMechNonShader("rigid preview needs ordered capture and selected BC without Skin")
	}
	_, input, err := c.privateMechProgram(item, selection, currentUnitNamedSkinTreeOperands{tree: tree, pose: pose, shape: shape})
	if err != nil {
		return err
	}
	return c.appendRigidMechPart(pass, treeNamedRow{tree: tree, pose: pose, object: item.Object}, item, shape, class, input.read)
}

func (c currentDrawContext) appendRigidMechPart(pass *currentUnitDrawPass, row namedRow, item nap.CurrentDrawObject, shape *nap.RestShape, class int32,
	read func(*nap.CurrentShaderTechnique, int) (nap.CurrentShaderParameterSnapshot, error)) error {
	w := c.window
	return w.appendCurrentRigidPart(pass, item, shape, func(_ *nap.RestShape, part *spatialPart) (cachedTexture, error) {
		previous := part.currentProgram.currentMaterialBase()
		program, err := w.selectCurrentMechNonShaderDrawProgram(item.Source, shape, previous)
		if err != nil {
			return cachedTexture{}, err
		}
		if previous != program {
			w.releaseCurrentPart(part)
			if c.sourceClip != nil {
				if program, err = program.sourceClipProgram(*c.sourceClip); err != nil {
					return cachedTexture{}, err
				}
			}
			part.currentProgram = program
		}
		program = part.currentProgram
		if err = c.bindNamedRow(row, c.unitParent, shape, part, program, class); err != nil {
			return cachedTexture{}, err
		}
		if err = w.publishFixedMech(&pass.report, shape, part, program, read); err != nil {
			return cachedTexture{}, err
		}
		s := scene{w: w}
		s.set(part.node, "set_visible", true)
		if s.err != nil {
			return cachedTexture{}, s.err
		}
		part.visible = true
		return part.currentProgram.texture, nil
	})
}
