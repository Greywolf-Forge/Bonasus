// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

type CurrentLegacyParticleDrawStreams struct {
	Capacity, Active uint16
	Positions        []NIFVec3
	Colors           []NIFVec4
	Radii, Sizes     []float32
	Angles           []float32
}

type CurrentLegacyParticleDrawObservation struct {
	draw        currentDrawObservation
	streams     CurrentLegacyParticleDrawStreams
	header      uint32
	system      int32
	rendererErr error
	surfaceErr  error
}

func (o *CurrentLegacyParticleDrawObservation) Occurrence() CurrentDrawObject {
	return o.draw.occurrence
}

func (o *CurrentLegacyParticleDrawObservation) SystemRecord() int32 { return o.system }

func (o *CurrentLegacyParticleDrawObservation) ImportIdentity() CurrentImportIdentity {
	return o.draw.importID
}
func (o *CurrentLegacyParticleDrawObservation) GeometryBorrow() CurrentGeometryDrawBorrow {
	return o.draw.geometry
}
func (o *CurrentLegacyParticleDrawObservation) DataBorrow() (CurrentGeometryDataDrawBorrow, error) {
	return o.draw.data, o.draw.dataErr
}
func (o *CurrentLegacyParticleDrawObservation) Streams() (CurrentLegacyParticleDrawStreams, error) {
	if o == nil {
		return CurrentLegacyParticleDrawStreams{}, errors.New("legacy particle streams lack their frozen observation")
	}
	return o.streams, nil
}
func (o *CurrentLegacyParticleDrawObservation) DrawWorld() (lsystem.DefinitionTransform, error) {
	return o.draw.world, o.draw.worldErr
}
func (o *CurrentLegacyParticleDrawObservation) Surface() (RestShape, error) {
	return o.draw.shape, o.surfaceErr
}
func (o *CurrentLegacyParticleDrawObservation) EffectState() (CurrentEffectStateIdentity, error) {
	return o.draw.effectState, o.draw.effectStateErr
}
func (o *CurrentLegacyParticleDrawObservation) Environment() (*CurrentEffectObservation, error) {
	return o.draw.environment, o.draw.environmentErr
}
func (o *CurrentLegacyParticleDrawObservation) ProjectedEffects() ([]*CurrentEffectObservation, error) {
	return o.draw.projected, o.draw.projectedErr
}
func (o *CurrentLegacyParticleDrawObservation) LightScope() (CurrentLightScope, error) {
	return o.draw.lightScope, o.draw.lightScopeErr
}
func (o *CurrentLegacyParticleDrawObservation) LightBindings() ([]CurrentBoundLight, error) {
	return o.draw.lights, o.draw.lightsErr
}

func (s *CurrentTree) CaptureCurrentLegacyParticleDraw(item CurrentDrawObject) (*CurrentLegacyParticleDrawObservation, error) {
	family, err := s.ClassifyCurrentRigidDraw(item)
	if err != nil {
		return nil, err
	}
	if family != CurrentRigidDrawLegacyParticles || !item.LegacyParticle || item.Particle {
		return nil, unsupportedCurrent("legacy particle capture requires its reached physical legacy family")
	}
	row, err := s.captureCurrentPhysicalLegacyParticleDraw(item, s.nodes[item.Object],
		func() (RestShape, error) { return s.SurfaceForParticleDrawObject(item.View, item.Object) })
	if err == nil {
		s.captureOrdinaryShaderRoleRow(CurrentOrdinaryShaderRoleRow{LegacyParticle: row})
	}
	return row, err
}

func (s *CurrentTree) captureCurrentPhysicalLegacyParticleDraw(item CurrentDrawObject, node *plotCurrentAV, surfaceRead func() (RestShape, error)) (*CurrentLegacyParticleDrawObservation, error) {
	var err error
	if node.record != nil && node.record.Type == "NiParticleMeshes" {
		return nil, unsupportedCurrent("legacy Mesh capture cannot use billboard particle Draw")
	}
	data := node.geometry.data
	if data != nil && data.current != nil && data.current.kind == "NiParticleMeshesData" {
		return nil, unsupportedCurrent("legacy MeshData capture cannot use billboard particle Draw")
	}
	if data == nil || data.snapshot || data.current == nil || data.legacyParticles == nil ||
		!data.current.loaded || !currentLegacyParticleDataKind(data.current.kind) || !data.hasValue() {
		return nil, unsupportedCurrent("legacy particle capture lacks its completed physical B4 Data")
	}
	if err = data.live(); err != nil {
		return nil, err
	}
	out := newLegacyParticleRow(item, node, data)
	out.draw.importID = node.currentDrawImport().Identity()
	if node.geometry.skin != nil || node.geometry.skinPendingRetain {
		out.rendererErr = errLegacyParticleSkin
	}
	out.draw.data, out.draw.dataErr = data.DrawBorrow()
	out.draw.geometry, err = borrowCurrentGeometryDraw(node)
	if err != nil {
		return nil, err
	}
	s.captureLegacyParticleOperands(out, func(memo *currentPropertyObservationMemo) (RestShape, error) {
		surface, err := surfaceRead()
		if err != nil {
			return surface, err
		}
		return captureCurrentDefaultDrawShape(surface, node, memo)
	})
	return out, nil
}

var errLegacyParticleSkin = unsupportedCurrent("legacy particle Type2 receiver requires the physical NULL-Skin branch")

func (p *CurrentPlotExecution) CapturePlotLegacyParticleDraw(publication *PlotMetadata, tree *CurrentTree, item CurrentDrawObject) (*CurrentLegacyParticleDrawObservation, error) {
	node, data, proof, err := p.capturePlotSourceDrawHeader(publication, tree, item, CurrentRigidDrawLegacyParticles)
	if err != nil {
		return nil, err
	}
	out := newLegacyParticleRow(item, node, data)
	out.draw.importID, out.draw.data, out.draw.geometry = proof.identity, proof.data, proof.geometry
	tree.captureLegacyParticleOperands(out, func(memo *currentPropertyObservationMemo) (RestShape, error) {
		shape, err := tree.SurfaceForParticleDrawObject(item.View, item.Object)
		if err != nil {
			return shape, err
		}
		if shape.Texturing != nil && len(shape.Texturing.Textures) != 0 {
			if base := shape.Texturing.Textures[0]; base.Enabled && base.HasTransform {
				if err := p.PrepareDrawTexture(tree, item.View, item.Object, 0); err != nil {
					return RestShape{}, err
				}
			}
		}
		return freezePlotExecutionDrawShape(shape, node, tree, memo)
	})
	return out, nil
}

func newLegacyParticleRow(item CurrentDrawObject, node *plotCurrentAV, data *CurrentGeometryData) *CurrentLegacyParticleDrawObservation {
	frozen := cloneCurrentGeometry(data, make(map[*CurrentGeometryData]*CurrentGeometryData, 1))
	value, suffix := frozen.Value(), frozen.legacyParticles
	out := &CurrentLegacyParticleDrawObservation{
		draw:   currentDrawObservation{occurrence: item},
		system: int32(node.source),
		streams: CurrentLegacyParticleDrawStreams{
			Capacity: value.VertexCount, Active: suffix.active,
			Positions: value.Vertices, Colors: value.VertexColors,
			Radii: suffix.arrays.Radii, Sizes: suffix.arrays.Sizes, Angles: suffix.arrays.Angles,
		},
	}
	if node.skin != nil {
		out.rendererErr = errLegacyParticleSkin
	}
	out.header = uint32(value.DataFlags&0x3f) << 24
	if value.Normals != nil {
		out.header |= 0x00800000
	}
	if value.VertexColors != nil {
		out.header |= 0x00400000
	}
	return out
}

func (s *CurrentTree) captureLegacyParticleOperands(out *CurrentLegacyParticleDrawObservation, freeze func(*currentPropertyObservationMemo) (RestShape, error)) {
	item := out.draw.occurrence
	out.draw.world, out.draw.worldErr = s.World(item.Object)

	unreached := unsupportedCurrent("inactive legacy particle did not reach its surface/effect/light operands")
	out.surfaceErr = unreached
	out.draw.effectStateErr, out.draw.environmentErr, out.draw.projectedErr = unreached, unreached, unreached
	out.draw.lightScopeErr, out.draw.lightsErr = unreached, unreached
	if out.streams.Active == 0 {
		return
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

type CurrentLegacyParticleRenderer interface {
	NewLegacyParticleData(CurrentGeometryDataDrawBorrow) (CurrentLegacyParticleResident, error)
}

type CurrentLegacyParticleResident interface {
	GeometryResident
	AttachLegacyParticleData(header uint32) error
	ValidateLegacyParticleData(CurrentGeometryDataDrawBorrow) error
}

func (o *CurrentLegacyParticleDrawObservation) PrepareRendererData(renderer CurrentLegacyParticleRenderer) (GeometryResident, error) {
	if o == nil {
		return nil, errors.New("legacy particle renderer lacks its frozen observation")
	}
	if err := o.draw.geometry.Admit(); err != nil {
		return nil, err
	}
	if o.draw.dataErr != nil {
		return nil, o.draw.dataErr
	}
	borrow := o.draw.data
	if err := borrow.Admit(); err != nil {
		return nil, err
	}
	if borrow.data.current.kind == "NiParticleMeshesData" {
		return nil, unsupportedCurrent("legacy MeshData Draw requires its actual mesh renderer")
	}
	if o.streams.Active == 0 {
		return nil, nil
	}
	if o.rendererErr != nil {
		return nil, o.rendererErr
	}
	if renderer == nil {
		return nil, unsupportedCurrent("legacy particle draw lacks its actual Type2 renderer")
	}
	physical := borrow.data

	if physical.legacyParticles == nil || !physical.current.loaded ||
		!currentLegacyParticleDataKind(physical.current.kind) || !physical.hasValue() {
		return nil, unsupportedCurrent("legacy particle draw lacks its physical legacy Data constructor")
	}
	old, err := borrow.RendererData()
	if err != nil {
		return nil, err
	}
	if old != nil {
		resident, ok := old.(CurrentLegacyParticleResident)
		if !ok || !physical.current.rendererType2 {
			return nil, unsupportedCurrent("legacy particle draw reached another physical Data renderer family")
		}
		if err = resident.ValidateLegacyParticleData(borrow); err != nil {
			return resident, err
		}
		return resident, nil
	}

	physical.maskConsistency(0x0fff, 0x8000)
	resident, err := renderer.NewLegacyParticleData(borrow)
	if err != nil {
		return resident, err
	}
	if resident == nil {
		return nil, errors.New("legacy particle allocator returned no Type2 descriptor")
	}
	if resident.GeometryReady() {
		return resident, unsupportedCurrent("new legacy particle descriptor already claims native completion")
	}
	if err = borrow.AttachType2RendererData(resident); err != nil {
		return resident, err
	}
	if err = resident.AttachLegacyParticleData(o.header); err != nil {
		return resident, err
	}
	if err = borrow.Admit(); err != nil {
		return resident, err
	}
	if err = o.draw.geometry.Admit(); err != nil {
		return resident, err
	}
	if err = resident.ValidateLegacyParticleData(borrow); err != nil {
		return resident, err
	}
	physical.orConsistency(0x0fff)
	return resident, nil
}
