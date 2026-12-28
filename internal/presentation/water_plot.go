// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"image"
	"weak"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/nap"
)

type WaterPlotScope struct {
	Incarnation   uint32
	Ordinal       uint64
	Viewer, Team  int32
	Role          string
	Image, Caster int
	Slot          image.Point
	Camera        WorldFrame
	Owner         WaterCaster
}

func (s *WaterSelection) PlotScope(image, caster int) (WaterPlotScope, error) {
	if s == nil || image < 0 || image >= len(s.Images) || caster < 0 || caster >= len(s.Images[image].Casters) {
		return WaterPlotScope{}, errors.New("water Plot DRAW has no selected occurrence")
	}
	r := &s.Images[image]
	scope := WaterPlotScope{Incarnation: s.Incarnation, Ordinal: s.Ordinal, Viewer: s.Viewer, Team: s.Team,
		Role: s.Role, Image: image, Caster: caster, Slot: r.Slot, Camera: r.Camera, Owner: r.Casters[caster]}
	if !scope.Valid() {
		return WaterPlotScope{}, errors.New("invalid water Plot scope")
	}
	return scope, nil
}

func (s WaterPlotScope) Valid() bool {
	if s.Incarnation == 0 || s.Ordinal == 0 || s.Viewer < 0 || s.Team < 0 || s.Image < 0 || s.Caster < 0 ||
		s.Owner.Kind != WaterPlotParent || s.Owner.Serial == 0 || s.Owner.MemberOrdinal != 0 ||
		(s.Role != fxcontract.CaptureReflection && s.Role != fxcontract.CaptureRefraction) {
		return false
	}
	_, err := s.Camera.cameraProjection()
	return err == nil
}

type WaterPlotDraw struct {
	Scope       WaterPlotScope
	RenderClass int32
	execution   weak.Pointer[nap.CurrentPlotExecution]
	rows        []WaterPlotRow
	lights      WaterPlotLights
}

func NewWaterPlotDraw(scope WaterPlotScope, class int32, execution *nap.CurrentPlotExecution, rows []WaterPlotRow, lights WaterPlotLights) (*WaterPlotDraw, error) {
	if !scope.Valid() || execution == nil || rows == nil {
		return nil, errors.New("water Plot DRAW lacks a completed Parent walk")
	}
	for _, row := range rows {
		if err := row.validate(); err != nil {
			return nil, err
		}
	}
	return &WaterPlotDraw{Scope: scope, RenderClass: class, execution: weak.Make(execution), rows: rows, lights: lights}, nil
}

func (p *WaterPlotDraw) RowCount() int {
	if p == nil || p.rows == nil {
		return -1
	}
	return len(p.rows)
}

func (p *WaterPlotDraw) Row(i int) *nap.CurrentRigidDrawObservation {
	rigid, _, _ := p.OrderedRow(i)
	return rigid
}

func (p *WaterPlotDraw) OrderedRow(i int) (*nap.CurrentRigidDrawObservation, *nap.CurrentSkinCPUDrawObservation, *nap.CurrentNamedSkinDrawObservation) {
	return p.rows[i].OrderedRow()
}

func (p *WaterPlotDraw) SourceClass(i int) (nap.CurrentRigidDrawClass, bool) {
	return p.rows[i].SourceClass()
}

func (p *WaterPlotDraw) Particle(i int) *nap.CurrentParticleDrawObservation {
	return p.rows[i].source.Particle()
}

func (p *WaterPlotDraw) LegacyParticle(i int) *nap.CurrentLegacyParticleDrawObservation {
	return p.rows[i].source.LegacyParticle()
}

func (p *WaterPlotDraw) Lights() WaterPlotLights { return p.lights }

func (p *WaterPlotDraw) SameExecution(execution *nap.CurrentPlotExecution) bool {
	return p != nil && execution != nil && p.execution == weak.Make(execution)
}
