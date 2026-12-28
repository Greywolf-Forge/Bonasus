//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"math"
	"time"

	"bonasusx5/internal/presentation"
)

type ResidentZoom struct {
	from, to presentation.WorldFrame
	lead     [2]float64
	pan      [2]float64
	panning  bool
	start    time.Time
	duration time.Duration
	tail     time.Duration
	opening  *zoomOpening
}

type zoomOpening struct {
	excluded *presentation.SpatialExclusions
	shown    presentation.WorldFrame
	limit    time.Duration
	held     bool
}

func beginZoomOpening(f presentation.UnitFrame, goal presentation.WorldFrame, excluded *presentation.SpatialExclusions, shown [2]float64, now time.Time, span time.Duration) *ResidentZoom {
	margin := float64(f.PlotSize) / 256
	if excluded == nil || span <= 0 || goal.FocusDistance <= f.Camera.FocusDistance ||
		math.Hypot(shown[0], shown[1]) > margin ||
		math.Hypot(goal.Target[0]-f.Camera.Target[0], goal.Target[1]-f.Camera.Target[1]) > margin {
		return nil
	}
	from := shiftedCamera(f.Camera, shown)
	z := &ResidentZoom{from: from, to: goal, start: now, duration: outwardSpan(span)}

	lo, hi := time.Duration(0), z.duration/2
	for step := hi; step > 0; step = (lo + hi) / 2 {
		if excluded.Covers(z.lens(now.Add(step))) {
			lo = step
		} else {
			hi = step
		}
		if hi-lo <= max(z.duration/256, 1) {
			break
		}
	}
	if lo == 0 {
		return nil
	}
	z.opening = &zoomOpening{excluded: excluded, shown: from, limit: lo}
	return z
}

func (z *ResidentZoom) coveredSample(now time.Time) presentation.WorldFrame {
	p := z.opening
	if p != nil && p.held {
		return p.shown
	}
	if p != nil && now.After(z.start) {

		progress := -math.Expm1(-float64(now.Sub(z.start)) / float64(z.duration))
		now = z.start.Add(time.Duration(progress * float64(p.limit)))
	}
	view := z.sample(now)
	if p != nil && !p.excluded.Covers(view) {
		p.held = true
		return p.shown
	}
	return view
}

func (z *ResidentZoom) displayed(view presentation.WorldFrame, applied bool) {
	if p := z.opening; p != nil && applied {
		p.shown = view
	}
}

func (z *ResidentZoom) Begin(now time.Time) { z.start = now }

func (z *ResidentZoom) widening(now time.Time) {
	if z.tail == 0 && z.to.FocusDistance > z.from.FocusDistance {
		z.tail = min(z.duration/5, max(0, z.duration-now.Sub(z.start)))
	}
}

func outwardSpan(span time.Duration) time.Duration {
	return min(span+min(span/8, time.Second/60), time.Second/2)
}

func (z *ResidentZoom) approach(span, waited time.Duration) {
	projected := time.Duration(float64(min(span, time.Second/2)) * max(.5, z.to.FocusDistance/z.from.FocusDistance))
	lead := min(time.Second/120, projected/4)
	z.duration = max(projected-min(max(waited, 0), projected/2), time.Second/120)
	z.start = z.start.Add(-lead)
}

func ContinuesWheelZoom(a, b presentation.WorldFrame, plot float32, expected *[3]float32) bool {
	if !a.PhysicalMain || !b.PhysicalMain || a.Orthographic || b.Orthographic || a.FlightMouse || b.FlightMouse ||
		a.Width != b.Width || a.Height != b.Height || a.CameraRequestSerial != b.CameraRequestSerial ||
		!a.Script.Known || !b.Script.Known || !a.Current.Zoom.Known || !b.Current.Zoom.Known || a.Current.Zoom == b.Current.Zoom ||
		a.Current.Look.Previous != presentation.CameraLookNormal || b.Current.Look.Previous != presentation.CameraLookNormal ||
		a.Current.SmoothTurn != 0 || b.Current.SmoothTurn != 0 || a.Current.BaseTurn != b.Current.BaseTurn ||
		!(plot > 0 && a.FocusDistance > 0 && b.FocusDistance > 0 && a.FocusDistance != b.FocusDistance) {
		return false
	}

	return a.Right[0]*b.Right[0]+a.Right[1]*b.Right[1] > .99 &&
		math.Hypot(b.Target[0]-a.Target[0], b.Target[1]-a.Target[1]) <= presentation.CameraPanLimit(b.Target, plot, expected) &&
		math.Abs(b.Target[2]-a.Target[2]) <= float64(plot)/2
}

func LensRounding(a, b presentation.WorldFrame) bool {
	const eps = 32 * 0x1p-23
	if !a.Current.Zoom.Known || !b.Current.Zoom.Known || a.Current.Zoom == b.Current.Zoom ||
		a.Current.SmoothTurn != 0 || b.Current.SmoothTurn != 0 || a.Current.BaseTurn != b.Current.BaseTurn ||
		a.Current.Look.Previous != presentation.CameraLookNormal || b.Current.Look.Previous != presentation.CameraLookNormal ||
		!(a.FocusDistance > 0 && b.FocusDistance > 0 &&
			math.Abs(float64(a.Current.Zoom.Value-b.Current.Zoom.Value)) <= eps &&
			math.Abs(a.FocusDistance-b.FocusDistance) <= eps*min(a.FocusDistance, b.FocusDistance)) {
		return false
	}
	for i := range a.Right {
		if !(math.Abs(a.Right[i]-b.Right[i]) <= eps && math.Abs(a.Forward[i]-b.Forward[i]) <= eps &&
			math.Abs(a.Up[i]-b.Up[i]) <= eps) {
			return false
		}
	}
	return true
}

func recentZoom(a, b presentation.UnitFrame) bool {
	return a.Incarnation == b.Incarnation && a.Ordinal+1 == b.Ordinal && a.PlotSize == b.PlotSize &&
		!a.CaptureWorld && !a.RenderInterfaceOnly && !b.CaptureWorld && !b.RenderInterfaceOnly &&
		ContinuesWheelZoom(a.Camera, b.Camera, a.PlotSize, b.ResidentTravel.Expected())
}

func shiftedCamera(f presentation.WorldFrame, offset [2]float64) presentation.WorldFrame {
	for i, v := range offset {
		f.Eye[i] += v
		f.Target[i] += v
	}
	return f
}

func (z *ResidentZoom) keepLead(prev presentation.WorldFrame) {
	for i := range z.lead {
		d := z.to.Target[i] - prev.Target[i]
		remain := z.from.Target[i] - prev.Target[i] - d/2
		if d*remain > 0 {
			z.lead[i] = remain
		}
	}
}

func (l *Land) DisplayedPan(f presentation.UnitFrame) [2]float64 {
	var shown [2]float64
	if last := l.displayPan; last != nil {
		for i := range shown {
			shown[i] = last.Target[i] - f.Camera.Target[i]
		}
	}
	return shown
}

func holdZoomLens(f presentation.UnitFrame, next presentation.WorldFrame, shown [2]float64, now time.Time, span time.Duration) *ResidentZoom {
	if (shown == ([2]float64{}) && f.ResidentTravel.Forward == ([2]float32{})) || !WithinScrollRange(shown, f.PlotSize) {
		return nil
	}
	lead := shown
	for i, v := range shown {
		d := next.Target[i] - f.Camera.Target[i]
		room := float64(f.ResidentTravel.Forward[i]) - v
		if v*d >= 0 && room*d > 0 {
			lead[i] += math.Copysign(min(math.Abs(d)/2, math.Abs(room)), d)
		}
	}
	if lead == ([2]float64{}) {
		return nil
	}

	return &ResidentZoom{from: shiftedCamera(f.Camera, shown), to: f.Camera, lead: lead, start: now, duration: span, tail: span / 5}
}

func (z *ResidentZoom) TrackPan(frame presentation.UnitFrame, offset *[2]float64, expected *[3]float32) {
	if offset == nil || !WithinScrollRange(*offset, frame.PlotSize) ||
		(z.to != frame.Camera && !ContinuesWheelZoom(frame.Camera, z.to, frame.PlotSize, expected)) {
		return
	}
	for i := range offset {
		z.pan[i] = frame.Camera.Target[i] + offset[i]
	}
	z.panning = true
}

func (z *ResidentZoom) Panning() bool { return z != nil && z.panning }

func (z *ResidentZoom) sample(now time.Time) presentation.WorldFrame {
	v := z.lens(now)
	if z.panning {
		v = shiftedCamera(v, [2]float64{z.pan[0] - v.Target[0], z.pan[1] - v.Target[1]})
	}
	return v
}

func (z *ResidentZoom) lens(now time.Time) presentation.WorldFrame {
	end := shiftedCamera(z.to, z.lead)
	a, b := &z.from, &end
	elapsed := now.Sub(z.start)
	if (elapsed >= z.duration && z.tail == 0) || *a == end {
		return *b
	}
	if elapsed <= 0 {
		return *a
	}
	t := float64(elapsed) / float64(z.duration)
	if excess := elapsed - (z.duration - z.tail); z.tail > 0 && excess > 0 {

		t = 1 - float64(z.tail)/float64(z.duration)*math.Exp(-float64(excess)/float64(z.tail))
	}
	lerp := func(x, y float64) float64 { return x + (y-x)*t }

	yaw := math.Atan2(a.Right[1], a.Right[0]) + t*math.Atan2(a.Right[0]*b.Right[1]-a.Right[1]*b.Right[0], a.Right[0]*b.Right[0]+a.Right[1]*b.Right[1])
	pitch := func(f *presentation.WorldFrame) float64 {
		return math.Atan2(-f.Forward[2], math.Hypot(f.Forward[0], f.Forward[1]))
	}
	sy, cy := math.Sincos(yaw)
	sp, cp := math.Sincos(lerp(pitch(a), pitch(b)))
	v := *b
	v.Right = [3]float64{cy, sy, 0}
	v.Forward = [3]float64{-sy * cp, cy * cp, -sp}
	v.Up = [3]float64{-sy * sp, cy * sp, cp}
	v.FocusDistance = a.FocusDistance * math.Pow(b.FocusDistance/a.FocusDistance, t)
	for i := range v.Eye {
		v.Target[i] = lerp(a.Target[i], b.Target[i])
		v.Eye[i] = v.Target[i] - v.FocusDistance*v.Forward[i]
	}
	v.Left, v.RightEdge = lerp(a.Left, b.Left), lerp(a.RightEdge, b.RightEdge)
	v.Bottom, v.Top = lerp(a.Bottom, b.Bottom), lerp(a.Top, b.Top)
	v.Near, v.Far = lerp(a.Near, b.Near), lerp(a.Far, b.Far)
	return v
}

func zoomEye(base, next presentation.WorldFrame) vec3 {
	return vec3{float32(next.Eye[0] - base.Eye[0]), float32(next.Eye[1] - base.Eye[1]), float32(next.Eye[2] - base.Eye[2])}
}

func (l *Land) StartZoomOut(prev, frame presentation.UnitFrame, prior *ResidentZoom, now time.Time, span time.Duration) (*ResidentZoom, error) {
	if span <= 0 || frame.Camera.FocusDistance <= prev.Camera.FocusDistance ||
		!recentZoom(prev, frame) || LensRounding(prev.Camera, frame.Camera) || !l.canSampleView(frame) {
		return nil, nil
	}
	from := prev.Camera
	if prior != nil && prior.opening != nil && prior.to == frame.Camera {

		from = prior.opening.shown
	} else if prior != nil && prior.to == from {
		from = prior.sample(now)
	}
	ok, err := l.displayMainView(frame, from, vec2{}, zoomEye(frame.Camera, from))
	if err != nil || !ok {
		return nil, err
	}
	z := &ResidentZoom{from: from, to: frame.Camera, start: now, duration: outwardSpan(span)}
	z.keepLead(prev.Camera)
	return z, nil
}

func (l *Land) AdvanceZoom(frame presentation.UnitFrame, z *ResidentZoom, excluded *presentation.SpatialExclusions, shown [2]float64, pan *[2]float64, expected *[3]float32, now time.Time, span, waited time.Duration) (*ResidentZoom, error) {
	bound := l.HasBoundCamera(frame.Ordinal + 1)
	wheel := bound && ContinuesWheelZoom(frame.Camera, l.plotFrameCamera, frame.PlotSize, expected) &&
		!LensRounding(frame.Camera, l.plotFrameCamera)
	if z == nil && !wheel {
		return nil, nil
	}
	if span <= 0 || !l.canSampleView(frame) || !l.window.uncappedMotion || l.units.pan.blocked {
		return nil, nil
	}
	if z == nil && wheel {
		z = beginZoomOpening(frame, l.plotFrameCamera, excluded, shown, now, span)
	}
	if z == nil {
		z = holdZoomLens(frame, l.plotFrameCamera, shown, now, max(span-waited, time.Second/120))
	}
	if wheel && l.plotFrameCamera.FocusDistance < frame.Camera.FocusDistance && (z == nil || z.to != l.plotFrameCamera) {
		from := frame.Camera
		if z != nil && z.to == from {
			from = z.sample(now)
		}
		z = &ResidentZoom{from: from, to: l.plotFrameCamera, start: now}
		z.approach(span, waited)
	}
	if z == nil {
		return nil, nil
	}
	if wheel && z.to == frame.Camera && l.plotFrameCamera.FocusDistance > frame.Camera.FocusDistance {
		z.widening(now)
	}

	z.TrackPan(frame, pan, expected)
	view := z.coveredSample(now)
	applied, err := l.displayMainView(frame, view, vec2{}, zoomEye(frame.Camera, view))
	z.displayed(view, applied)
	if view == frame.Camera && z.to == frame.Camera {
		return nil, err
	}
	return z, err
}

func (x *UnitUpload) zoomUploadingView(z *ResidentZoom, now time.Time) error {
	l, frame, base := x.land, x.job.publication.Frame, *x.zoomBase
	view := base
	if z != nil && (z.from == base || z.to == base || z.to == frame.Camera) {
		if z.to == base && frame.Camera.FocusDistance > base.FocusDistance {
			z.widening(now)
		}
		if z.to == frame.Camera && x.job.done && z.opening == nil {

			left := 1
			if !x.job.posed {
				left++
				if l.canStageWater(x.job.publication) {
					left += len(waterUpload{}.roles)
				}
			} else if x.water != nil {
				left += len(x.water.roles) - x.water.next
			}
			remaining := z.duration - x.zoomElapsed
			x.zoomElapsed = min(z.duration, max(now.Sub(z.start), x.zoomElapsed+remaining/time.Duration(left+1)))
			now = z.start.Add(x.zoomElapsed)
		} else {
			x.zoomElapsed = min(z.duration, now.Sub(z.start))
		}
		view = z.coveredSample(now)
	}
	applied, err := l.displayMainView(frame, view, vec2{}, zoomEye(base, view))
	if z != nil {
		z.displayed(view, applied)
	}
	if err != nil || applied || l.displayPan != nil {
		return err
	}
	return l.units.pan.applyView(&scene{w: l.window}, vec2{}, zoomEye(base, frame.Camera))
}
