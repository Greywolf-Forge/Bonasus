// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentGeneratedTexturedDrawObservation struct {
	draw           CurrentGeneratedTexturedDraw
	drawErr        error
	geometry       CurrentGeometryDrawBorrow
	environment    *CurrentEffectObservation
	environmentErr error
	projected      []*CurrentEffectObservation
	projectedErr   error
	lightScope     CurrentLightScope
	lightScopeErr  error
	lights         []CurrentBoundLight
	lightsErr      error
}

func (s *CurrentTree) CaptureCurrentGeneratedTexturedDraw(root, object int, eye NIFVec3, basis NIFMatrix3Raw, projections ...CurrentCullProjection) (*CurrentGeneratedTexturedDrawObservation, error) {
	if s == nil || !s.valid(root) || !s.valid(object) {
		return nil, errors.New("generated textured capture lacks its physical CURRENT root/Geometry")
	}
	node := s.nodes[object]
	if node.effectSnapshot {
		return nil, unsupportedCurrent("generated textured capture requires its physical owner, not a CURRENT snapshot")
	}
	effects := &currentEffectObservationMemo{textures: new(currentSourceTextureMemo)}
	draw, drawErr := s.generatedTexturedDraw(root, object, eye, basis, effects.textures, projections...)
	out := &CurrentGeneratedTexturedDrawObservation{drawErr: drawErr}
	if drawErr != nil {

		return out, nil
	}
	geometry, err := borrowCurrentGeometryDraw(node)
	if err != nil {
		return nil, err
	}
	out.draw, out.geometry = draw, geometry
	out.environment, out.environmentErr = s.currentEnvironmentEffectObservation(object, effects)
	out.projected, out.projectedErr = s.currentProjectedEffectObservations(object, effects)
	if draw.IsUnitTrail() {

		out.lightScope, out.lightScopeErr = s.LightScope(object)
		out.lights, out.lightsErr = s.CurrentLightBindings(object)
	}
	return out, nil
}

func (o *CurrentGeneratedTexturedDrawObservation) Draw() (CurrentGeneratedTexturedDraw, error) {
	if o == nil {
		return CurrentGeneratedTexturedDraw{}, errors.New("generated textured DRAW requires its reached observation")
	}
	return o.draw, o.drawErr
}

func (o *CurrentGeneratedTexturedDrawObservation) GeometryBorrow() CurrentGeometryDrawBorrow {
	if o == nil {
		return CurrentGeometryDrawBorrow{}
	}
	return o.geometry
}

func (o *CurrentGeneratedTexturedDrawObservation) DataBorrow() (CurrentGeometryDataDrawBorrow, error) {
	if o == nil {
		return CurrentGeometryDataDrawBorrow{}, errors.New("generated textured Data requires its reached observation")
	}
	if o.drawErr != nil {
		return CurrentGeometryDataDrawBorrow{}, o.drawErr
	}
	return o.draw.Data, nil
}

func (o *CurrentGeneratedTexturedDrawObservation) Environment() (*CurrentEffectObservation, error) {
	if o == nil {
		return nil, errors.New("generated textured ENV requires its reached observation")
	}
	if o.drawErr != nil {
		return nil, o.drawErr
	}
	return o.environment, o.environmentErr
}

func (o *CurrentGeneratedTexturedDrawObservation) ProjectedEffects() ([]*CurrentEffectObservation, error) {
	if o == nil {
		return nil, errors.New("generated textured projected effects require their reached observation")
	}
	if o.drawErr != nil {
		return nil, o.drawErr
	}
	return o.projected, o.projectedErr
}

func (o *CurrentGeneratedTexturedDrawObservation) LightScope() (CurrentLightScope, error) {
	if o == nil {
		return 0, errors.New("generated light scope requires its reached observation")
	}
	if o.drawErr != nil {
		return 0, o.drawErr
	}
	if !o.draw.IsUnitTrail() {
		return 0, unsupportedCurrent("motion blur has no reached light operand")
	}
	return o.lightScope, o.lightScopeErr
}
func (o *CurrentGeneratedTexturedDrawObservation) LightBindings() ([]CurrentBoundLight, error) {
	if o == nil {
		return nil, errors.New("generated lights require their reached observation")
	}
	if o.drawErr != nil {
		return nil, o.drawErr
	}
	if !o.draw.IsUnitTrail() {
		return nil, unsupportedCurrent("motion blur has no reached light operand")
	}
	return o.lights, o.lightsErr
}
