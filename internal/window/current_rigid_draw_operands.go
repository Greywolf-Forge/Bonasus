//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

type currentRigidDrawOperands interface {
	EffectState() (nap.CurrentEffectStateIdentity, error)
	Environment() (*nap.CurrentEffectObservation, error)
	ProjectedEffects() ([]*nap.CurrentEffectObservation, error)
	LightScope() (nap.CurrentLightScope, error)
	LightBindings() ([]nap.CurrentBoundLight, error)
	DrawTransform() ([12]float64, error)
	DrawWorld() (lsystem.DefinitionTransform, error)
}

var _ currentRigidDrawOperands = (*nap.CurrentRigidDrawObservation)(nil)

type currentSkinCPUDrawOperands interface {
	currentRigidDrawOperands
	CurrentSkinHardwareWithCapabilities(func() (nap.SkinRendererCapabilities, error), nap.SkinShaderReceiver) (bool, error)
	PrepareSkinCPUStream(nap.SkinCPUStreamRenderer, *nap.SkinCPUProjection) (nap.SkinCPUStreamResident, error)
}

var _ currentSkinCPUDrawOperands = (*nap.CurrentSkinCPUDrawObservation)(nil)

type currentRigidTreeOperands struct {
	tree   *nap.CurrentTree
	pose   *nap.Pose
	object int
}

func (v currentRigidTreeOperands) EffectState() (nap.CurrentEffectStateIdentity, error) {
	return v.tree.CurrentEffectState(int(v.object))
}
func (v currentRigidTreeOperands) Environment() (*nap.CurrentEffectObservation, error) {
	return v.tree.CurrentEnvironmentEffectObservation(int(v.object))
}
func (v currentRigidTreeOperands) ProjectedEffects() ([]*nap.CurrentEffectObservation, error) {
	return v.tree.CurrentProjectedEffectObservations(int(v.object))
}
func (v currentRigidTreeOperands) LightScope() (nap.CurrentLightScope, error) {
	return v.tree.LightScope(int(v.object))
}
func (v currentRigidTreeOperands) LightBindings() ([]nap.CurrentBoundLight, error) {
	return v.tree.CurrentLightBindings(int(v.object))
}
func (v currentRigidTreeOperands) DrawTransform() ([12]float64, error) {
	return v.pose.CurrentDrawTransform(uint32(v.object))
}
func (v currentRigidTreeOperands) DrawWorld() (lsystem.DefinitionTransform, error) {
	return v.pose.CurrentDrawWorld(uint32(v.object))
}

type currentSkinTreeOperands struct {
	currentRigidTreeOperands
	streamObject int
}

func (v currentSkinTreeOperands) CurrentSkinHardwareWithCapabilities(capabilities func() (nap.SkinRendererCapabilities, error), program nap.SkinShaderReceiver) (bool, error) {
	return v.pose.CurrentSkinHardwareWithCapabilities(uint32(v.object), capabilities, program)
}

func (v currentSkinTreeOperands) PrepareSkinCPUStream(renderer nap.SkinCPUStreamRenderer, profile *nap.SkinCPUProjection) (nap.SkinCPUStreamResident, error) {
	return v.tree.PrepareSkinCPUStream(v.streamObject, renderer, profile)
}

type currentSunDrawOperands interface {
	LightScope() (nap.CurrentLightScope, error)
	LightBindings() ([]nap.CurrentBoundLight, error)
}

func currentOrdinarySunOperands(v currentSunDrawOperands, expected nap.CurrentEffectProvenance) (nap.CurrentBoundLight, error) {
	lights, err := currentOrdinaryLightOperands(v, expected)
	if err != nil {
		return nap.CurrentBoundLight{}, err
	}
	return currentOrdinarySingleSun(lights, expected)
}

func currentOrdinaryLightOperands(v currentSunDrawOperands, expected nap.CurrentEffectProvenance) ([]nap.CurrentBoundLight, error) {
	if err := checkCurrentOrdinarySunScope(v, expected); err != nil {
		return nil, err
	}
	return v.LightBindings()
}

func checkCurrentOrdinarySunScope(v currentSunDrawOperands, expected nap.CurrentEffectProvenance) error {
	scope, err := v.LightScope()
	if err != nil {
		return err
	}
	if scope != nap.CurrentLightsSun && (scope != nap.CurrentLightsPresent || expected.IsNull()) {
		return &nap.UnsupportedCurrent{Operation: "ordinary rigid primary requires its actual canonical Sun binding"}
	}
	return nil
}

func currentOrdinarySingleSun(lights []nap.CurrentBoundLight, expected nap.CurrentEffectProvenance) (nap.CurrentBoundLight, error) {
	light, err := currentSunFromBindings(lights)
	if err != nil {
		return nap.CurrentBoundLight{}, err
	}

	if !expected.IsNull() && light.Provenance() != expected {
		return nap.CurrentBoundLight{}, &nap.UnsupportedCurrent{Operation: "ordinary light binding differs from its constructor-selected canonical Sun"}
	}
	return light, nil
}
