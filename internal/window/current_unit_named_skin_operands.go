//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type currentUnitNamedSkinOperands interface {
	GeometrySkin() (*nap.CurrentSkinInstance, error)
	DrawWorld() (lsystem.DefinitionTransform, error)
	CurrentSkinHardwareWithCapabilities(func() (nap.SkinRendererCapabilities, error), nap.SkinShaderReceiver) (bool, error)
	SkinPartition(*nap.CurrentSkinInstance) (nap.CurrentSkinPartitionView, error)
	PrepareSkinPalette(*nap.CurrentSkinInstance, nap.SkinPaletteRenderer, *nap.SkinPaletteRequest) (nap.SkinPaletteView, error)
	Bound() (lsystem.SceneBound, error)
	GlossInverseView() ([16]uint32, error)
	ShaderParameterSnapshot(*nap.CurrentShaderTechnique, int, *nap.CurrentShaderParameterObservation) (nap.CurrentShaderParameterSnapshot, error)
	ApplyObservedGlobalVector(*nap.CurrentShaderTechnique, int, *nap.CurrentShaderGlobalObservation) error
	ApplyGlobalMatrix(*nap.CurrentShaderTechnique, int) error
}

type currentUnitNamedGlobalMatrixReceiver struct {
	*nap.CurrentShaderTechnique
	operands currentUnitNamedSkinOperands
}

func (r currentUnitNamedGlobalMatrixReceiver) ApplyGlobalMatrix(index int) error {
	return r.operands.ApplyGlobalMatrix(r.CurrentShaderTechnique, index)
}

type currentUnitNamedSkinTreeOperands struct {
	tree  *nap.CurrentTree
	pose  *nap.Pose
	shape *nap.RestShape
}

func (v currentUnitNamedSkinTreeOperands) GeometrySkin() (*nap.CurrentSkinInstance, error) {
	return v.tree.GeometrySkin(int(v.shape.Object))
}
func (v currentUnitNamedSkinTreeOperands) DrawWorld() (lsystem.DefinitionTransform, error) {
	return v.pose.CurrentDrawWorld(v.shape.Object)
}
func (v currentUnitNamedSkinTreeOperands) CurrentSkinHardwareWithCapabilities(capabilities func() (nap.SkinRendererCapabilities, error), program nap.SkinShaderReceiver) (bool, error) {
	return v.pose.CurrentSkinHardwareWithCapabilities(v.shape.Object, capabilities, program)
}
func (v currentUnitNamedSkinTreeOperands) SkinPartition(handle *nap.CurrentSkinInstance) (nap.CurrentSkinPartitionView, error) {
	return v.tree.SkinPartition(handle)
}
func (v currentUnitNamedSkinTreeOperands) PrepareSkinPalette(handle *nap.CurrentSkinInstance, renderer nap.SkinPaletteRenderer, request *nap.SkinPaletteRequest) (nap.SkinPaletteView, error) {
	return v.tree.PrepareSkinPalette(handle, renderer, request)
}
func (v currentUnitNamedSkinTreeOperands) Bound() (lsystem.SceneBound, error) {
	return v.tree.Bound(int(v.shape.Object))
}
func (v currentUnitNamedSkinTreeOperands) GlossInverseView() ([16]uint32, error) {
	return currentUnitGlossInverseView(v.pose)
}
func (v currentUnitNamedSkinTreeOperands) ShaderParameterSnapshot(technique *nap.CurrentShaderTechnique, index int, legacy *nap.CurrentShaderParameterObservation) (nap.CurrentShaderParameterSnapshot, error) {
	return legacy.ParameterSnapshot(v.pose, int(v.shape.Object), technique, index)
}
func (v currentUnitNamedSkinTreeOperands) ApplyObservedGlobalVector(technique *nap.CurrentShaderTechnique, index int, legacy *nap.CurrentShaderGlobalObservation) error {
	return technique.ApplyObservedGlobalVector(index, legacy, v.pose)
}

func (v currentUnitNamedSkinTreeOperands) ApplyGlobalMatrix(technique *nap.CurrentShaderTechnique, index int) error {
	return technique.ApplyGlobalMatrix(index)
}

type currentUnitNamedSkinObservationOperands struct {
	row    *nap.CurrentNamedSkinDrawObservation
	camera presentation.WorldFrame
}

func (v currentUnitNamedSkinObservationOperands) GeometrySkin() (*nap.CurrentSkinInstance, error) {

	return v.row.SkinInstance(), nil
}
func (v currentUnitNamedSkinObservationOperands) DrawWorld() (lsystem.DefinitionTransform, error) {
	return v.row.DrawWorld()
}
func (v currentUnitNamedSkinObservationOperands) CurrentSkinHardwareWithCapabilities(capabilities func() (nap.SkinRendererCapabilities, error), program nap.SkinShaderReceiver) (bool, error) {
	return v.row.CurrentSkinHardwareWithCapabilities(capabilities, program)
}
func (v currentUnitNamedSkinObservationOperands) SkinPartition(_ *nap.CurrentSkinInstance) (nap.CurrentSkinPartitionView, error) {
	return v.row.SkinPartition()
}
func (v currentUnitNamedSkinObservationOperands) PrepareSkinPalette(_ *nap.CurrentSkinInstance, renderer nap.SkinPaletteRenderer, request *nap.SkinPaletteRequest) (nap.SkinPaletteView, error) {

	return v.row.PrepareSkinPalette(renderer, request)
}
func (v currentUnitNamedSkinObservationOperands) Bound() (lsystem.SceneBound, error) {
	return v.row.Bound()
}

func (v currentUnitNamedSkinObservationOperands) GlossInverseView() ([16]uint32, error) {

	if pc24.ReadMXCSR()&0xffc0 != 0x1f80 {
		return [16]uint32{}, &nap.UnsupportedCurrent{Operation: "Gloss INVVIEW SSE candidate requires RN/masked/noDAZ/noFTZ on the owning Window thread"}
	}
	eye := [3]float32{float32(v.camera.Eye[0]), float32(v.camera.Eye[1]), float32(v.camera.Eye[2])}
	var basis [9]float32
	for column, vector := range [3][3]float64{v.camera.Forward, v.camera.Up, v.camera.Right} {
		for row := range 3 {
			basis[3*row+column] = float32(vector[row])
		}
	}
	return currentUnitGlossInverseViewValues(eye, basis)
}
func (v currentUnitNamedSkinObservationOperands) ShaderParameterSnapshot(technique *nap.CurrentShaderTechnique, index int, _ *nap.CurrentShaderParameterObservation) (nap.CurrentShaderParameterSnapshot, error) {
	return v.row.ShaderParameterSnapshot(technique, index)
}
func (v currentUnitNamedSkinObservationOperands) ApplyObservedGlobalVector(technique *nap.CurrentShaderTechnique, index int, _ *nap.CurrentShaderGlobalObservation) error {
	return v.row.ApplyObservedGlobalVector(technique, index)
}

func (v currentUnitNamedSkinObservationOperands) ApplyGlobalMatrix(technique *nap.CurrentShaderTechnique, index int) error {
	return v.row.ApplyObservedGlobalMatrix(technique, index)
}
