//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (l *Land) appendCurrentUnitSkinCPUPacketRow(pass *currentUnitDrawPass, member presentation.UnitCurrentMember, view presentation.UnitCurrentView, row *nap.CurrentSkinCPUDrawObservation, shift vec3, plotSize float32) error {
	return l.appendCurrentDefaultSkinPacketRow(pass, row, view.View, view.Source, int32(member.RenderClass), view.Shadow, shift, plotSize)
}

func (l *Land) appendCurrentDefaultSkinPacketRow(pass *currentUnitDrawPass, row *nap.CurrentSkinCPUDrawObservation, expected nap.CurrentView, source string, class int32, shadow bool, shift vec3, plotSize float32) error {
	if pass == nil || pass.figure == nil || pass.figure.current == nil || row == nil {
		return errors.New("Unit CPU Skin packet row lacks its retained physical figure")
	}
	item, shape := row.Occurrence(), row.Shape()
	handle := row.SkinInstance()
	if handle == nil || shape.Bones == 0 || shape.SkinIssue != "" {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin lacks its linked physical B8/POSITION/NORMAL receiver"}
	}
	if shape.Shader != "" {
		return &nap.UnsupportedCurrent{Operation: "ordinary named Skin requires its actual selected program receiver"}
	}
	shader, err := row.GeometryShader()
	if err != nil {
		return err
	}
	if shader != nil {
		return &nap.UnsupportedCurrent{Operation: "ordinary CPU Skin requires the reached literal NULL BC branch"}
	}
	skinBorrow, err := row.SkinRendererBorrow()
	if err != nil {
		return err
	}
	if err = skinBorrow.Admit(); err != nil {
		return err
	}
	borrow, err := row.DataBorrow()
	if err != nil {
		return err
	}
	if err = borrow.Admit(); err != nil {
		return err
	}

	if err = row.GeometryBorrow().Admit(); err != nil {
		return err
	}
	if item.View != expected || item.Source != source || item.Particle ||
		item.Object < 0 || uint32(item.Object) != shape.Object || row.ImportIdentity().IsNull() {
		return errors.New("Unit CPU Skin packet row changed its physical import occurrence")
	}

	if err = l.appendCurrentDefaultSkinOperands(pass, row, nil, nil, item, &shape, borrow, skinBorrow, class, shift, plotSize, pass.flag == nil, shadow); err != nil {
		return err
	}
	if pass.flag != nil {
		return nil
	}
	if pass.attempt != nil {
		pass.attempt.UnitCPUSkinShapes++
		pass.attempt.UnitPacketShapes++
	}
	if pass.target == nil {
		l.report.UnitPoseSamples++
	}
	return nil
}
