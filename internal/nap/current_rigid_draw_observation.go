// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"slices"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/silvestris"
)

type CurrentRigidDrawObservation struct {
	currentDrawObservation
	commonContour    bool
	plotContour      bool
	projectedContour *currentProjectedContourInput
}

type currentDrawObservation struct {
	ordinaryBaseSampler    CurrentOrdinaryBaseSamplerInput
	ordinaryBaseSamplerSet bool
	ordinaryGlowSampler    *CurrentOrdinaryBaseSamplerInput
	parameters             *CurrentShaderParameterObservation
	occurrence             CurrentDrawObject
	importID               CurrentImportIdentity
	shape                  RestShape
	transform              [12]float64
	transformErr           error
	world                  lsystem.DefinitionTransform
	worldErr               error
	geometry               CurrentGeometryDrawBorrow
	data                   CurrentGeometryDataDrawBorrow
	dataErr                error
	effectState            CurrentEffectStateIdentity
	effectStateErr         error
	environment            *CurrentEffectObservation
	environmentErr         error
	projected              []*CurrentEffectObservation
	projectedErr           error
	lightScope             CurrentLightScope
	lightScopeErr          error
	lights                 []CurrentBoundLight
	lightsErr              error
}

func (o *currentDrawObservation) Occurrence() CurrentDrawObject         { return o.occurrence }
func (o *currentDrawObservation) ImportIdentity() CurrentImportIdentity { return o.importID }

func (o *currentDrawObservation) Shape() RestShape { return o.shape }
func (o *currentDrawObservation) DrawTransform() ([12]float64, error) {
	return o.transform, o.transformErr
}
func (o *currentDrawObservation) DrawWorld() (lsystem.DefinitionTransform, error) {
	return o.world, o.worldErr
}

func (o *currentDrawObservation) GeometryBorrow() CurrentGeometryDrawBorrow { return o.geometry }

func (o *currentDrawObservation) DataBorrow() (CurrentGeometryDataDrawBorrow, error) {
	return o.data, o.dataErr
}
func (o *currentDrawObservation) EffectState() (CurrentEffectStateIdentity, error) {
	return o.effectState, o.effectStateErr
}
func (o *currentDrawObservation) Environment() (*CurrentEffectObservation, error) {
	return o.environment, o.environmentErr
}
func (o *currentDrawObservation) ProjectedEffects() ([]*CurrentEffectObservation, error) {
	return o.projected, o.projectedErr
}
func (o *currentDrawObservation) LightScope() (CurrentLightScope, error) {
	return o.lightScope, o.lightScopeErr
}
func (o *currentDrawObservation) LightBindings() ([]CurrentBoundLight, error) {
	return o.lights, o.lightsErr
}

func (s *CurrentTree) CaptureCurrentRigidDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw) (*CurrentRigidDrawObservation, error) {
	out, err := s.captureCurrentDefaultDraw(item, eye, basis, nil)
	if err != nil {
		return nil, err
	}
	row := &CurrentRigidDrawObservation{currentDrawObservation: out}
	s.captureOrdinaryShaderRoleRow(CurrentOrdinaryShaderRoleRow{Rigid: row})
	return row, nil
}

type currentDrawFamilyCapture struct {
	skin             bool
	named            bool
	shader           *CurrentGeometryShader
	shaderErr        error
	shapeShader      *CurrentGeometryShader
	shapeShaderState *currentShaderState
}

func (s *CurrentTree) captureCurrentDefaultDraw(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw, familyDraw *currentDrawFamilyCapture) (currentDrawObservation, error) {
	if s == nil || item.Particle || item.LegacyParticle || !s.valid(item.Object) {
		return currentDrawObservation{}, errors.New("rigid draw observation requires its reached Geometry occurrence")
	}
	node := s.nodes[item.Object]
	life := node.effectLifetime
	origin := node.currentDrawImport()
	if node.effectSnapshot || node.replaced || node.geometry == nil || life == nil || life.terminal || life.retired ||
		node.origin == nil || origin == nil || origin.rig == nil || origin.Identity().IsNull() ||
		item.Source != origin.rig.sourcePath {
		return currentDrawObservation{}, unsupportedCurrent("rigid draw observation has no live physical SOURCE Geometry")
	}
	return s.captureCurrentDefaultDrawFields(item, eye, basis, familyDraw, currentContourDrawNone, node, origin)
}

func (s *CurrentTree) captureCurrentDefaultDrawFields(item CurrentDrawObject, eye NIFVec3, basis NIFMatrix3Raw, familyDraw *currentDrawFamilyCapture, contour currentContourDrawKind, node *plotCurrentAV, origin *CurrentImport) (currentDrawObservation, error) {
	if !item.cull.IsZero() {

		if _, err := s.shaderDrawObjectView(item.View, item.Object, item.cull); err != nil {
			return currentDrawObservation{}, err
		}
		shape, err := s.CullShapeMetadata(item.View, item.cull, eye, basis)
		if err != nil {
			return currentDrawObservation{}, err
		}
		return s.captureCurrentDefaultDrawOperands(item, familyDraw, contour, node, origin, shape,
			func() ([12]float64, error) { return currentWorldTransform(node.world), nil },
			func() (lsystem.DefinitionTransform, error) { return node.world, nil })
	}
	if s.rigidDrawScratch == nil {
		s.rigidDrawScratch = new(CurrentShaderDrawScratch)
	}
	scratch := s.rigidDrawScratch
	defer scratch.Release()
	pose, err := scratch.bind(s, item.View, item.Object, item.cull)
	if err != nil {
		return currentDrawObservation{}, err
	}
	pose.Viewpoint, pose.CameraBasis = &eye, &basis
	if err := pose.ObserveShaderDraw(); err != nil {
		return currentDrawObservation{}, err
	}
	if len(pose.Shapes) != 1 || pose.Shapes[0].Object != uint32(item.Object) {
		return currentDrawObservation{}, errors.New("rigid draw observation lost its reached Geometry")
	}
	shape := pose.Shapes[0]
	return s.captureCurrentDefaultDrawOperands(item, familyDraw, contour, node, origin, shape,
		func() ([12]float64, error) { return pose.CurrentDrawTransform(shape.Object) },
		func() (lsystem.DefinitionTransform, error) { return pose.CurrentDrawWorld(shape.Object) })
}

func (s *CurrentTree) captureCurrentDefaultDrawOperands(item CurrentDrawObject, familyDraw *currentDrawFamilyCapture,
	contour currentContourDrawKind, node *plotCurrentAV, origin *CurrentImport, shape RestShape,
	transform func() ([12]float64, error), world func() (lsystem.DefinitionTransform, error)) (currentDrawObservation, error) {
	skin, err := s.GeometrySkin(item.Object)
	if err != nil {
		return currentDrawObservation{}, err
	}
	if familyDraw != nil && familyDraw.skin {
		if skin == nil || node.geometry.skin == nil || node.geometry.skin.identity != skin || s.skins[skin] != node.geometry.skin {
			family := "CPU Skin"
			if familyDraw.named {
				family = "named Skin"
			}
			return currentDrawObservation{}, unsupportedCurrent("%s draw observation requires its selected physical B8 owner", family)
		}
	} else if skin != nil || node.geometry.skin != nil || shape.Bones != 0 {
		return currentDrawObservation{}, unsupportedCurrent("rigid draw observation does not admit physical Skin")
	}
	shader, err := s.GeometryShader(item.Object)
	if familyDraw != nil {

		familyDraw.shader, familyDraw.shaderErr = shader, err
		familyDraw.shapeShader, familyDraw.shapeShaderState = shape.currentShader, shape.currentShaderState
		if familyDraw.named && shader == nil && err == nil {
			family := "named rigid"
			if familyDraw.skin {
				family = "named Skin"
			}
			return currentDrawObservation{}, unsupportedCurrent("%s draw observation requires actual Geometry BC", family)
		}
	} else {
		if err != nil {
			return currentDrawObservation{}, err
		}
		if shader != nil || shape.Shader != "" {
			return currentDrawObservation{}, unsupportedCurrent("rigid draw observation requires actual NULL Geometry BC")
		}
	}
	data := shape.CurrentGeometryData()
	if data == nil || data.current == nil || data.snapshot || !data.hasValue() || node.geometry.data != data {
		return currentDrawObservation{}, unsupportedCurrent("rigid draw observation lacks its physical Geometry Data")
	}
	if contour != currentContourDrawNone {
		borrow, err := data.DrawBorrow()
		if err != nil {
			return currentDrawObservation{}, err
		}
		switch contour {
		case currentContourDrawCommon:
			_, err = borrow.CommonContourAllocation()
		case currentContourDrawPlot:
			_, err = borrow.plotContourAllocation()
		case currentContourDrawProjectedCommon:
			_, err = borrow.projectedCommonContourAllocation()
		default:
			err = unsupportedCurrent("rigid draw has no qualified contour capture")
		}
		if err != nil {
			return currentDrawObservation{}, err
		}
	} else if familyDraw == nil || !familyDraw.skin {
		if _, err := data.SourceAllocation(); err != nil {
			return currentDrawObservation{}, err
		}
	}

	effects := &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)}
	properties := &currentPropertyObservationMemo{textures: effects.textures}
	if silvestris.X2() {
		properties.draw = &drawPropertyMemo{previous: node.geometry.drawProperties, maps: node.geometry.drawMaps}
	}
	out := currentDrawObservation{occurrence: item, importID: origin.Identity()}
	out.shape, err = captureCurrentDefaultDrawShape(shape, node, properties)
	if err != nil {
		return currentDrawObservation{}, err
	}
	out.shape.currentData = cloneCurrentGeometry(data, make(map[*CurrentGeometryData]*CurrentGeometryData, 1))

	out.shape.Data = out.shape.currentData.drawData()
	out.shape.Positions, out.shape.Normals = out.shape.Data.Vertices, out.shape.Data.Normals
	out.shape.Coordinates = ShapeModelLocal
	out.transform, out.transformErr = transform()
	out.world, out.worldErr = world()
	out.data, out.dataErr = data.DrawBorrow()
	out.effectState, out.effectStateErr = s.CurrentEffectState(item.Object)
	out.environment, out.environmentErr = s.currentEnvironmentEffectObservation(item.Object, effects)
	out.projected, out.projectedErr = s.currentProjectedEffectObservations(item.Object, effects)
	out.lightScope, out.lightScopeErr = s.LightScope(item.Object)
	out.lights, out.lightsErr = s.CurrentLightBindings(item.Object)
	out.geometry, err = borrowCurrentGeometryDraw(node)
	if err != nil {
		return currentDrawObservation{}, err
	}
	if properties.draw != nil {
		node.geometry.drawMaps = reusableDrawMaps(out.shape.Texturing)
		node.geometry.drawProperties = properties.draw.detached()
	}
	return out, nil
}

func captureCurrentDefaultDrawShape(shape RestShape, node *plotCurrentAV, memo *currentPropertyObservationMemo) (RestShape, error) {
	state := node.unitProperties
	if state == nil || !state.physical || !state.prepared || state.retired {
		return RestShape{}, unsupportedCurrent("rigid draw observation requires its reached physical Properties")
	}
	capture := func(slot int) (*currentUnitPropertyObservation, error) {
		ref := state.reached(slot)
		if ref.present() && ref.physicalProperty() == nil && ref.observation == nil {
			return nil, unsupportedCurrent("rigid draw observation cannot promote a headerless property")
		}
		return memo.capture(ref)
	}
	return freezeCurrentDrawShape(shape, capture)
}

func freezeCurrentDrawShape(shape RestShape, capture func(int) (*currentUnitPropertyObservation, error)) (RestShape, error) {
	material, err := capture(unitMaterial)
	if err != nil {
		return RestShape{}, err
	}
	alpha, err := capture(unitAlpha)
	if err != nil {
		return RestShape{}, err
	}
	texture, err := capture(unitTexturing)
	if err != nil {
		return RestShape{}, err
	}
	shape.Material, shape.Alpha, shape.Texturing = nil, nil, nil
	shape.unitMaterial = currentUnitPropertyRef{observation: material}
	if material != nil {
		shape.Material = material.material
	}
	if alpha != nil {
		shape.Alpha = alpha.alpha.deviceAlpha()
		if shape.sortOff {
			shape.Alpha = shape.Alpha.withoutSorter()
		}
	}
	if texture != nil {
		shape.Texturing = texture.texturing
	}
	shape.TextureFiles = slices.Clone(shape.TextureFiles)
	shape.currentShader, shape.currentShaderState = nil, nil
	if shape.Specular != nil {
		v := *shape.Specular
		shape.Specular = &v
	}
	if shape.Raster.Vertex != nil {
		v := *shape.Raster.Vertex
		shape.Raster.Vertex = &v
	}
	if shape.Raster.Depth != nil {
		v := *shape.Raster.Depth
		shape.Raster.Depth = &v
	}
	if shape.Raster.Stencil != nil {
		v := *shape.Raster.Stencil
		shape.Raster.Stencil = &v
	}

	_, _, fogErr := shape.CurrentFogProperty()
	shape.currentFog = currentFogPropertyBinding{}
	if fogErr == nil {
		fog, err := capture(unitFog)
		if err != nil {
			return RestShape{}, err
		}
		shape.currentFog = currentFogPropertyBinding{observed: true, ref: currentUnitPropertyRef{observation: fog}}
	}
	return shape, nil
}
