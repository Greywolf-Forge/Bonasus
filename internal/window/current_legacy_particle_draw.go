//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentLegacyParticlePacketRow(pass *currentUnitDrawPass, row *nap.CurrentLegacyParticleDrawObservation, class int32, camera presentation.WorldFrame, shift vec3, plotSize float32) (drawErr, hideErr error) {
	context := l.currentDrawContext(plotSize, shift)
	if pass != nil {
		context.deferAlpha = pass.deferAlpha
	}
	return context.appendCurrentLegacyParticlePacketRow(pass, row, class, func() ([3]float32, [3]float32) {
		return currentMapParticleAxes(&camera)
	})
}

func (c currentDrawContext) appendCurrentLegacyParticlePacketRow(pass *currentUnitDrawPass, row *nap.CurrentLegacyParticleDrawObservation, class int32, axes func() (right, up [3]float32)) (drawErr, hideErr error) {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || row == nil {
		return errors.New("legacy particle packet row lacks its retained physical figure"), nil
	}
	if err := row.GeometryBorrow().Admit(); err != nil {
		return err, nil
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err, nil
	}
	if err := borrow.Admit(); err != nil {
		return err, nil
	}
	streams, err := row.Streams()
	if err != nil {
		return err, nil
	}
	active := int(streams.Active)
	if active == 0 {
		return nil, nil
	}
	pool, err := c.window.SharedGeometryResidency()
	if err != nil {
		return err, nil
	}
	held, err := row.PrepareRendererData(pool)
	if err != nil {
		return err, nil
	}
	resident, ok := held.(*residentParticleData)
	if !ok || resident.pool != pool {
		return errors.New("legacy particle DRAW changed its physical Type2 pool"), nil
	}
	if err := resident.ValidateLegacyParticleData(borrow); err != nil {
		return err, nil
	}
	item := row.Occurrence()
	key := currentUnitGeometry{legacyParticle: borrow, view: item.View, source: item.Source, object: uint32(item.Object)}
	return c.appendCurrentParticleType2(pass, row, key, resident, currentLegacyParticleQuadStreams(streams), class, axes)
}

func currentLegacyParticleQuadStreams(streams nap.CurrentLegacyParticleDrawStreams) nap.CurrentParticleDrawStreams {
	return nap.CurrentParticleDrawStreams{
		Capacity: streams.Capacity, Active: streams.Active,
		Positions: streams.Positions, Colors: streams.Colors,
		Radii: streams.Radii, Sizes: streams.Sizes, Angles: streams.Angles,
	}
}

var _ currentParticleMaterialOperands = (*nap.CurrentLegacyParticleDrawObservation)(nil)
