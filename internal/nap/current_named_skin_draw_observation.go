// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/silvestris"
)

type CurrentNamedSkinDrawObservation struct {
	currentDrawObservation
	shader             *CurrentGeometryShader
	shaderErr          error
	shaderReceiver     SkinShaderReceiver
	shaderReceiverErr  error
	skinHandle         *CurrentSkinInstance
	skinBorrow         CurrentSkinRendererBorrow
	skinErr            error
	partition          currentSkinPartitionDrawObservation
	partitionErr       error
	partitionBorrow    CurrentSkinRendererBorrow
	partitionBorrowErr error
	partitions         CurrentSkinPartitionView
	partitionsErr      error
	cache              *currentSkinCache
	palette            currentSkinPaletteFrozenOperands
	bound              lsystem.SceneBound
	boundErr           error
	softwareErr        error
}

func (s *CurrentTree) CaptureCurrentNamedSkinDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentNamedSkinDrawObservation, error) {
	skinDraw := currentDrawFamilyCapture{skin: true, named: true}
	row, err := s.captureCurrentDefaultDraw(item, eye, basis, &skinDraw)
	if err != nil {
		return nil, err
	}
	return s.captureNamedSkinDrawObservation(row, item, &skinDraw), nil
}

func (s *CurrentTree) captureNamedSkinDrawObservation(row currentDrawObservation, item CurrentDrawObject,
	skinDraw *currentDrawFamilyCapture) *CurrentNamedSkinDrawObservation {
	out := &CurrentNamedSkinDrawObservation{
		currentDrawObservation: row, shader: skinDraw.shader, shaderErr: skinDraw.shaderErr,
	}
	out.shape.currentShader = skinDraw.shapeShader
	if skinDraw.shapeShaderState != nil {
		out.shape.currentShaderState = snapshotCurrentShaderState(skinDraw.shapeShaderState)
	}

	out.shaderReceiver, out.shaderReceiverErr = s.currentSkinShaderReceiver(s.nodes[item.Object].shader)
	if state, ok := out.shaderReceiver.(*currentShaderState); ok {
		if state == skinDraw.shapeShaderState {
			out.shaderReceiver = out.shape.currentShaderState
		} else {
			out.shaderReceiver = snapshotCurrentShaderState(state)
		}
	}
	handle := s.nodes[item.Object].skin
	if handle == nil {
		none := unsupportedCurrent("named draw reached a Skin operand with NULL B8")
		out.skinErr, out.partitionBorrowErr, out.partitionErr, out.partitionsErr, out.softwareErr = none, none, none, none, none
		out.bound, out.boundErr = s.Bound(item.Object)
		s.captureShaderRoleRow(&out.currentDrawObservation)
		return out
	}
	state := s.skins[handle]
	out.skinHandle, out.cache = handle, state.cache
	out.skinBorrow, out.skinErr = s.SkinRendererBorrow(handle)
	out.partitionBorrow, out.partitionBorrowErr = s.SkinPartitionRendererBorrow(handle)
	out.partition, out.partitionErr = currentSkinPartitionForDraw(handle, state)
	out.partitions, out.partitionsErr = s.SkinPartition(handle)
	if out.partitionsErr == nil {
		memo := currentSkinSnapshot{partitionCopies: make(map[*currentSkinPartition]*currentSkinPartition, 1)}
		out.partitions.partition = memo.partition(out.partitions.partition)
	}
	out.palette = captureCurrentSkinPaletteOperands(state)
	if silvestris.X2() && out.worldErr == nil && out.skinErr == nil && out.partitionsErr == nil {
		out.palette.projectRows3(&out.world)
	}
	_, out.softwareErr = s.currentSkin(handle)
	out.bound, out.boundErr = s.Bound(item.Object)
	s.captureShaderRoleRow(&out.currentDrawObservation)
	return out
}

func (o *CurrentNamedSkinDrawObservation) GeometryShader() (*CurrentGeometryShader, error) {
	return o.shader, o.shaderErr
}

func (o *CurrentNamedSkinDrawObservation) GeometryShaderSelection() (CurrentShaderSelection, bool, error) {
	if o == nil {
		return CurrentShaderSelection{}, false, errors.New("named Skin shader selection requires its reached observation")
	}
	if o.shaderErr != nil {
		return CurrentShaderSelection{}, false, o.shaderErr
	}
	if o.shader == nil || o.shader.descriptor {
		return CurrentShaderSelection{}, false, nil
	}
	if o.shaderReceiverErr != nil {
		return CurrentShaderSelection{}, false, o.shaderReceiverErr
	}
	state, ok := o.shaderReceiver.(*currentShaderState)
	if !ok || state == nil || state.identity != o.shader {
		return CurrentShaderSelection{}, false, unsupportedCurrent("derived Geometry shader has no physical state in this CURRENT bank")
	}
	return state.selection(), true, nil
}

func (o *CurrentNamedSkinDrawObservation) SkinInstance() *CurrentSkinInstance { return o.skinHandle }
func (o *CurrentNamedSkinDrawObservation) SkinRendererBorrow() (CurrentSkinRendererBorrow, error) {
	return o.skinBorrow, o.skinErr
}

func (o *CurrentNamedSkinDrawObservation) SkinPartitionRendererBorrow() (CurrentSkinRendererBorrow, error) {
	return o.partitionBorrow, o.partitionBorrowErr
}

func (o *CurrentNamedSkinDrawObservation) CurrentSkinHardwareWithCapabilities(capabilities func() (SkinRendererCapabilities, error), program SkinShaderReceiver) (bool, error) {
	if o == nil || o.shape.currentData == nil {
		return false, errors.New("Skin draw capability lacks physical GeometryData")
	}
	return currentSkinHardwareQuery(o.shape.currentData, func() (currentSkinPartitionDrawObservation, error) {
		return o.partition, o.partitionErr
	}, func() (bool, error) {
		if capabilities == nil {
			return false, errors.New("Skin draw lacks its actual renderer capability receiver")
		}
		caps, err := capabilities()
		if err != nil {
			return false, err
		}
		return SkinHardwareCapability(caps, func() (SkinShaderReceiver, error) {
			if program != nil {
				return program, nil
			}
			return o.shaderReceiver, o.shaderReceiverErr
		})
	})
}

func (o *CurrentNamedSkinDrawObservation) SkinPartition() (CurrentSkinPartitionView, error) {
	if o.partitionsErr != nil {
		return CurrentSkinPartitionView{}, o.partitionsErr
	}
	if err := o.partitions.Admit(); err != nil {
		return CurrentSkinPartitionView{}, err
	}
	return o.partitions, nil
}

func (o *CurrentNamedSkinDrawObservation) PrepareSkinPalette(renderer SkinPaletteRenderer, request *SkinPaletteRequest) (SkinPaletteView, error) {
	if o == nil {
		return SkinPaletteView{}, errors.New("Skin palette handle is outside the applied owner's bank")
	}
	if o.skinErr != nil {
		return SkinPaletteView{}, o.skinErr
	}
	return prepareCurrentSkinPalette(o.skinBorrow, o.cache, &o.palette, renderer, request)
}

func (o *CurrentNamedSkinDrawObservation) Bound() (lsystem.SceneBound, error) {
	return o.bound, o.boundErr
}

func (o *CurrentNamedSkinDrawObservation) shaderRoleRow() *currentDrawObservation {
	if o == nil {
		return nil
	}
	return &o.currentDrawObservation
}
