//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"

	"bonasusx5/internal/fxcontract"
	"bonasusx5/internal/presentation"
)

type currentWaterRecording struct {
	early       *SourceFrameV2
	owner       *Land
	publication *presentation.UnitFramePublication
	consumer    *drawConsumer
	regions     map[uint64]waterConsumerBinding
	projection  waterOptics
	emptyView   *emptyWaterView
	target      sourceViewportTarget
	roles       [2]SourceNormalProduction
	witness     waterSampleWitness

	endChecked bool
	geometry   waterGeometryObservation
}

func (l *Land) currentWaterWrites(full *fullWaterMaterial, pub *presentation.UnitFramePublication, end bool) ([2]SourceNormalProvenance, error) {
	var zero, out [2]SourceNormalProvenance
	w, rec := l.window, full.recorded
	if rec == nil || rec.owner != l || rec.publication != pub || pub == nil || full.applied != pub || full.frame != pub.Frame ||
		full.prepared == nil || rec.consumer == nil || rec.consumer != w.drawConsumer || rec.consumer.endCheck == nil ||
		rec.consumer.source == nil || rec.endChecked || !w.drawRunning || w.drawFailure != nil {
		return zero, errors.New("Water lost its single prepared consumer or publication")
	}
	if rec.early != nil {
		if rec.target != rec.early.target {
			return zero, errors.New("Water V2 sample check changed its acquired ordinary consumer target")
		}
		if err := l.checkSourceEarlyCommand(rec.early, end); err != nil {
			return zero, err
		}
	} else if w.normalCallbackV2 {
		return zero, errors.New("Water V2 sample check has no acquired-frame publication")
	}
	captures := [2]*fxcontract.WaterCapturePreparedV2{&full.prepared.Reflection, &full.prepared.Refraction}
	for i := range rec.roles {
		p := &rec.roles[i]
		target := &full.targets[i]
		if p.window != w || p.frame == nil || p.targetOwner != target || p.progress != w.drawFrame ||
			p.reference.group != target.initial.group || p.reference.texture != target.initial.image ||
			p.frame.normalEndCheckCalled != end || p.frame.last.closed != end || p.frame.last.active == end {
			return zero, errors.New("Water producer belongs to a different role or callback phase")
		}
		if rec.early != nil && (p.frame != rec.early.renderer.frame ||
			p.frame.earlyFrameID != rec.early.initial.id || p.frame.earlyConsumer != rec.early.initial.consumer ||
			p.frame.nonce != rec.early.initial.nonce) {
			return zero, errors.New("Water role write belongs to a different early frame")
		}
		v, err := p.QueryProvenance()
		if err != nil {
			return zero, err
		}
		if err = checkWaterWrite(v.Producer, captures[i].Producer); err != nil {
			return zero, err
		}
		out[i] = v
	}
	return out, nil
}

type WaterEndOutcome uint8

const (
	WaterEndUnknown WaterEndOutcome = iota
	WaterEndSampled
	WaterEndNoVisible
	WaterEndNoSurface
	WaterEndNoMesh
)

func (l *Land) CheckCurrentWaterSamples(publication *presentation.UnitFramePublication) error {
	outcome, err := l.CheckCurrentWaterEnd(publication)
	if err == nil && outcome != WaterEndSampled {
		return errors.New("Water sampled-only END cannot accept an unsampled outcome")
	}
	return err
}

func (l *Land) CheckCurrentWaterEnd(publication *presentation.UnitFramePublication) (WaterEndOutcome, error) {
	if l == nil || l.window == nil || publication == nil {
		return WaterEndUnknown, errors.New("Water sample check lost its Window or publication")
	}
	if err := l.window.check(); err != nil {
		return WaterEndUnknown, err
	}
	full, err := l.fullWaterSource()
	if err != nil {
		return WaterEndUnknown, err
	}
	if err = l.validatePreparedWater(full, publication); err != nil {
		return WaterEndUnknown, err
	}
	roles, err := l.currentWaterWrites(full, publication, true)
	if err != nil {
		return WaterEndUnknown, err
	}
	rec := full.recorded
	target, err := l.waterConsumerTarget(full)
	if err != nil || target != rec.target {
		return WaterEndUnknown, errors.Join(err, errors.New("Water END lost its prepared viewport or render target"))
	}
	zeroSamples := waterSamplesAbsent(&roles)
	rows := indexWaterSamples(&roles, target)
	var witness waterSampleWitness
	var observed waterSampleDiagnostic
	err = l.visitRecordedWaterMaterials(full, rec, func(part *spatialPart, live waterConsumerBinding) error {
		ready, e := l.window.shaderParameterFloat(part.material, "water_captures_ready")
		if e != nil || ready != 1 {
			return errors.Join(e, errors.New("Water material was not armed for this draw"))
		}
		if zeroSamples {
			return nil
		}
		rid := SourceRSMaterialRID(live.materialRID)
		material, e := rec.roles[0].QueryMaterialBinding(rid)
		if e != nil {
			return e
		}
		pair, e := rows.match(&roles, material, rid)
		if e != nil {
			return e
		}
		observed.observe(waterSampleMaterialObservation{
			instance: live.instance, materialRID: rid, uniformSet: material.UniformSet,
			indexedRows: [2]int{len(rows[0][material.UniformSet]), len(rows[1][material.UniformSet])}, partVisible: part.visible,
		})
		if witness.material == 0 {
			witness = pair
		}
		return nil
	})
	if err != nil {
		return WaterEndUnknown, err
	}
	var noDraw *sourceGeometryFrontier
	if rec.emptyView != nil {
		if !zeroSamples {
			return WaterEndUnknown, errors.New("Empty Water view unexpectedly sampled a target")
		}
		if err = l.checkEmptyWater(rec, true); err != nil {
			return WaterEndUnknown, err
		}
	} else if zeroSamples {
		noDraw, err = l.checkCurrentWaterNoDraw(rec, &roles)
		if err != nil {
			return WaterEndUnknown, fmt.Errorf("Water zero-sample END: %w", err)
		}
	} else if witness.material == 0 {
		return WaterEndUnknown, waterMissingConsumerError(&roles, rows, len(rec.regions), observed)
	}
	if l.fullWater != full || full.recorded != rec || full.applied != publication || l.appliedUnits.publication != publication ||
		l.window.drawConsumer != rec.consumer || l.window.drawFailure != nil || rec.roles[0].progress != l.window.drawFrame {
		return WaterEndUnknown, errors.New("Water END lost its original consumer during observation")
	}
	rec.witness = witness
	rec.geometry.noDraw = noDraw
	rec.endChecked = true
	if rec.emptyView != nil {
		return rec.emptyView.outcome, nil
	}
	if noDraw != nil {
		return WaterEndNoVisible, nil
	}
	return WaterEndSampled, nil
}

func (l *Land) visitRecordedWaterMaterials(full *fullWaterMaterial, rec *currentWaterRecording, visit func(*spatialPart, waterConsumerBinding) error) error {
	remaining := len(rec.regions)
	seen := make(map[uint64]bool, remaining)
	var last waterConsumerBinding
	err := l.eachFullWaterPart(func(part *spatialPart) error {
		live, e := full.observeConsumerBinding(part)
		if e != nil {
			return e
		}
		if seen[live.instance] || rec.regions[live.instance] != live {
			return errors.New("Water changed a designated region or sampler")
		}
		seen[live.instance] = true
		remaining--
		if live.material == last.material && live.materialRID == last.materialRID {
			return nil
		}
		last = live
		return visit(part, live)
	})
	if err != nil {
		return err
	}
	if remaining != 0 {
		return errors.New("Water lost a designated material region")
	}
	return nil
}

type waterSampleMaterialObservation struct {
	instance    uint64
	materialRID SourceRSMaterialRID
	uniformSet  SourceRDUniformSetRID
	indexedRows [2]int
	partVisible bool
}

const waterSampleDiagnosticExamples = 4

type waterSampleDiagnostic struct {
	total, count int
	materials    [waterSampleDiagnosticExamples]waterSampleMaterialObservation
}

func (a waterSampleMaterialObservation) less(b waterSampleMaterialObservation) bool {
	if a.uniformSet != b.uniformSet {
		return a.uniformSet < b.uniformSet
	}
	if a.instance != b.instance {
		return a.instance < b.instance
	}
	return a.materialRID < b.materialRID
}

func (d *waterSampleDiagnostic) observe(material waterSampleMaterialObservation) {
	d.total++
	at := 0
	for at < d.count && d.materials[at].less(material) {
		at++
	}
	if at == len(d.materials) {
		return
	}
	if d.count < len(d.materials) {
		d.count++
	}
	copy(d.materials[at+1:d.count], d.materials[at:d.count-1])
	d.materials[at] = material
}

func waterSampleIndexExamples(rows map[SourceRDUniformSetRID][]int) (sets [waterSampleDiagnosticExamples]SourceRDUniformSetRID, count int) {
	for set := range rows {
		at := 0
		for at < count && sets[at] < set {
			at++
		}
		if at == len(sets) {
			continue
		}
		if count < len(sets) {
			count++
		}
		copy(sets[at+1:count], sets[at:count-1])
		sets[at] = set
	}
	return sets, count
}

func waterMissingConsumerError(roles *[2]SourceNormalProvenance, rows waterSampleRows, regions int, materials waterSampleDiagnostic) error {
	reflection, reflectionCount := waterSampleIndexExamples(rows[0])
	refraction, refractionCount := waterSampleIndexExamples(rows[1])
	return fmt.Errorf("Water END lacks a designated consumer of both images: reflection_samples=%d refraction_samples=%d reflection_uniform_sets_total=%d reflection_uniform_sets_examples=%v reflection_uniform_sets_omitted=%d refraction_uniform_sets_total=%d refraction_uniform_sets_examples=%v refraction_uniform_sets_omitted=%d retained_regions=%d observed_regions=%d material_examples_omitted=%d material_examples=%+v",
		len(roles[0].Samples), len(roles[1].Samples),
		len(rows[0]), reflection[:reflectionCount], len(rows[0])-reflectionCount,
		len(rows[1]), refraction[:refractionCount], len(rows[1])-refractionCount,
		regions, materials.total, materials.total-materials.count, materials.materials[:materials.count])
}
