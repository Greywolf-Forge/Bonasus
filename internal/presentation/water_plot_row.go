// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"

	"bonasusx5/internal/nap"
)

type WaterPlotRow struct {
	source  *nap.CurrentPlotSourceDrawObservation
	contour *nap.CurrentPlotContourDraw
}

type WaterPlotLights struct {
	Sun, Unit, Mech *nap.CurrentLightCapture
}

func NewWaterPlotSourceRow(row *nap.CurrentPlotSourceDrawObservation) (WaterPlotRow, error) {
	out := WaterPlotRow{source: row}
	return out, out.validate()
}

func NewWaterPlotContourRow(row *nap.CurrentPlotContourDraw) (WaterPlotRow, error) {
	out := WaterPlotRow{contour: row}
	return out, out.validate()
}

func (r WaterPlotRow) validate() error {
	if r.contour != nil && r.source == nil {
		rigid, skin := r.contour.Rigid(), r.contour.SkinCPU()
		if rigid == nil && skin.IsPlotContour() || skin == nil && rigid != nil && rigid.IsPlotContour() && !rigid.IsCommonContour() {
			return nil
		}
	}
	if r.source == nil || r.contour != nil {
		return errors.New("Water Plot row lost its exclusive SOURCE or registered contour")
	}
	rigid, skin, named := r.source.Rigid(), r.source.SkinCPU(), r.source.NamedSkin()
	if particle := r.source.Particle(); particle != nil {
		if rigid == nil && skin == nil && named == nil && r.source.Class() == nap.CurrentRigidDrawParticles &&
			particle.Occurrence().Particle && !particle.Occurrence().LegacyParticle {
			return nil
		}
		return errors.New("Water Plot row changed its exclusive particle family")
	}
	if old := r.source.LegacyParticle(); old != nil {
		if rigid == nil && skin == nil && named == nil && r.source.Class() == nap.CurrentRigidDrawLegacyParticles && old.Occurrence().LegacyParticle {
			return nil
		}
		return errors.New("Water Plot row changed its exclusive particle family")
	}
	switch r.source.Class() {
	case nap.CurrentRigidDrawSource:
		if rigid != nil && skin == nil && named == nil && !rigid.IsCommonContour() && !rigid.IsPlotContour() {
			return nil
		}
	case nap.CurrentRigidDrawDefaultSkin:
		if rigid == nil && skin != nil && !skin.IsPlotContour() && named == nil {
			return nil
		}
	case nap.CurrentRigidDrawSkin, nap.CurrentRigidDrawNamed:
		if rigid == nil && skin == nil && named != nil {
			return nil
		}
	}
	return errors.New("Water Plot row differs from its captured physical B8/BC class")
}

func (r WaterPlotRow) OrderedRow() (*nap.CurrentRigidDrawObservation, *nap.CurrentSkinCPUDrawObservation, *nap.CurrentNamedSkinDrawObservation) {
	if r.contour != nil {
		return r.contour.Rigid(), r.contour.SkinCPU(), nil
	}
	return r.source.Rigid(), r.source.SkinCPU(), r.source.NamedSkin()
}

func (r WaterPlotRow) SourceClass() (nap.CurrentRigidDrawClass, bool) {
	if r.source == nil {
		return 0, false
	}
	return r.source.Class(), true
}

func (r WaterPlotRow) Occurrence() nap.CurrentDrawObject {
	if p := r.source.Particle(); p != nil {
		return p.Occurrence()
	}
	if p := r.source.LegacyParticle(); p != nil {
		return p.Occurrence()
	}
	rigid, skin, named := r.OrderedRow()
	switch {
	case rigid != nil:
		return rigid.Occurrence()
	case skin != nil:
		return skin.Occurrence()
	case named != nil:
		return named.Occurrence()
	default:
		return nap.CurrentDrawObject{}
	}
}
