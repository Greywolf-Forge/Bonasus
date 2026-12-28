//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"sort"
)

type waterGeometryObservation struct {
	attempted bool
	camera    nodeRef
	arm       sourceGeometryFrontier
	err       error
	noDraw    *sourceGeometryFrontier
}

func waterGeometryOwner(rec *currentWaterRecording, end bool) (*sourceRendererFrameOwner, error) {
	if rec == nil || rec.owner == nil || rec.owner.window == nil || !rec.target.child() {
		return nil, errors.New("Water geometry frontier lost its current consumer")
	}
	var owner *sourceRendererFrameOwner
	for i := range rec.roles {
		p := &rec.roles[i]
		r, err := p.provenanceOwner()
		if err != nil {
			return nil, err
		}
		if r.native != rec.owner.window || p.frame.normalEndCheckCalled != end ||
			p.frame.last.closed != end || p.frame.last.active == end ||
			p.frame.last.rd.recordingSerial <= 0 ||
			(i != 0 && (r != owner || p.frame != rec.roles[0].frame ||
				p.draw.producer.CommandFrame != rec.roles[0].draw.producer.CommandFrame)) {
			return nil, errors.New("Water geometry frontier is outside its same physical callback")
		}
		owner = r
	}
	return owner, nil
}

func geometryFrontierArmMatches(arm sourceGeometryFrontier, target sourceViewportTarget,
	token, serial, commandFrame int64, objects []uint64) error {
	if !arm.Called || !arm.Armed || !arm.Known || arm.Complete || arm.Error != "" ||
		!arm.PhysicalRecordingOnly || arm.Window != target.window ||
		arm.ConsumerViewport != target.viewport || arm.ConsumerRenderTarget != target.target ||
		arm.Token != token || token <= 0 || arm.RecordingSerial != serial || serial <= 0 ||
		arm.CommandFrame != commandFrame || commandFrame < 0 || arm.Camera == 0 || arm.Scenario == 0 ||
		arm.CullComplete || arm.RendererComplete || arm.CameraClosed || arm.ViewportClosed ||
		len(objects) == 0 || len(objects) > 64 || len(arm.Instances) != len(objects) {
		return errors.New("Water geometry arm did not bind this exact unfinished recording")
	}
	wanted := make(map[uint64]bool, len(objects))
	for _, id := range objects {
		if id == 0 || wanted[id] {
			return errors.New("Water geometry arm repeats a designated ObjectID")
		}
		wanted[id] = true
	}
	rids := make(map[uint64]bool, len(objects))
	for _, row := range arm.Instances {
		if !wanted[row.ObjectID] || row.Instance == 0 || rids[row.Instance] ||
			row.Status != "unknown" || row.CullSeen || row.CullAdmitted || len(row.Draws) != 0 {
			return errors.New("Water geometry arm changed a designated live instance")
		}
		delete(wanted, row.ObjectID)
		rids[row.Instance] = true
	}
	return nil
}

func (l *Land) armCurrentWaterGeometry(rec *currentWaterRecording) error {
	if _, err := waterGeometryOwner(rec, false); err != nil {
		return err
	}
	if rec.geometry.attempted {
		return errors.New("Water geometry frontier was already attempted")
	}
	rec.geometry.attempted = true
	if l.units == nil || l.units.camera == nil {
		rec.geometry.err = errors.New("Water has no retained ordinary camera for a no-draw proof")
		return nil
	}
	rec.geometry.camera = l.units.camera
	if len(rec.regions) == 0 || len(rec.regions) > 64 {
		rec.geometry.err = errors.New("Water no-draw selectors are outside the R6 1..64 contract")
		return nil
	}
	objects := make([]uint64, 0, len(rec.regions))
	for id := range rec.regions {
		objects = append(objects, id)
	}
	sort.Slice(objects, func(i, j int) bool { return objects[i] < objects[j] })
	p := &rec.roles[0]
	var unwind error
	rec.geometry.arm, rec.geometry.err, unwind = l.window.armSourceGeometryFrontier(
		p.token, rec.target.viewport, rec.geometry.camera, objects)
	_, after := waterGeometryOwner(rec, false)
	if err := errors.Join(unwind, after, l.window.check()); err != nil {
		return err
	}
	if l.units == nil || l.units.camera != rec.geometry.camera {
		return errors.New("Water camera owner changed during geometry arming")
	}
	if rec.geometry.err == nil {
		rec.geometry.err = geometryFrontierArmMatches(rec.geometry.arm, rec.target, p.token,
			p.frame.last.rd.recordingSerial, p.draw.producer.CommandFrame, objects)
	}
	return nil
}

func waterSamplesAbsent(roles *[2]SourceNormalProvenance) bool {
	return roles != nil && len(roles[0].Samples) == 0 && len(roles[1].Samples) == 0
}

func waterGeometryCulled(arm, got sourceGeometryFrontier) error {
	if !arm.Called || !arm.Armed || !arm.Known || arm.Complete || arm.Error != "" ||
		!got.Called || !got.Armed || !got.Known || !got.Complete || got.Error != "" ||
		!got.PhysicalRecordingOnly || !got.CullComplete || !got.RendererComplete ||
		!got.CameraClosed || !got.ViewportClosed || got.Window != arm.Window ||
		got.Token != arm.Token || got.RecordingSerial != arm.RecordingSerial ||
		got.CommandFrame != arm.CommandFrame || got.ConsumerViewport != arm.ConsumerViewport ||
		got.ConsumerRenderTarget != arm.ConsumerRenderTarget || got.Camera != arm.Camera ||
		got.Scenario != arm.Scenario || len(arm.Instances) == 0 ||
		len(got.Instances) != len(arm.Instances) {
		return errors.New("Water no-draw frontier is incomplete or belongs to another recording")
	}
	wanted := make(map[uint64]uint64, len(arm.Instances))
	for _, row := range arm.Instances {
		if row.ObjectID == 0 || row.Instance == 0 || wanted[row.ObjectID] != 0 {
			return errors.New("Water no-draw arm contains an invalid designated identity")
		}
		wanted[row.ObjectID] = row.Instance
	}
	for _, row := range got.Instances {
		if row.Instance == 0 || wanted[row.ObjectID] != row.Instance || row.Status != "culled" ||
			!row.CullSeen || row.CullAdmitted || len(row.Draws) != 0 {
			return errors.New("Water no-draw frontier lacks an actual culled result for every designated instance")
		}
		switch row.Reason {
		case "native_visible_false", "visibility_dependency", "layer_mask",
			"frustum", "visibility_range_or_parent", "occlusion":
		default:
			return fmt.Errorf("Water no-draw frontier has an unresolved reason: %q", row.Reason)
		}
		delete(wanted, row.ObjectID)
	}
	return nil
}

func (l *Land) checkCurrentWaterNoDraw(rec *currentWaterRecording, roles *[2]SourceNormalProvenance) (*sourceGeometryFrontier, error) {
	if !waterSamplesAbsent(roles) {
		return nil, errors.New("Water no-draw proof cannot replace a positive or unpaired sample")
	}
	if rec == nil {
		return nil, errors.New("Water no-draw check lost its recording")
	}
	if rec.endChecked || !rec.geometry.attempted || rec.geometry.err != nil {
		return nil, errors.Join(rec.geometry.err, errors.New("Water has no unconsumed geometry arm for zero-sample END"))
	}
	if _, err := waterGeometryOwner(rec, true); err != nil {
		return nil, err
	}
	if l.units == nil || l.units.camera != rec.geometry.camera {
		return nil, errors.New("Water no-draw check changed its retained camera owner")
	}
	arm := rec.geometry.arm
	p := &rec.roles[0]
	if arm.Token != p.token || arm.RecordingSerial != p.frame.last.rd.recordingSerial ||
		arm.CommandFrame != roles[0].Producer.CommandFrame || arm.CommandFrame != roles[1].Producer.CommandFrame {
		return nil, errors.New("Water no-draw check changed its producer recording")
	}
	got, err := l.window.querySourceGeometryFrontier(p.token, rec.target.viewport, arm.Camera)
	_, after := waterGeometryOwner(rec, true)
	if err = errors.Join(err, after, l.window.check()); err != nil {
		return nil, err
	}
	if l.units == nil || l.units.camera != rec.geometry.camera {
		return nil, errors.New("Water camera owner changed during no-draw observation")
	}
	if err = waterGeometryCulled(arm, got); err != nil {
		return nil, err
	}
	return &got, nil
}
