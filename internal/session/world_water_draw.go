//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"fmt"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/terrain"
)

type waterImageCapture func(*presentation.WaterSelection, int, []*presentation.EntitySpatialEntry) error

func (c unitSpatialPoseCalls) captureWaterImage(pass *presentation.WaterSelection, image int, entries []*presentation.EntitySpatialEntry) error {
	return captureWaterDraws(pass, image, entries, c, c.drawWaterCaster)
}

func captureWaterDraws(pass *presentation.WaterSelection, image int, entries []*presentation.EntitySpatialEntry,
	calls entitySpatialDrawCalls[presentation.EntitySpatialModel],
	draw func(*presentation.WaterSelection, int, int, presentation.EntitySpatialModel) (presentation.WaterCasterDraw, error)) error {
	row := &pass.Images[image]
	if len(entries) != len(row.Casters) || row.Draws != nil || draw == nil {
		return errors.New("water DRAW lost the selected image occurrences")
	}
	cam := row.Camera
	eye := [3]float32{float32(cam.Eye[0]), float32(cam.Eye[1]), float32(cam.Eye[2])}
	records := make([]entitySpatialDrawRecord[presentation.EntitySpatialModel], 0, len(entries))
	for i, entry := range entries {

		var err error
		records, err = appendEntitySpatialDraw(records, entry.Model(), i, eye, calls)
		if err != nil {
			return fmt.Errorf("caster %d order: %w", i, err)
		}
	}
	if err := orderEntitySpatialDrawRecords(records); err != nil {
		return err
	}
	row.Draws = make([]presentation.WaterCasterDraw, 0, len(entries))
	err := drawEntitySpatialRecords(records, func(r entitySpatialDrawRecord[presentation.EntitySpatialModel]) error {
		i := r.view
		check := func() error {
			id, err := waterCasterIdentity(r.model, pass.Incarnation)
			if err != nil {
				return err
			}
			if row.Camera != cam || entries[i].Model() != r.model || id != row.Casters[i] {
				return errors.New("water DRAW changed its camera or selected physical owner")
			}
			return nil
		}
		if err := check(); err != nil {
			return err
		}
		out, err := draw(pass, image, i, r.model)
		if err != nil {
			return fmt.Errorf("caster %d %+v: %w", i, row.Casters[i], err)
		}
		if err := check(); err != nil {
			return err
		}
		if out.Caster != i {
			return errors.New("water DRAW lacks its reached occurrence")
		}
		out.SourceKey, out.SourceKeyKnown = r.key, true
		row.Draws = append(row.Draws, out)
		return nil
	})
	if err != nil {
		return err
	}
	return pass.CheckDraws(image)
}

func (c unitSpatialPoseCalls) drawWaterCaster(pass *presentation.WaterSelection, image, i int, m presentation.EntitySpatialModel) (presentation.WaterCasterDraw, error) {
	if pass.Images[image].Casters[i].Kind != presentation.WaterUnitSub {
		parent, ok := m.(*entityBinding)
		if !ok || parent.Kind != PlotParentEntity {
			return presentation.WaterCasterDraw{}, errors.New("water Plot DRAW lost its Parent")
		}
		borrow := plotWaterBorrow{pass: pass, image: image, caster: i}
		if _, err := c.host.requestPlotFrameOperation(c.provider, parent, terrain.PlotCaptureWater, false, &pass.Images[image].Camera, &borrow); err != nil {
			return presentation.WaterCasterDraw{}, err
		}
		return presentation.WaterCasterDraw{Caster: i, Plot: borrow.result}, nil
	}
	_, _, sub, call, err := c.physical(m)
	if err != nil {
		return presentation.WaterCasterDraw{}, err
	}
	return sub.captureWaterUnit(pass, image, i, call, sub.drawCurrent)
}

func (sub *unitSubRuntime) captureWaterUnit(pass *presentation.WaterSelection, image, i int, call unitSubCall,
	draw func(unitSubCall, func(presentation.UnitCurrentMember, int32) error) error) (presentation.WaterCasterDraw, error) {
	row := &pass.Images[image]
	id := row.Casters[i]

	ordinary := sub.drawViews
	defer func() { sub.drawViews = ordinary }()
	call.drawCamera, call.drawView = &row.Camera, image
	out := presentation.WaterCasterDraw{Caster: i, Unit: make([]presentation.UnitCurrentDrawSegment, 0)}
	err := draw(call, func(member presentation.UnitCurrentMember, key int32) error {
		if member.Ordinal != id.MemberOrdinal || len(member.Views) == 0 {
			return errors.New("water Unit DRAW lost its member or role")
		}
		out.Unit = append(out.Unit, presentation.UnitCurrentDrawSegment{
			Serial: id.Serial, Generation: id.Generation, Member: member, ViewIndex: image, SourceKey: key,
		})
		return nil
	})
	if err != nil {
		return presentation.WaterCasterDraw{}, err
	}
	return out, nil
}
