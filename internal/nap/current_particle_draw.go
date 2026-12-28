// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type CurrentParticleDrawStreams struct {
	Capacity, Active uint16
	Positions        []NIFVec3
	Colors           []NIFVec4
	Radii, Sizes     []float32
	Angles           []float32
	Mesh             bool
}

type CurrentParticleDrawMembers interface {
	CaptureParticleDrawStreams(CurrentParticleDataReference) (CurrentParticleDrawStreams, error)
}

type CurrentParticleDrawObservation struct {
	draw       currentDrawObservation
	streams    CurrentParticleDrawStreams
	data       CurrentParticleDataDrawBorrow
	dataErr    error
	system     int32
	surfaceErr error
}

func (o *CurrentParticleDrawObservation) Occurrence() CurrentDrawObject {
	return o.draw.occurrence
}
func (o *CurrentParticleDrawObservation) ImportIdentity() CurrentImportIdentity {
	return o.draw.importID
}

func (o *CurrentParticleDrawObservation) SystemRecord() int32 { return o.system }
func (o *CurrentParticleDrawObservation) GeometryBorrow() CurrentGeometryDrawBorrow {
	return o.draw.geometry
}
func (o *CurrentParticleDrawObservation) DataBorrow() (CurrentParticleDataDrawBorrow, error) {
	return o.data, o.dataErr
}
func (o *CurrentParticleDrawObservation) Streams() (CurrentParticleDrawStreams, error) {
	if o == nil {
		return CurrentParticleDrawStreams{}, errors.New("modern particle streams lack their frozen observation")
	}
	return o.streams, nil
}
func (o *CurrentParticleDrawObservation) DrawWorld() (lsystem.DefinitionTransform, error) {
	return o.draw.world, o.draw.worldErr
}
func (o *CurrentParticleDrawObservation) Surface() (RestShape, error) {
	return o.draw.shape, o.surfaceErr
}
func (o *CurrentParticleDrawObservation) EffectState() (CurrentEffectStateIdentity, error) {
	return o.draw.effectState, o.draw.effectStateErr
}
func (o *CurrentParticleDrawObservation) Environment() (*CurrentEffectObservation, error) {
	return o.draw.environment, o.draw.environmentErr
}
func (o *CurrentParticleDrawObservation) ProjectedEffects() ([]*CurrentEffectObservation, error) {
	return o.draw.projected, o.draw.projectedErr
}
func (o *CurrentParticleDrawObservation) LightScope() (CurrentLightScope, error) {
	return o.draw.lightScope, o.draw.lightScopeErr
}
func (o *CurrentParticleDrawObservation) LightBindings() ([]CurrentBoundLight, error) {
	return o.draw.lights, o.draw.lightsErr
}

func (s *CurrentTree) CaptureCurrentParticleDraw(item CurrentDrawObject) (*CurrentParticleDrawObservation, error) {
	family, err := s.ClassifyCurrentRigidDraw(item)
	if err != nil {
		return nil, err
	}
	if family != CurrentRigidDrawParticles || !item.Particle || item.LegacyParticle {
		return nil, unsupportedCurrent("modern particle capture requires its reached physical System family")
	}
	row, err := s.captureCurrentPhysicalParticleDraw(item, s.nodes[item.Object],
		func() (RestShape, error) { return s.SurfaceForParticleDrawObject(item.View, item.Object) })
	if err == nil {
		s.captureOrdinaryShaderRoleRow(CurrentOrdinaryShaderRoleRow{Particle: row})
	}
	return row, err
}

func (s *CurrentTree) captureCurrentPhysicalParticleDraw(item CurrentDrawObject, node *plotCurrentAV, surfaceRead func() (RestShape, error)) (*CurrentParticleDrawObservation, error) {
	if node.geometry.particleData == nil {
		return nil, unsupportedCurrent("modern particle capture lacks its actual System B4 slot")
	}
	reference := node.geometry.particleData.Borrow()
	members, err := reference.Members()
	if err != nil {
		return nil, err
	}
	payload, ok := members.(CurrentParticleDrawMembers)
	if !ok {
		return nil, unsupportedCurrent("modern particle capture lacks its bound typed DRAW payload")
	}
	streams, err := payload.CaptureParticleDrawStreams(reference)
	if err != nil {
		return nil, err
	}
	streams.Capacity, err = reference.Maximum()
	if err != nil {
		return nil, err
	}
	out := &CurrentParticleDrawObservation{
		draw:    currentDrawObservation{occurrence: item, importID: node.currentDrawImport().Identity()},
		streams: streams,
		system:  int32(node.source),
	}
	out.data, out.dataErr = reference.DrawBorrow()
	out.draw.geometry, err = borrowCurrentGeometryDraw(node)
	if err != nil {
		return nil, err
	}
	s.captureParticleDrawOperands(out, func(memo *currentPropertyObservationMemo) (RestShape, error) {
		surface, err := surfaceRead()
		if err != nil {
			return surface, err
		}
		return captureCurrentDefaultDrawShape(surface, node, memo)
	})
	return out, nil
}

func (s *CurrentTree) captureParticleDrawOperands(out *CurrentParticleDrawObservation, freeze func(*currentPropertyObservationMemo) (RestShape, error)) {
	item := out.draw.occurrence
	unreached := unsupportedCurrent("inactive modern particle did not reach its World/surface/effect/light operands")
	out.draw.worldErr, out.surfaceErr = unreached, unreached
	out.draw.effectStateErr, out.draw.environmentErr, out.draw.projectedErr = unreached, unreached, unreached
	out.draw.lightScopeErr, out.draw.lightsErr = unreached, unreached
	if out.streams.Active == 0 {
		return
	}

	out.draw.world, out.draw.worldErr = s.World(item.Object)
	if out.draw.worldErr == nil {
		out.draw.worldErr = lsystem.ValidateInstanceTransform(out.draw.world)
	}
	effects := &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)}
	properties := &currentPropertyObservationMemo{textures: effects.textures}
	out.draw.shape, out.surfaceErr = freeze(properties)
	out.draw.effectState, out.draw.effectStateErr = s.CurrentEffectState(item.Object)
	out.draw.environment, out.draw.environmentErr = s.currentEnvironmentEffectObservation(item.Object, effects)
	out.draw.projected, out.draw.projectedErr = s.currentProjectedEffectObservations(item.Object, effects)
	out.draw.lightScope, out.draw.lightScopeErr = s.LightScope(item.Object)
	out.draw.lights, out.draw.lightsErr = s.CurrentLightBindings(item.Object)
}
