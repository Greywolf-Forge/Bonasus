//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentWaterPlotDefaultSkin(pass *currentUnitDrawPass, row *nap.CurrentSkinCPUDrawObservation, class int32) error {
	if pass == nil || pass.target == nil || !pass.context.waterPlot || pass.context.window != l.window {
		return errors.New("Water Plot DefaultSkin lost its target owner")
	}
	return pass.context.appendPlotDefaultSkin(pass, row, class)
}

func (c currentDrawContext) appendPlotDefaultSkin(pass *currentUnitDrawPass, row *nap.CurrentSkinCPUDrawObservation, class int32) error {
	if err := currentPlotDefaultSkinBorrows(row); err != nil {
		return err
	}
	shape := row.Shape()
	item := row.Occurrence()
	if shape.Bones == 0 || shape.SkinIssue != "" || shape.Object != uint32(item.Object) || row.ImportIdentity().IsNull() {
		return errors.New("Plot DefaultSkin changed its captured Geometry")
	}
	data, err := row.DataBorrow()
	if err != nil {
		return err
	}
	skin, err := row.SkinRendererBorrow()
	if err != nil {
		return err
	}
	return c.appendCurrentDefaultSkinOperands(pass, row, nil, nil, item, nap.CurrentCullProjection{}, &shape, data, skin, class, false, false)
}

func (l *Land) appendCurrentWaterPlotNamedSkin(pass *currentUnitDrawPass, row *nap.CurrentNamedSkinDrawObservation, camera presentation.WorldFrame, class int32) error {
	if pass == nil || pass.target == nil || !pass.context.waterPlot || pass.context.window != l.window || row == nil {
		return errors.New("Water Plot named Skin lost its target owner")
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return err
	}
	if shader == nil {
		return errors.New("Water Plot named Skin requires its captured physical BC")
	}
	if err = row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	shape := row.Shape()
	item := row.Occurrence()
	if (shape.Bones == 0) != (row.SkinInstance() == nil) || shape.SkinIssue != "" || shape.Object != uint32(item.Object) || row.ImportIdentity().IsNull() {
		return errors.New("Water Plot named Skin changed its captured Geometry")
	}
	operands := currentUnitNamedSkinObservationOperands{row: row, camera: camera}
	return l.currentDrawContext(0, vec3{}).appendCurrentOrdinaryNamedSkinOperands(pass, operands, item, &shape, class)
}
