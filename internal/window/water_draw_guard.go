//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
)

func (l *Land) RequireCurrentWaterDraw(publication *presentation.UnitFramePublication) error {
	if l == nil || l.window == nil || l.root == nil || l.source == nil {
		return errors.New("Water DRAW has no live Land/Window owner")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	material, present := l.source.WaterSource()
	if !present || material.Plan.Capability != fxcontract.WaterColonization {

		_, _, err := stockWaterSource(l.source)
		return err
	}
	full, err := l.fullWaterSource()
	if err != nil {
		return err
	}
	if err = l.validatePreparedWater(full, publication); err != nil {
		return err
	}
	_, err = l.currentWaterWrites(full, publication, false)
	return err
}

func (l *Land) validatePreparedWater(full *fullWaterMaterial, publication *presentation.UnitFramePublication) error {
	if ready, err := l.currentWaterUVFrameAdmission(publication); err != nil || !ready {
		if err == nil {
			err = errors.New("full Water DRAW differs from the actually applied WORLD frame")
		}
		return err
	}
	viewer, team := l.source.Fog().Perspective()
	pair, err := currentWaterSelectionPublication(publication, l.waterClock.grid.WaterElevation(), viewer, team)
	if err != nil {
		return err
	}
	expected := fxcontract.WaterPreparedExpectedV2{
		Publication: fxcontract.WaterPublicationV2{
			Incarnation: publication.Frame.Incarnation, Ordinal: publication.Frame.Ordinal,
			Viewer: int32(viewer), Team: int32(team),
		},
		WorldToTexture: [2][16]float64{pair[0].View.WorldToTexture, pair[1].View.WorldToTexture},
	}

	for i := range full.targets {
		state, err := l.window.observeWaterTarget(&full.targets[i])
		if err != nil {
			return fmt.Errorf("Water target %d DRAW owner: %w", i, err)
		}
		initial := full.targets[i].initial
		if state.window != initial.window || state.image != initial.image ||
			state.group != initial.group || state.camera != initial.camera ||
			state.width != full.source.Plan.TargetSide || state.height != full.source.Plan.TargetSide ||
			!state.ready || state.selected {
			return errors.New("Water DRAW lost an exact ready and unselected target owner")
		}
		expected.Targets[i] = fxcontract.WaterTargetBindingV2{
			Window: state.window, Group: state.group, Image: state.image, Camera: state.camera,
			ResourceGeneration: l.window.textures.generation,
		}
	}
	if full.applied != publication || full.frame != publication.Frame {
		return &nap.UnsupportedCurrent{Operation: "Water DRAW has no prepared exact-publication capture pair"}
	}
	if err := fxcontract.ValidateWaterPreparedV2(full.source.Plan, expected, full.prepared); err != nil {
		return err
	}
	return nil
}

func (l *Land) waterConsumerTarget(full *fullWaterMaterial) (sourceViewportTarget, error) {
	if l.units == nil || l.units.port == nil {
		return sourceViewportTarget{}, errors.New("Water has no mapped viewport")
	}
	port, renderTarget, err := l.window.sourceViewportTarget(l.units.port)
	if err != nil {
		return sourceViewportTarget{}, err
	}
	target := sourceViewportTarget{SourceWindowRID(full.targets[0].initial.window), port, renderTarget}
	if !target.child() || target.window != SourceWindowRID(full.targets[1].initial.window) {
		return sourceViewportTarget{}, errors.New("Water viewport is outside the producer Window")
	}
	return target, nil
}

func (l *Land) applyFullWaterPublicationForFrame(publication *presentation.UnitFramePublication, binding *currentWaterUVBinding, frame *SourceFrameV2, upload *waterUpload) (applied bool, err error) {
	if frame != nil {
		if err = l.checkSourceEarlyBegin(frame); err != nil {
			return false, err
		}
	} else if l.window.normalCallbackV2 {
		return false, errors.New("Water V2 lowering has no explicitly acquired frame")
	}
	full, err := l.fullWaterSource()
	if err != nil {
		return false, err
	}
	if full.cold != nil {
		return false, errors.New("Water cold preparation still belongs to the previous draw")
	}
	full.applied = nil
	full.prepared = nil
	previous := full.recorded
	full.recorded = nil

	var disarmed nodeRef
	if err := l.eachFullWaterPart(func(part *spatialPart) error {
		if part.material == disarmed {
			return nil
		}
		disarmed = part.material
		s := scene{w: l.window}
		s.set(part.material, "set_shader_parameter", "water_captures_ready", float64(0))
		return s.err
	}); err != nil {
		full.failure = err
		return false, err
	}
	viewer, team := l.source.Fog().Perspective()
	relief := l.waterClock.grid
	pair, optics, err := selectedWaterInputs(publication, relief.WaterElevation(), relief.PlotSize(), l.source.Fog().Size(), l.source.GridMode(), viewer, team)
	if err != nil {
		full.failure = err
		return false, err
	}
	if binding == nil || binding.source.Incarnation != publication.Frame.Incarnation ||
		binding.source.Ordinal != publication.Frame.Ordinal {
		return false, errors.New("full Water UV binding is not from this exact publication")
	}
	target, err := l.waterConsumerTarget(full)
	if err != nil {
		full.failure = err
		return false, err
	}
	if frame != nil && target != frame.target {
		return false, errors.New("Water publication changed its acquired ordinary WORLD leaf")
	}
	rec := &currentWaterRecording{early: frame, target: target, owner: l, publication: publication, consumer: l.window.drawConsumer, regions: make(map[uint64]waterConsumerBinding)}
	rec.projection = optics
	var projected nodeRef
	if err := l.eachFullWaterPart(func(part *spatialPart) error {
		live, e := full.observeConsumerBinding(part)
		if e != nil {
			return e
		}
		if _, ok := rec.regions[live.instance]; ok {
			return errors.New("Water region repeats a physical consumer")
		}
		rec.regions[live.instance] = live
		if part.material == projected {
			return nil
		}
		projected = part.material
		prior := previous.priorWaterProjection(live)
		if prior != nil && *prior == optics {
			return nil
		}
		if !silvestris.X2() {
			prior = nil
		}
		return l.window.updateWaterProjection(part.material, optics, prior)
	}); err != nil {
		full.failure = err
		return false, err
	}
	if err := l.bindCurrentWaterUV(binding); err != nil {
		full.failure = err
		return false, err
	}

	l.waterUV = binding
	l.recordWaterSample()
	full.frame = publication.Frame
	cold, err := l.lowerCurrentWaterPairForFrame(publication, pair, &full.targets, frame, upload)
	if err != nil {
		full.failure = err
		return false, err
	}
	if err = l.armCurrentWater(full, rec, &cold); err != nil {
		err = errors.Join(err, cold.release())
		full.failure = err
		return false, err
	}
	full.cold = &cold
	full.recorded = rec

	return true, nil
}

func (l *Land) RecordCurrentWaterDraw(publication *presentation.UnitFramePublication) (err error) {
	if l == nil || l.window == nil {
		return errors.New("Water recording lost its Window")
	}
	if err = l.window.check(); err != nil {
		return err
	}
	full, err := l.fullWaterSource()
	if err != nil {
		return err
	}
	cold := full.cold
	if cold == nil {
		return errors.New("Water recording has no cold pair")
	}
	full.cold = nil
	defer func() {
		if cleanup := cold.release(); cleanup != nil {
			err = errors.Join(err, cleanup)
		}
		if err != nil {
			full.failure = err
		}
	}()
	if publication == nil || l.appliedUnits.publication != publication || full.frame != publication.Frame {
		return errors.New("Water recording changed its applied Unit frame")
	}
	rec := full.recorded
	if rec == nil || rec.owner != l || rec.publication != publication || rec.consumer != cold.consumer || rec.consumer != l.window.drawConsumer || rec.early != cold.early {
		return errors.New("Water recording changed its pre-draw consumer")
	}
	if rec.roles, err = cold.recordSelectedRoles(l.window, publication, &full.targets); err != nil {
		return err
	}
	prepared, err := cold.prepareWaterPair(rec, full.textures.generation)
	if err != nil {
		return err
	}
	full.applied, full.prepared = publication, prepared
	if rec.emptyView != nil {
		return l.checkEmptyWater(rec, false)
	}
	return l.armCurrentWaterGeometry(rec)
}

func (l *Land) waterPlotDrawAlive(publication *presentation.UnitFramePublication) (bool, error) {
	owner := l.plotPublications
	frame := publication.Frame
	if owner == nil || owner.incarnation != frame.Incarnation || owner.window != l.window ||
		owner.poseDomain != PlotPoseSource || len(owner.retiredThrough) == 0 {
		return true, nil
	}
	if err := l.plotContinuationError(); err != nil {
		return false, err
	}
	for _, selection := range [2]*presentation.WaterSelection{publication.Reflection, publication.Refraction} {
		if selection == nil || selection.Incarnation != frame.Incarnation || selection.Ordinal != frame.Ordinal {
			continue
		}
		for i, image := range selection.Images {
			for _, caster := range image.Casters {
				if caster.Kind != presentation.WaterPlotParent {
					continue
				}
				if through, ok := owner.retiredThrough[caster.Serial]; ok && caster.Generation <= through {
					if err := selection.CheckDraws(i); err != nil {
						return false, err
					}
					return false, nil
				}
			}
		}
	}
	return true, nil
}

func (l *Land) currentWaterPlotOwner(publication *presentation.UnitFramePublication, caster presentation.WaterCaster) (*plotNodes, error) {
	if caster.Kind != presentation.WaterPlotParent || publication == nil ||
		l.plotPublications == nil || l.units == nil ||
		l.plotPublications.window != l.window ||
		l.plotPublications.incarnation != publication.Frame.Incarnation ||
		l.plotPublications.poseDomain != PlotPoseSource ||
		l.plotFrameOrdinal != publication.Frame.Ordinal || l.plotFrameCamera != publication.Frame.Camera {
		return nil, errors.New("Water Plot selection has no same-frame existing Window execution owner")
	}
	if err := l.plotContinuationError(); err != nil {
		return nil, err
	}
	owner := l.plotPublications
	if generation, retired := owner.retiredThrough[caster.Serial]; retired && caster.Generation <= generation {
		return nil, fmt.Errorf("Water Plot selection refers to a retired physical generation (frame %d, plot %d, selected %d, retired through %d)",
			publication.Frame.Ordinal, caster.Serial, caster.Generation, generation)
	}
	node := l.units.plotOwners[placedModelOwner{serial: caster.Serial}]
	if node == nil || node.current == nil || node.current.released ||
		node.current.parent == nil || node.current.parentExecution == nil ||
		node.current.source == nil || node.current.source.Parent == nil ||
		node.current.publicationKey != (plotActorPublicationKey{serial: caster.Serial, generation: caster.Generation}) {
		return nil, errors.New("Water Plot selection differs from the actual retained Parent execution")
	}

	return node, nil
}

func (r *currentWaterRecording) priorWaterProjection(live waterConsumerBinding) *waterOptics {
	if r == nil || !r.endChecked {
		return nil
	}
	prior, ok := r.regions[live.instance]
	if !ok || prior != live {
		return nil
	}
	return &r.projection
}
