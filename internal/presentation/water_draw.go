// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
)

func (s *WaterSelection) CheckDraws(image int) error {
	if s == nil || image < 0 || image >= len(s.Images) {
		return errors.New("water DRAW has no selected image")
	}
	row := &s.Images[image]
	if row.Draws == nil || len(row.Draws) != len(row.Casters) {
		return errors.New("water DRAW differs from the selected occurrence count")
	}
	seen := make([]bool, len(row.Casters))
	for _, d := range row.Draws {
		if d.Caster < 0 || d.Caster >= len(seen) || seen[d.Caster] {
			return errors.New("water DRAW lost its unique caster index")
		}
		seen[d.Caster] = true
		id := row.Casters[d.Caster]
		if id.Kind == WaterPlotParent {
			scope, err := s.PlotScope(image, d.Caster)
			if err != nil {
				return err
			}
			if d.Unit != nil || d.Plot == nil || d.Plot.Scope != scope || d.Plot.rows == nil {
				return errors.New("water Plot DRAW lost its exact image or execution")
			}
			for _, r := range d.Plot.rows {
				if r.validate() != nil {
					return errors.New("water Plot DRAW lost a reached row")
				}
			}
			continue
		}
		if id.Kind != WaterUnitSub || d.Unit == nil || d.Plot != nil {
			return fmt.Errorf("water DRAW lacks caster %d content", d.Caster)
		}
		for _, segment := range d.Unit {
			if segment.ViewIndex != image || segment.Serial != id.Serial || segment.Generation != id.Generation ||
				segment.Member.Ordinal != id.MemberOrdinal || segment.Parent != nil || segment.Effect != nil || segment.Flag != nil || len(segment.Member.Views) == 0 {
				return errors.New("water Unit DRAW changed its image, member or role")
			}
			for _, view := range segment.Member.Views {
				if err := checkWaterUnitView(view, row.Camera); err != nil {
					return fmt.Errorf("caster %d: %w", d.Caster, err)
				}
			}
		}
	}
	return nil
}

func checkWaterUnitView(view UnitCurrentView, camera WorldFrame) error {
	if view.Generated != nil && view.Generated.Packet != nil {
		if err := view.ValidateGeneratedProjection(); err != nil {
			return err
		}
		if view.Generated.Packet.Camera() != camera || !view.Cull.IsZero() {
			return errors.New("water generated role differs from its image")
		}
		return nil
	}
	if view.Cull.Len() == 0 || (view.Packet == nil) == (view.Tree == nil) {
		return errors.New("water Unit role lacks its exclusive Cull projection")
	}
	if p := view.Packet; p != nil && (p.Camera() != camera || p.CullProjection() != view.Cull || view.Generated != nil) {
		return errors.New("water Unit packet differs from its image")
	}
	return view.Cull.CheckCamera(nap.OrdinaryCurrentCullCamera(camera.CurrentShaderDrawCamera()))
}
