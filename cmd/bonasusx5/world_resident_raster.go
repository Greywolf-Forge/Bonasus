//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"time"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/silvestris"
	"bonasusx5/internal/window"
)

type residentWorld struct {
	uploadReserve           time.Duration
	blend                   worldPanBlend
	zoom                    *window.ResidentZoom
	excluded                *presentation.SpatialExclusions
	displayedPan            [2]float64
	panPlayer, panTeam      int
	panTarget, panDirection [2]float64
	travel                  [2]float64
	owner                   *window.Land
	world                   *worldObservation
	frame                   presentation.UnitFrame
	last, accepted          time.Time
	spacing, sampleCost     time.Duration
	panWindow               time.Duration
	regular                 time.Duration
	drawRemainder           time.Duration
	fastMotion, panning     bool
	staged                  bool
}

func (r *residentWorld) accept(draw *sourceTextureDrawCompletion, now time.Time) {
	reserve := r.uploadReserve
	player, team := r.panPlayer, r.panTeam
	previous, owner, accepted, cost := r.frame, r.owner, r.accepted, r.sampleCost
	*r = residentWorld{}
	if draw == nil || !draw.stepAccepted || draw.owner == nil || draw.world == nil || draw.world.surface == nil ||
		draw.ready == nil || draw.ready.value == nil || draw.ready.value != draw.publication ||
		draw.frame.RenderInterfaceOnly || draw.frame.CaptureWorld ||
		draw.frame.Incarnation == 0 || draw.frame.Ordinal == 0 || !draw.frame.Camera.PhysicalMain ||
		draw.frame.Incarnation != draw.world.unitIncarnation || draw.ready.mark != draw.world.unitMark {
		return
	}
	*r = residentWorld{owner: draw.owner, world: draw.world, frame: draw.frame, last: now, accepted: now}

	if owner == r.owner && previous.Incarnation == r.frame.Incarnation && previous.Ordinal+1 == r.frame.Ordinal {
		r.uploadReserve = reserve
		r.staged = draw.staged
		if draw.staged && len(draw.publication.Partial) == 0 {
			r.excluded = draw.publication.Exclusions
		}
		r.zoom = draw.zoom
		if r.zoom != nil {
			r.zoom.Begin(now)
		}
		r.blend.origin = draw.panOrigin
		r.displayedPan = draw.panOrigin
		if draw.releasingPan {
			r.panPlayer, r.panTeam = player, team
			r.panDirection = draw.panOrigin
			for i, d := range draw.panOrigin {
				r.panTarget[i] = r.frame.Camera.Target[i] + d
			}
		}
		r.panning = r.zoom != nil || draw.panOrigin != ([2]float64{}) || previous.Camera.Target != r.frame.Camera.Target
		r.travel = window.RecentCameraPan(previous, r.frame)
		r.spacing, r.sampleCost = now.Sub(accepted), cost
		if !draw.panAt.IsZero() {

			r.drawRemainder = min(max(now.Sub(draw.panAt), 0), 2*residentPosePeriod)
		}
	}
}

func sameResidentView(prev, next *worldObservation) bool {
	return prev != nil && next != nil && next.sceneRevision > prev.sceneRevision &&
		prev.surface != nil && next.surface != nil && prev.unitIncarnation == next.unitIncarnation &&
		prev.camera == next.camera && prev.cameraMap == next.cameraMap && prev.lens == next.lens &&
		prev.renderMask == next.renderMask && prev.backdrop == next.backdrop &&
		prev.surface.MapDisplay() == next.surface.MapDisplay() &&
		prev.surface.Fog().Same(next.surface.Fog()) && prev.surface.SameCanvas(next.surface)
}

func (r *residentWorld) waitForTurnBegin(owner *window.Land, prev, next *worldObservation, incarnation uint32, ordinal uint64) bool {
	return prev != nil && next != nil && next.turn > prev.turn && owner != nil &&
		owner == r.owner && r.world == prev && r.frame.Camera.PhysicalMain &&
		incarnation != 0 && incarnation == prev.unitIncarnation && r.frame.Incarnation == incarnation &&
		ordinal != 0 && r.frame.Ordinal == ordinal && sameResidentView(prev, next) &&
		prev.surface.Fog() != nil && prev.surface.GridMode() == next.surface.GridMode()
}

func (r *residentWorld) reconcile(owner *window.Land, next *worldObservation) {
	prev := r.world
	if owner == nil || owner != r.owner || prev == nil || next == nil || next == prev ||
		prev.unitMark != next.unitMark ||
		prev.sourceVisualRevision != next.sourceVisualRevision || prev.sourceMotionCount != next.sourceMotionCount ||
		prev.turn != next.turn || prev.localTurn != next.localTurn || !sameResidentView(prev, next) {
		return
	}
	r.world = next
}

func (r *residentWorld) due(now time.Time, owner *window.Land, world *worldObservation, pending *pendingSceneFrame) bool {
	return pending != nil && !pending.entered && pending.failure == nil &&
		!pending.frame.RenderInterfaceOnly && !pending.frame.CaptureWorld &&
		r.frame.Incarnation == pending.frame.Incarnation && r.frame.Ordinal+1 == pending.frame.Ordinal &&
		r.frame.Camera.Width == pending.frame.Camera.Width && r.frame.Camera.Height == pending.frame.Camera.Height &&
		r.installedDue(now, owner, world)
}

func (r *residentWorld) dueBeforePost(now time.Time, owner *window.Land, world *worldObservation, incarnation uint32, ordinal uint64) bool {
	return r.frame.Incarnation == incarnation && r.frame.Ordinal == ordinal &&
		r.installedDue(now, owner, world)
}

func (r *residentWorld) installedDue(now time.Time, owner *window.Land, world *worldObservation) bool {
	if owner == nil || r.owner != owner || r.world == nil || world == nil ||
		r.world.surface != world.surface || r.world.sceneRevision != world.sceneRevision ||
		r.world.unitMark != world.unitMark || r.frame.Incarnation != world.unitIncarnation {
		return false
	}
	if r.fastMotion {
		return now.Sub(r.last) >= r.period()
	}

	regular := r.regular
	if regular == 0 {
		regular = menuFramePeriod
	}
	return now.Sub(r.last) >= regular*4/5
}

const residentPosePeriod = time.Second / 120

const residentBankPeriod = time.Second / 90

func (r *residentWorld) heavyBank() bool {
	return r.staged && r.spacing >= 6*residentPosePeriod
}

func (r *residentWorld) uploadPeriod() time.Duration {
	if r.heavyBank() {
		return residentBankPeriod
	}
	return residentPosePeriod
}

func (r *residentWorld) continuousPan() bool {
	return r.fastMotion && r.panning && r.frame.Delta >= 1.0/30 &&
		r.sampleCost > 0 && r.sampleCost <= residentPosePeriod
}

func (r *residentWorld) period() time.Duration {

	if r.accepted == r.last && r.frame.Delta >= 1.0/80 && r.frame.Delta < 1.0/30 {
		if r.panning && !r.staged && r.spacing >= 2*residentPosePeriod && r.sampleCost > 0 {

			span := min(r.spacing/2, r.panWindow-r.sampleCost-2*time.Millisecond) - r.sampleCost
			return max(residentPosePeriod/2, min(span, 3*residentPosePeriod/4))
		}
		return residentPosePeriod / 2
	}
	if r.continuousPan() {
		if r.heavyBank() {
			return min(residentPosePeriod, max(residentPosePeriod/2, 2*r.sampleCost))
		}
		return min(residentPosePeriod, max(residentPosePeriod/2, r.sampleCost+time.Millisecond))
	}
	return residentPosePeriod
}

const residentServiceInterval = 2 * time.Millisecond

func (r *residentWorld) nextDelay(now time.Time) time.Duration {
	idle := residentServiceInterval
	if r.continuousPan() {
		idle = time.Millisecond
	}
	return max(idle, r.last.Add(r.period()).Sub(now))
}

func (r *residentWorld) cappedDelay(now time.Time) time.Duration {
	if r.last == r.accepted || r.regular <= 0 || r.sampleCost+residentServiceInterval <= r.regular {
		return 0
	}
	return max(0, r.sampleCost+residentServiceInterval-now.Sub(r.last))
}

func (r *residentWorld) nextTick(timer *time.Timer, regular <-chan time.Time, owner *window.Land, uncapped bool) <-chan time.Time {
	r.fastMotion = uncapped && owner != nil && r.owner == owner && owner.CanSampleResidentMotion(r.frame, r.panning)
	if !r.fastMotion {
		if owner == nil || r.owner != owner || r.world == nil {
			return regular
		}
		if !uncapped {
			if wait := r.cappedDelay(time.Now()); wait > 0 {
				timer.Reset(wait)
				return timer.C
			}
			return regular
		}

		timer.Reset(max(residentServiceInterval, time.Until(r.last.Add(time.Second/60-time.Millisecond))))
		return timer.C
	}
	timer.Reset(r.nextDelay(time.Now()))
	return timer.C
}

type residentSample struct {
	CameraSampleNS int64                `json:",omitempty"`
	BudgetNS       int64                `json:",omitempty"`
	Phases         *window.UploadTiming `json:",omitempty"`
	PanX, PanY     float64              `json:",omitempty"`
	displayCameraSample
	StartNS, EndNS int64
	Completed      uint64
	Queued         bool
	Upload         bool    `json:",omitempty"`
	PosePhase      float32 `json:",omitempty"`
}

func (r *residentWorld) step(w *window.Window, now time.Time, pending *pendingSceneFrame, scroll *worldDisplayScroll, allowed bool, fp *frameProfile, row *frameSample) (bool, error) {
	var before window.DrawProgress
	measure := fp != nil && (row != nil || pending == nil && fp.stop.IsZero() && fp.lastDraw != 0)
	if measure {
		var err error
		before, err = w.DrawProgress()
		if err != nil {
			return false, err
		}
	}
	var pan [2]float64
	if pending != nil {
		if err := scroll.clock.observe(w, r, now, allowed); err != nil {
			return false, err
		}
		var err error
		if allowed && pending.navigation != nil && scroll.matches(r) && silvestris.GPU() {

			r.zoom, err = r.owner.AdvanceZoom(r.frame, r.zoom, r.excluded, r.displayedPan, scroll.clock.zoomPan(r), scroll.clock.expected(r), now, scroll.span(r), now.Sub(r.accepted))
			if err != nil {
				return false, err
			}
			if r.excluded != nil && r.owner.HasBoundCamera(pending.frame.Ordinal) {
				r.excluded = nil
			}
		}
		if r.zoom == nil {
			pan, err = scroll.preview(w, r, pending, now, allowed)
			if err != nil {
				return false, err
			}
		}
	}
	phase, err := r.owner.AdvanceResidentPoses(r.frame, now.Sub(r.accepted))
	if err != nil {
		return false, err
	}
	waiting := pending != nil && r.panning && !r.owner.HasBoundCamera(pending.frame.Ordinal)
	if pending != nil && !waiting && r.zoom == nil && r.period() < residentPosePeriod && r.fastMotion && pan == ([2]float64{}) && phase == 0 {
		r.panning, r.last = false, now
		return false, nil
	}
	closed, err := w.StepResident()
	if err != nil || closed {
		return closed, err
	}

	if r.zoom == nil {
		r.displayedPan = r.owner.DisplayedPan(r.frame)
	}
	r.panning = waiting || r.zoom != nil || pan != ([2]float64{})
	r.last = now
	r.sampleCost = time.Since(now)
	if measure {
		after, err := w.DrawProgress()
		if err != nil {
			return false, err
		}
		fp.observeDraw(after.Completed, time.Since(fp.start).Nanoseconds(), "resident")
		sample := residentSample{
			StartNS: now.Sub(fp.start).Nanoseconds(), EndNS: time.Since(fp.start).Nanoseconds(),
			Completed: after.Completed - before.Completed, Queued: pending.queuedForReplay(), PosePhase: phase,
			PanX: pan[0], PanY: pan[1], displayCameraSample: sampleDisplayCamera(r.owner),
		}
		if pending == nil {
			fp.BetweenFrames = append(fp.BetweenFrames, sample)
		} else {
			row.Resident = append(row.Resident, sample)
		}
	}
	return false, nil
}

func (r *residentWorld) uploadBudget(first bool) time.Duration {
	limit := 5 * time.Millisecond
	if r.heavyBank() {
		limit = 7 * time.Millisecond
	}
	if first {
		limit = 2 * time.Millisecond
	}
	return min(limit, max(time.Millisecond, r.uploadPeriod()-max(r.sampleCost, r.uploadReserve)))
}

func (r *residentWorld) recordUpload(interval, work time.Duration) {
	cost := min(r.uploadPeriod(), max(0, interval-work))
	r.uploadReserve = max(cost, r.uploadReserve+(cost-r.uploadReserve)/4)
}

func (r *residentWorld) upload(w *window.Window, x *window.UnitUpload, frame presentation.UnitFrame, clock *worldScrollClock, fp *frameProfile, row *frameSample) (bool, error) {
	travel := x.CameraTranslation()
	var before window.DrawProgress
	if row != nil {
		var err error
		before, err = w.DrawProgress()
		if err != nil {
			return false, err
		}
	}

	var shown [2]float64
	var sampled time.Time
	sample := func(now time.Time) ([2]float64, error) {
		sampled = now
		if err := clock.observe(w, r, now, true); err != nil {
			return [2]float64{}, err
		}
		if r.zoom != nil {
			r.zoom.TrackPan(r.frame, clock.zoomPan(r), clock.expected(r))
		}
		shown = r.blend.shown
		if delta, ok := clock.offset(frame); ok && window.WithinScrollRange(delta, frame.PlotSize) {
			shown = [2]float64{travel[0] + delta[0], travel[1] + delta[1]}
			r.blend.shown = shown
			r.panPlayer, r.panTeam = clock.player, clock.team
		} else if travel != ([2]float64{}) {
			if r.blend.span > 0 {
				pos := r.blend.advance(now.Sub(r.accepted), r.blend.span)
				for i := range travel {
					shown[i] = r.blend.origin[i] + (travel[i]-r.blend.origin[i])*float64(pos)/float64(r.blend.span)
				}
				r.blend.shown = shown
			} else {
				shown = travel
			}
		} else {
			shown = [2]float64{}
		}
		return shown, nil
	}
	for first := true; ; first = false {
		budget := r.uploadBudget(first)
		now := time.Now()
		done, closed, err := x.Step(budget, r.zoom, sample)
		timing := x.Timing()
		r.recordUpload(time.Since(now), timing.Work())
		if err != nil || closed {
			return closed, err
		}
		if row != nil {
			after, err := w.DrawProgress()
			if err != nil {
				return false, err
			}
			fp.observeDraw(after.Completed, time.Since(fp.start).Nanoseconds(), "upload")
			row.Resident = append(row.Resident, residentSample{
				StartNS: now.Sub(fp.start).Nanoseconds(), EndNS: time.Since(fp.start).Nanoseconds(),
				Completed: after.Completed - before.Completed, Upload: true, CameraSampleNS: sampled.Sub(fp.start).Nanoseconds(), BudgetNS: int64(budget), Phases: &timing,
				PanX: shown[0], PanY: shown[1], displayCameraSample: sampleDisplayCamera(r.owner),
			})
			before = after
		}
		if done {

			return false, clock.observe(w, r, time.Now(), true)
		}
	}
}

type displayCameraSample struct {
	DisplayEyeZ                    float64 `json:",omitempty"`
	DisplayTargetX, DisplayTargetY float64 `json:",omitempty"`
}

func sampleDisplayCamera(l *window.Land) displayCameraSample {
	if f := l.DisplayProjection().Perspective; f != nil {
		return displayCameraSample{f.Eye[2], f.Target[0], f.Target[1]}
	}
	return displayCameraSample{}
}
