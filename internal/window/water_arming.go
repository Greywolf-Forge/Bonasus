//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
)

func (l *Land) armCurrentWater(full *fullWaterMaterial, rec *currentWaterRecording, cold *currentWaterColdPair) error {
	w := l.window
	if err := cold.check(w, rec.publication, &full.targets); err != nil {
		return err
	}
	if rec.owner != l || rec.consumer != cold.consumer || rec.early != cold.early ||
		rec.consumer.source == nil || rec.consumer.endCheck == nil ||
		!w.normalCallbackAttempted || w.drawFailure != nil {
		return errors.New("Water needs the attached normal consumer")
	}
	if len(rec.regions) == 0 {
		proof, err := l.observeEmptyWater(rec)
		if err != nil {
			return err
		}
		rec.emptyView = &proof
	}
	for i := range cold.packets {
		if cold.packets[i].filteredFor != full {
			return errors.New("Water packet lacks its complete filtered material traversal")
		}
		if err := cold.packets[i].includeWaterGround(); err != nil {
			return err
		}
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return err
	}
	physical, err := r.native.observeSourceRenderWindow()
	if err != nil {
		return err
	}
	n := physical.normal
	if !physical.known || physical.identity != r.identity || physical.physicalScopeActive || physical.selectedGroup != 0 ||
		r.frame != nil || r.entered() || !n.available || !n.known || !n.registered || n.cleanupPending || n.failure != 0 ||
		w.drawConsumer != rec.consumer || w.drawFrame != cold.progress || w.drawFailure != nil {
		return errors.New("Water arming lost the idle physical callback registration")
	}
	if rec.early != nil {
		if rec.target != rec.early.target {
			return errors.New("Water V2 arming changed the acquired ordinary consumer target")
		}
		if err := r.validateEarlyAt(l, rec.early, physical, 0); err != nil {
			return err
		}
	} else if n.active || w.normalCallbackV2 || r.early != nil || r.earlyPending != nil {
		return errors.New("Water legacy arming requires its original idle normal callback")
	}
	return l.visitRecordedWaterMaterials(full, rec, func(part *spatialPart, _ waterConsumerBinding) error {
		s := scene{w: w}
		s.set(part.material, "set_shader_parameter", "water_captures_ready", float64(1))
		return s.err
	})
}

func (packet *currentWaterRolePacket) preparedCapture(p *SourceNormalProduction, generation uint64) (fxcontract.WaterCapturePreparedV2, error) {
	var zero fxcontract.WaterCapturePreparedV2
	t, g, selection := packet.target, packet.group, packet.selection
	if packet.filteredFor == nil || t == nil || selection == nil || packet.publication == nil || !waterGroupMatchesTarget(t.initial, g) || g.selected ||
		!p.completed || p.targetOwner != t || p.reference.group != t.initial.group || p.reference.texture != g.image || p.reference.renderTarget != g.target ||
		p.draw.operationCount != int64(len(packet.operations)) || p.draw.operationsCompleted != p.draw.operationCount ||
		!p.draw.provenanceKnown || p.draw.provenanceError != "" {
		return zero, errors.New("Water lacks a complete typed write for its selected packet")
	}
	write, err := waterProducerWrite(p.draw.producer)
	if err != nil {
		return zero, err
	}
	c := fxcontract.WaterCapturePreparedV2{
		Role: selection.Role, Format: fxcontract.CaptureRGBA8, Projection: fxcontract.WaterProjection,
		Target:   fxcontract.WaterTargetBindingV2{Window: g.window, Group: t.initial.group, Image: g.image, Camera: g.camera, ResourceGeneration: generation},
		Producer: &write, Width: g.width, Height: g.height, MipLevels: 1,
		WorldToTexture: selection.View.WorldToTexture,
	}
	switch {
	case selection == packet.publication.Reflection && selection.Role == fxcontract.CaptureReflection:
		c.Alpha, c.Selection = fxcontract.ReflectionCoverage, fxcontract.ReflectionSelection
	case selection == packet.publication.Refraction && selection.Role == fxcontract.CaptureRefraction:
		c.Alpha, c.Selection = fxcontract.RefractionAlpha, fxcontract.RefractionSelection
	default:
		return zero, errors.New("Water packet changed its published role")
	}

	c.VisibilityFiltered, c.WaterExcluded = packet.filteredFor != nil, packet.filteredFor != nil
	return c, nil
}

func (cold *currentWaterColdPair) prepareWaterPair(rec *currentWaterRecording, generation uint64) (*fxcontract.WaterPreparedPairV2, error) {
	pub := rec.publication
	if pub == nil || rec.owner == nil || rec.owner.fullWater == nil || rec.owner.fullWater.recorded != rec {
		return nil, errors.New("Water lost its recorded publication owner")
	}
	selections := [2]*presentation.WaterSelection{pub.Reflection, pub.Refraction}
	pair := &fxcontract.WaterPreparedPairV2{Version: fxcontract.WaterFrameVersionV2}
	for i, dst := range []*fxcontract.WaterCapturePreparedV2{&pair.Reflection, &pair.Refraction} {
		packet := &cold.packets[i]
		if packet.filteredFor != rec.owner.fullWater || packet.publication != pub || packet.selection == nil || packet.selection != selections[i] {
			return nil, errors.New("Water lost its scoped publication before preparation")
		}
		s := packet.selection
		stamp := fxcontract.WaterPublicationV2{Incarnation: s.Incarnation, Ordinal: s.Ordinal, Viewer: s.Viewer, Team: s.Team}
		if i == 0 {
			pair.Publication = stamp
		}
		if stamp != pair.Publication || stamp.Incarnation != pub.Frame.Incarnation || stamp.Ordinal != pub.Frame.Ordinal {
			return nil, errors.New("Water producers differ in perspective or publication")
		}
		c, err := packet.preparedCapture(&rec.roles[i], generation)
		if err != nil {
			return nil, err
		}
		*dst = c
	}
	return pair, nil
}
