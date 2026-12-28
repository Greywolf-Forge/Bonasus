//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"math"
	"time"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/window"
)

type worldDisplayScroll struct {
	clock              worldScrollClock
	owner              *window.Land
	incarnation        uint32
	ordinal            uint64
	basis              presentation.MainCameraScroll
	held               time.Time
	interval, previous time.Duration
	delta              [2]float64
}

func (s *worldDisplayScroll) coverage(r *residentWorld, frame presentation.UnitFrame, nav *worldCameraNavigation) presentation.ViewTravel {
	f := frame.Camera
	if nav == nil || !nav.Allowed || !nav.Focused || nav.Input.Alt || nav.Input.Incarnation != frame.Incarnation ||
		r.owner == nil || !s.matches(r) || r.frame.Incarnation != frame.Incarnation || r.frame.Ordinal+1 != frame.Ordinal ||
		frame.CaptureWorld || frame.RenderInterfaceOnly || !f.PhysicalMain || f.Orthographic || f.FlightMouse ||
		f.Width != int(nav.Input.Width) || f.Height != int(nav.Input.Height) {
		return presentation.ViewTravel{}
	}

	span := 2*max(r.spacing, s.interval, time.Second/60) + time.Second/60
	seconds := span.Seconds()
	if s.basis.Speed > 0 {
		seconds += float64(frame.PlotSize) / float64(s.basis.Speed)
	}
	d := s.basis.Coverage(nav.Input.Input, f.Width, f.Height, seconds, window.ScrollRange(frame.PlotSize))
	expected := s.clock.expected(r)
	if d == ([2]float32{}) && expected != nil {

		remaining := [2]float64{}
		for i := range remaining {
			remaining[i] = float64(s.clock.track.Desired[i] - s.clock.submitted[i])
		}
		if window.WithinScrollRange(remaining, frame.PlotSize) {
			d = [2]float32{float32(remaining[0]), float32(remaining[1])}
		}
	}
	prev := r.frame.Camera
	v := presentation.ViewTravel{Forward: d, Origin: prev.Target, Distance: prev.FocusDistance, Request: prev.CameraRequestSerial}
	v.ObserveZoom = r.heavyBank() && r.zoom == nil && math.Hypot(float64(d[0]), float64(d[1])) <= float64(frame.PlotSize)/256
	if expected != nil {
		v.Prediction, v.Sampled = *expected, true
	}
	return v
}

func (s *worldDisplayScroll) complete(land *window.Land, pending *pendingSceneFrame, interval time.Duration) {
	last := time.Duration(0)
	if s.owner == land && s.incarnation == pending.frame.Incarnation && s.ordinal+1 == pending.frame.Ordinal {
		last = s.interval
	}
	*s = worldDisplayScroll{clock: s.clock}
	if nav := pending.navigation; nav != nil && nav.scroll.Speed > 0 {
		s.interval, s.previous = interval, last
		s.owner, s.incarnation, s.ordinal, s.basis = land, pending.frame.Incarnation, pending.frame.Ordinal, nav.scroll
	}
}

func (r *residentWorld) continuePan(offset [2]float64, elapsed, span time.Duration) [2]float64 {
	if !r.fastMotion || !r.panning || r.spacing <= 0 || r.spacing > time.Second/2 || elapsed <= 0 || span <= 0 {
		return offset
	}
	d := r.travel
	length, travel := math.Hypot(offset[0], offset[1]), math.Hypot(d[0], d[1])
	if !samePanDirection(offset, d) {
		return offset
	}

	if r.spacing < time.Second/30 && r.frame.Delta > 0 {
		span = max(1, time.Duration(float64(r.frame.Delta)*float64(time.Second)))
	}
	step := min(float64(r.frame.PlotSize)*.5, travel*float64(elapsed)/float64(span))
	if step <= length {
		return offset
	}
	return [2]float64{offset[0] * step / length, offset[1] * step / length}
}

type worldPanBlend struct {
	origin, shown        [2]float64
	last, position, span time.Duration
	continuous           bool
}

const panTick = time.Second / 100

func (s *worldDisplayScroll) continuousSpan(r *residentWorld, pending *pendingSceneFrame) time.Duration {
	nav := pending.navigation

	if !r.fastMotion || r.frame.Delta < 1.0/30 || r.spacing <= 0 || r.spacing > time.Second/2 || r.travel == ([2]float64{}) ||
		nav == nil || !nav.Allowed || !nav.Focused || nav.Input.Alt || nav.Input.Seconds < 1.0/30 ||
		nav.Input.Seconds != pending.frame.Delta {
		return 0
	}
	f := r.frame
	direction := s.basis.Preview(nav.Input.Input, f.Camera.Width, f.Camera.Height, float64(nav.Input.Seconds), f.PlotSize)
	if !samePanDirection(direction, r.travel) {
		return 0
	}
	if r.staged {
		return r.spacing
	}
	return time.Duration(float64(nav.Input.Seconds) * float64(time.Second))
}

func samePanDirection(a, b [2]float64) bool {
	dot := a[0]*b[0] + a[1]*b[1]
	return dot > 0 && dot >= .999*math.Hypot(a[0], a[1])*math.Hypot(b[0], b[1])
}

func (b *worldPanBlend) advance(elapsed, span time.Duration) time.Duration {
	b.continuous, b.span = true, span
	b.position = min(span, max(b.position, elapsed))
	return b.position
}

func (b *worldPanBlend) sample(elapsed, span time.Duration) time.Duration {
	if elapsed <= b.last {
		return b.position
	}
	step := min(elapsed-b.last, panTick)
	if left := span - b.last; left > 0 && b.last > b.position {
		step += min(step/2, time.Duration(float64(step)*float64(b.last-b.position)/float64(left)))
	}
	b.last, b.span = elapsed, span
	b.position = min(b.position+step, span)
	return b.position
}

func (b *worldPanBlend) join(preview, destination [2]float64) time.Duration {
	x, y := destination[0]-b.origin[0], destination[1]-b.origin[1]
	if length2 := x*x + y*y; length2 > 0 {
		progress := ((preview[0]-b.origin[0])*x + (preview[1]-b.origin[1])*y) / length2
		if progress < 1 {
			b.position = min(b.position, time.Duration(max(0, progress)*float64(b.span))+panTick)
		}
	}
	return b.position
}

func (b worldPanBlend) tail(travel [2]float64, plot float32) [2]float64 {
	var zero [2]float64
	if b.span <= 0 || travel == zero || b.shown == zero {
		return zero
	}
	dx, dy := travel[0]-b.shown[0], travel[1]-b.shown[1]
	left := math.Hypot(dx, dy)
	full := math.Hypot(travel[0]-b.origin[0], travel[1]-b.origin[1])
	if !(left > 0 && left < full && dx*(travel[0]-b.origin[0])+dy*(travel[1]-b.origin[1]) >= .999*left*full) {
		return zero
	}
	keep := left - full*float64(panTick)/float64(b.span)
	if b.continuous {

		keep = min(left, full*float64(b.span-b.position)/float64(b.span))
	}
	keep = min(float64(plot)*.5, keep)
	if keep <= 0 {
		return zero
	}
	return [2]float64{-dx * keep / left, -dy * keep / left}
}

func (s *worldDisplayScroll) span(r *residentWorld) time.Duration {

	if r.staged || s.interval <= 0 || r.frame.Delta < 1.0/30 {
		return r.spacing
	}

	interval := s.interval
	if r.fastMotion && s.previous >= time.Second/15 && s.previous <= time.Second/2 && interval <= time.Second/2 {
		interval = min(interval, s.previous+panTick)
	}
	return min(r.spacing, interval+residentPosePeriod)
}

func (s *worldDisplayScroll) matches(r *residentWorld) bool {
	return s.owner == r.owner && s.incarnation == r.frame.Incarnation && s.ordinal == r.frame.Ordinal
}

func (s *worldDisplayScroll) preview(w *window.Window, r *residentWorld, pending *pendingSceneFrame, now time.Time, allowed bool) ([2]float64, error) {
	nav := pending.navigation

	if !allowed || nav == nil || !s.matches(r) {
		return [2]float64{}, nil
	}
	if offset, ok := s.clock.offset(r.frame); ok {
		applied, err := r.owner.PanSampledView(r.frame, offset, s.clock.expected(r))
		if !applied || err != nil {
			return [2]float64{}, err
		}
		r.blend.shown = offset
		r.panPlayer, r.panTeam = nav.Player, nav.Team
		return offset, nil
	}
	span := s.span(r)
	age := now.Sub(r.accepted) + min(r.sampleCost, r.period())
	slow := r.fastMotion && span >= time.Second/15 && r.spacing <= time.Second/2
	if duration := s.continuousSpan(r, pending); duration > 0 {
		span = duration
		age = r.blend.advance(age, span)
	} else if slow {
		age = r.blend.sample(age, span)
		if r.blend.shown == ([2]float64{}) && s.delta == ([2]float64{}) && age > panTick {
			age = panTick
			r.blend.position = age
		}
	}

	if pending.started && (!r.fastMotion || !r.panning || r.owner.HasBoundCamera(pending.frame.Ordinal)) {

		if nav.Allowed && nav.Focused && !nav.Input.Alt && !nav.Input.Input.Ctrl && !nav.Input.Input.Shift &&
			!nav.Input.Input.PageUp && !nav.Input.Input.PageDown {
			f := r.frame
			elapsed := now.Sub(r.accepted)
			if r.blend.continuous {
				f.Delta = float32(span.Seconds())
				elapsed = age
			} else if r.fastMotion && r.spacing > 0 && r.spacing <= time.Second/2 &&
				(slow || r.frame.Delta >= 1.0/30 || r.period() < residentPosePeriod) {

				f.Delta = float32(s.span(r).Seconds())
				elapsed = age
			} else if s.interval > 0 && s.interval.Seconds() < float64(f.Delta) {

				f.Delta = float32(s.interval.Seconds())
			}
			if slow && !r.blend.continuous && r.blend.shown == ([2]float64{}) && s.delta != ([2]float64{}) {
				if goal, ok := r.owner.BoundCameraPan(f, pending.frame.Ordinal); ok {
					elapsed = r.blend.join(s.delta, goal)
				}
			}
			pan, err := r.owner.PanBoundView(f, pending.frame.Ordinal, elapsed, r.blend.origin)
			if (slow || r.blend.continuous) && pan != ([2]float64{}) && err == nil {
				r.blend.shown = pan
				r.panPlayer, r.panTeam = nav.Player, nav.Team
			}
			return pan, err
		}
		return [2]float64{}, nil
	}
	var offset [2]float64
	if nav.Allowed && nav.Focused && !r.frame.Camera.FlightMouse {
		alt, ctrl, shift, err := w.Modifiers()
		if err != nil {
			return offset, err
		}
		if !alt && !ctrl && !shift {
			sample, err := r.owner.ReadCameraNavigation(false, false, false)
			if err != nil {
				return offset, err
			}
			if sample.Focused {
				if s.held.IsZero() {
					s.held = r.last
				}
				f := r.frame
				held := now.Sub(s.held)
				if slow {
					held = min(held, age)
				}
				offset = s.basis.Preview(sample.Input, f.Camera.Width, f.Camera.Height, held.Seconds(), f.PlotSize)
				lead := held + min(r.sampleCost, r.period())
				if r.blend.continuous {
					lead = age
				} else if slow {
					lead = min(lead, age)
				}
				offset = r.continuePan(offset, lead, span)
			}
		}
	}
	if offset == ([2]float64{}) {
		s.held = time.Time{}
	}
	if origin := r.blend.origin; origin != ([2]float64{}) && span > 0 {
		age = min(age, span)
		for i, v := range origin {
			offset[i] += v * (1 - float64(age)/float64(span))
		}
		if d, limit := math.Hypot(offset[0], offset[1]), float64(r.frame.PlotSize)*.5; d > limit {
			for i := range offset {
				offset[i] *= limit / d
			}
		}
	}

	if slow {
		previous := s.delta[0]*r.travel[0] + s.delta[1]*r.travel[1]
		next := offset[0]*r.travel[0] + offset[1]*r.travel[1]
		if next >= 0 && next < previous {
			return [2]float64{}, nil
		}
	}
	if offset == s.delta {
		return [2]float64{}, nil
	}
	changed, err := r.owner.PanResidentView(r.frame, offset)
	if !changed || err != nil {
		return [2]float64{}, err
	}
	s.delta = offset
	if offset != ([2]float64{}) {
		r.panTarget = [2]float64{r.frame.Camera.Target[0] + offset[0], r.frame.Camera.Target[1] + offset[1]}
		r.panDirection = offset
		r.panPlayer, r.panTeam = nav.Player, nav.Team
	} else {
		r.panDirection = [2]float64{}
	}
	return offset, nil
}

func (r *residentWorld) arrivalPan(f presentation.UnitFrame, delta [2]float64, elapsed time.Duration, desired [3]float32) [2]float64 {
	if !r.fastMotion || !r.panning || r.spacing <= 0 || r.spacing >= time.Second/30 ||
		elapsed <= 0 || elapsed > 4*panTick || !(f.Delta > 0) || r.blend.shown != ([2]float64{}) ||
		!samePanDirection(r.travel, delta) {
		return delta
	}
	motion := window.RecentCameraPan(r.frame, f)
	if !samePanDirection(motion, delta) {
		return delta
	}
	elapsed = min(2*panTick, elapsed+min(r.drawRemainder, panTick))
	for i, d := range delta {
		step := motion[i] * elapsed.Seconds() / float64(f.Delta)
		left := float64(desired[i]) - f.Camera.Target[i] - d
		if step*d > 0 && step*left > 0 {
			delta[i] += math.Copysign(min(math.Abs(step), math.Abs(left)), step)
		}
	}
	if n, limit := math.Hypot(delta[0], delta[1]), float64(f.PlotSize)*.5; n > limit {
		for i := range delta {
			delta[i] *= limit / n
		}
	}
	return delta
}

func releasePan(delta [2]float64, elapsed time.Duration) [2]float64 {
	remaining := 1 - min(.3, 5*max(elapsed, 0).Seconds())
	for i := range delta {
		delta[i] *= remaining
		if math.Abs(delta[i]) < .05 {
			delta[i] = 0
		}
	}
	return delta
}

func (r *residentWorld) carry(frame presentation.UnitFrame) (delta [2]float64) {
	if frame.CaptureWorld || frame.RenderInterfaceOnly || frame.Incarnation != r.frame.Incarnation ||
		frame.Ordinal != r.frame.Ordinal+1 || frame.PlotSize != r.frame.PlotSize || frame.Camera.Width != r.frame.Camera.Width ||
		frame.Camera.Height != r.frame.Camera.Height ||
		frame.Camera.Orthographic || frame.Camera.FlightMouse || frame.Camera.CameraRequestSerial != r.frame.Camera.CameraRequestSerial {
		return
	}
	sameZoom := frame.Camera.Current.Zoom == r.frame.Camera.Current.Zoom
	if !sameZoom && window.LensRounding(r.frame.Camera, frame.Camera) && window.RecentCameraPan(r.frame, frame) != ([2]float64{}) {
		sameZoom = true
	} else if frame.Camera.Forward != r.frame.Camera.Forward || frame.Camera.Right != r.frame.Camera.Right || frame.Camera.Up != r.frame.Camera.Up {
		return
	}
	if r.blend.shown != ([2]float64{}) {

		if !sameZoom && !(frame.Camera.Current.Zoom.Known && r.frame.Camera.Current.Zoom.Known) {
			return
		}
		return r.blend.tail(window.RecentCameraPan(r.frame, frame), frame.PlotSize)
	}
	if !sameZoom || r.panDirection == ([2]float64{}) {
		return
	}
	for i, offset := range r.panDirection {
		d := r.panTarget[i] - frame.Camera.Target[i]
		if offset == 0 {

			if math.Abs(d) >= .05 {
				return [2]float64{}
			}
			continue
		}
		fraction := d / offset
		if fraction > 1.00001 {
			return [2]float64{}
		}
		if fraction > 0 {
			delta[i] = offset * min(1, fraction)
		}
	}
	return
}
