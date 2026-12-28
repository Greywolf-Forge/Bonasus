//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"time"

	"bonasusx5/internal/presentation"
	"bonasusx5/internal/session"
	"bonasusx5/internal/window"
)

type worldScrollClock struct {
	land             *window.Land
	incarnation      uint32
	ordinal          uint64
	camera           presentation.WorldFrame
	player, team     int
	basis            presentation.MainCameraScroll
	first, last      time.Time
	moving, settling bool
	steps            []session.MainCameraScrollSample
	track            presentation.ScrollTrack
	submitted        [3]float32
}

func (c *worldScrollClock) ready(now time.Time, input presentation.MapNavigation) bool {
	f := &c.camera
	if !input.PlainScroll(int32(f.Width), int32(f.Height)) {
		if c.basis.IdleModifier(input, f.Width, f.Height) {
			c.last = time.Time{}
			c.moving, c.settling = false, false
			c.steps = c.steps[:0]
		} else {
			*c = worldScrollClock{}
		}
		return false
	}
	if c.last.IsZero() {
		c.first, c.last = now, now
		c.track.Desired = c.basis.Desired
		for i := range f.Target {
			c.track.Current[i] = float32(f.Target[i])
		}
	}
	return true
}

func (c *worldScrollClock) sample(now time.Time, input presentation.MapNavigation) {
	last := c.last
	if !c.ready(now, input) || last.IsZero() {
		return
	}
	dt := now.Sub(last)
	f := &c.camera
	if dt <= 0 || dt > session.MaxScrollGap || now.Sub(c.first) > session.MaxScrollSpan {
		*c = worldScrollClock{}
		return
	}
	c.last = now
	step := session.MainCameraScrollSample{Input: input, Seconds: float32(dt.Seconds())}
	c.steps = append(c.steps, step)
	c.moving = c.track.Advance(c.basis, input, f.Width, f.Height, step.Seconds) || c.moving
}

func (c *worldScrollClock) observe(w *window.Window, r *residentWorld, now time.Time, allowed bool) error {
	if c.land == nil {
		return nil
	}
	if !allowed || c.land != r.owner || c.incarnation != r.frame.Incarnation || c.ordinal != r.frame.Ordinal {
		*c = worldScrollClock{}
		return nil
	}
	alt, ctrl, shift, err := w.Modifiers()
	if err != nil {
		return err
	}
	sample, err := c.land.ReadCameraNavigation(ctrl, shift, false)
	if err != nil {
		return err
	}
	if !sample.Focused || alt {
		*c = worldScrollClock{}
		return nil
	}
	c.sample(now, sample.Input)
	return nil
}

func (c *worldScrollClock) zoomPan(r *residentWorld) *[2]float64 {
	if d, ok := c.offset(r.frame); ok {
		return &d
	}
	return nil
}

func (c *worldScrollClock) follows(f presentation.UnitFrame) bool {
	a, b := &c.camera, &f.Camera
	return c.adjacent(f) && (a.Right == b.Right && a.Forward == b.Forward && a.Up == b.Up && a.Current.Zoom == b.Current.Zoom ||
		window.ContinuesWheelZoom(*a, *b, f.PlotSize, f.ResidentTravel.Expected()))
}

func (c *worldScrollClock) adjacent(f presentation.UnitFrame) bool {
	a, b := &c.camera, &f.Camera
	return f.Incarnation == c.incarnation && f.Ordinal == c.ordinal+1 &&
		!f.CaptureWorld && !f.RenderInterfaceOnly && b.PhysicalMain && !b.Orthographic && !b.FlightMouse &&
		a.Width == b.Width && a.Height == b.Height && a.CameraRequestSerial == b.CameraRequestSerial &&
		a.Script.GlobePhase == b.Script.GlobePhase
}

func (c *worldScrollClock) post(r *residentWorld, basis presentation.MainCameraScroll, nav *worldCameraNavigation, ordinal uint64, now time.Time) {
	f := r.frame.Camera
	in := &nav.Input
	if r.owner == nil || r.frame.Incarnation != in.Incarnation || r.frame.Ordinal+1 != ordinal ||
		!f.PhysicalMain || f.Orthographic || f.FlightMouse || f.Width != int(in.Width) || f.Height != int(in.Height) ||
		!nav.Allowed || !nav.Focused || in.Alt || !(basis.Sampled || basis.Lens.Known) {
		*c = worldScrollClock{}
		return
	}

	next := worldScrollClock{land: r.owner, incarnation: in.Incarnation, ordinal: r.frame.Ordinal,
		camera: f, basis: basis, player: nav.Player, team: nav.Team}
	if !next.ready(now, in.Input) {
		*c = next
		return
	}
	previous := c.basis
	previous.Desired = basis.Desired

	wheel := c.basis.Lens.Known || basis.Lens.Known
	if wheel {
		previous.Speed, previous.Lens, previous.Sampled = basis.Speed, basis.Lens, basis.Sampled
	}
	same := c.land == r.owner && c.player == nav.Player && c.team == nav.Team
	if same && previous == basis && c.follows(r.frame) {

		remaining := [2]float64{float64(basis.Desired[0]) - f.Target[0], float64(basis.Desired[1]) - f.Target[1]}
		coasting := c.basis.Desired == basis.Desired && samePanDirection(r.travel, remaining) &&
			window.WithinScrollRange(remaining, r.frame.PlotSize)
		c.sample(now, in.Input)
		if len(c.steps) >= 2 && (c.moving || coasting || c.settling && f.Target != c.camera.Target) {
			for _, step := range c.steps {
				next.track.Advance(basis, step.Input, f.Width, f.Height, step.Seconds)
			}
			in.Scroll = &session.MainCameraScrollSamples{Ordinal: r.frame.Ordinal, Request: f.CameraRequestSerial, Steps: c.steps, Lens: basis.Lens}
			c.steps = nil
			next.settling = true
			next.submitted = next.track.Current

			if wheel && r.displayedPan != ([2]float64{}) && window.WithinScrollRange(r.displayedPan, r.frame.PlotSize) {
				for i, v := range r.displayedPan {
					next.track.Current[i] = float32(f.Target[i] + v)
				}
			}
		} else if len(c.steps) >= 2 && basis.Lens.Known && c.basis == basis {

			in.Scroll = &session.MainCameraScrollSamples{Ordinal: r.frame.Ordinal, Request: f.CameraRequestSerial,
				Steps: c.steps, Lens: basis.Lens, Target: basis.Desired, Dwell: true}
			c.steps = nil
		}
	}
	next.steps = c.steps[:0]
	*c = next
}

func (c *worldScrollClock) expected(r *residentWorld) *[3]float32 {
	if !c.settling || c.land != r.owner || c.ordinal != r.frame.Ordinal || c.incarnation != r.frame.Incarnation {
		return nil
	}
	return &c.submitted
}

func (c *worldScrollClock) offset(f presentation.UnitFrame) (d [2]float64, ok bool) {
	if c.land == nil || !(c.moving || c.settling) || f.Incarnation != c.incarnation ||
		(f.Ordinal != c.ordinal || c.camera != f.Camera) && !c.follows(f) {
		return d, false
	}
	for i := range d {
		d[i] = float64(c.track.Current[i]) - f.Camera.Target[i]
	}
	return d, true
}
