// SPDX-License-Identifier: MIT
package presentation

import "math"

type MainCameraScroll struct {
	Speed     float32
	Right, Up [3]float32
	Edges     bool
	Sampled   bool
	Lens      CameraZoomCurrent
	Desired   [3]float32
	Limits    ScrollLimits
}

type ScrollLimits struct {
	Low, High [2]float32
	Bounded   [2]bool
}

func (l ScrollLimits) Constrain(point, current [3]float32) [3]float32 {
	for i := range 2 {
		if point[i] > current[i] && point[i] > l.High[i] && l.Bounded[i] {
			point[i] = l.High[i]
		}
		if point[i] < current[i] && point[i] < l.Low[i] && l.Bounded[i] {
			point[i] = l.Low[i]
		}
	}
	return point
}

type ScrollTrack struct {
	Current, Desired [3]float32
}

func (t *ScrollTrack) Advance(s MainCameraScroll, in MapNavigation, width, height int, dt float32) bool {
	d := s.direction(in, width, height)
	for i := range 2 {
		t.Desired[i] += float32(d[i]) * s.Speed * dt
	}
	t.Desired = s.Limits.Constrain(t.Desired, t.Current)

	next := t.Desired
	if math.Hypot(float64(t.Desired[0]-t.Current[0]), float64(t.Desired[1]-t.Current[1])) >= .05 {
		next = cameraSourceInterpolateTarget(cameraSourceWeight(dt), t.Current, t.Desired)
	}
	t.Current[0], t.Current[1] = next[0], next[1]
	return d != ([2]float64{})
}

func (z *OrdinaryZoom) CanStepMainScroll() bool {
	return z.ordinaryScrollOwner() && settledScrollZoom(z.current.Zoom, z.desired.Zoom)
}

func (z *OrdinaryZoom) CanStepScrollAt(lens CameraZoomCurrent) bool {
	if !lens.Known {
		return z.CanStepMainScroll()
	}
	return z.ordinaryScrollOwner() && z.desired.Zoom == lens.Value
}

func (z *OrdinaryZoom) ordinaryScrollOwner() bool {
	m, child := z.main, z.look.child
	a, b := &z.current, &z.desired
	return m != nil && m.initialized && m.sourceMode128 == 0 && m.sourceByte126 == 0 &&
		z.look.blocked == 0 && z.look.mode == 0 && z.look.previous == CameraLookNormal &&
		child != nil && child.enabled != 0 && child.forced == 0 &&
		a.SmoothTurn == 0 && b.SmoothTurn == 0 &&
		a.BaseTurn == b.BaseTurn && a.BasePitch == b.BasePitch && a.Orthographic == 0 && b.Orthographic == 0 &&
		m.sourceShakeTime <= 0
}

type MainLensSamples struct {
	Zoom      float32
	Target    [3]float32
	Intervals []float32
}

func (z *OrdinaryZoom) selectSampledLens(delta float32, c MainCameraFrameCalls) error {
	s := c.Lens
	if c.ScrollStep > 0 {
		if !z.CanStepMainScroll() && (s == nil || s.Zoom != z.desired.Zoom) {
			c.ScrollStep = 0
		}
		return z.selectMainCameraCurrent(delta, c.ScrollStep, c.Startup)
	}
	if s == nil || len(s.Intervals) < 2 || delta <= .06 ||
		!z.ordinaryScrollOwner() || z.desired.Zoom != s.Zoom || z.desired.Target != s.Target ||
		cameraSourceWeightTargetDistance(z.current.Target, s.Target) >= .05 || settledScrollZoom(z.current.Zoom, s.Zoom) {
		return z.selectMainCameraCurrent(delta, c.ScrollStep, c.Startup)
	}
	for _, step := range s.Intervals {
		if err := z.SelectMainCameraCurrent(step, c.Startup); err != nil {
			return err
		}
		if !z.ordinaryScrollOwner() || z.desired.Zoom != s.Zoom || z.desired.Target != s.Target || z.current.Zoom == s.Zoom {
			break
		}
	}
	return nil
}

func settledScrollZoom(a, b float32) bool {
	return math.Nextafter32(a, b) == b
}

func (z *OrdinaryZoom) StepMainScroll(delta float32) error {
	return z.StepMainScrollAt(delta, CameraZoomCurrent{})
}

func (z *OrdinaryZoom) StepMainScrollAt(delta float32, lens CameraZoomCurrent) error {
	if !z.CanStepScrollAt(lens) || !(delta > 0) {
		return mainCameraUnsupported("horizontal input lost its ordinary Main owner")
	}
	a, b := &z.current, &z.desired
	metric, err := cameraSourceMetric(a, b)
	if err != nil {
		return z.main.fail(err)
	}
	target := b.Target
	if metric >= float64(math.Float32frombits(0x3dcccccd)) {
		target = cameraSourceInterpolateTarget(cameraSourceWeight(delta), a.Target, b.Target)
	}
	for i := range 2 {
		a.Eye[i] += target[i] - a.Target[i]
		a.Target[i] = target[i]
	}
	return nil
}

func (in MapNavigation) PlainScroll(width, height int32) bool {
	return in.Inside && in.X >= 0 && in.X < float64(width) && in.Y >= 0 && in.Y < float64(height) &&
		!in.Shift && !in.Ctrl && !in.PageUp && !in.PageDown && in.FlightDX == 0 && in.FlightDY == 0
}

func (s MainCameraScroll) IdleModifier(in MapNavigation, width, height int) bool {
	if !(in.Shift || in.Ctrl) || in.Left || in.Right || in.Up || in.Down {
		return false
	}
	in.Shift, in.Ctrl = false, false
	return in.PlainScroll(int32(width), int32(height)) && s.direction(in, width, height) == [2]float64{}
}

func (s MainCameraScroll) direction(in MapNavigation, width, height int) (d [2]float64) {
	sign := func(pos, neg bool) float64 {
		if pos == neg {
			return 0
		}
		if pos {
			return 1
		}
		return -1
	}
	px, py := float32(in.X), float32(in.Y)
	x := sign(in.Right || s.Edges && px > float32(width-11), in.Left || s.Edges && px < 10)
	y := sign(in.Up || s.Edges && py < 10, in.Down || s.Edges && py > float32(height-11))
	for i := range d {
		d[i] = x*float64(s.Right[i]) + y*float64(s.Up[i])
	}
	return d
}

type ViewTravel struct {
	Forward     [2]float32
	ObserveZoom bool
	Origin      [3]float64
	Distance    float64
	Request     uint64
	Prediction  [3]float32
	Sampled     bool
}

const BoundPanPlots = 3
const SampledPanPlots = 2 * BoundPanPlots

func (v *ViewTravel) Expected() *[3]float32 {
	if v.Sampled {
		return &v.Prediction
	}
	return nil
}

func CameraPanLimit(goal [3]float64, plot float32, expected *[3]float32) float64 {
	size := float64(plot)
	if expected != nil && math.Hypot(goal[0]-float64(expected[0]), goal[1]-float64(expected[1])) <= size/256 {
		return SampledPanPlots * size
	}
	return BoundPanPlots * size
}

func (v ViewTravel) Trail(f WorldFrame, plot float32) [2]float32 {
	if v.Distance > 0 && f.FocusDistance > v.Distance && f.CameraRequestSerial == v.Request &&
		f.PhysicalMain && !f.Orthographic && !f.FlightMouse && math.Abs(v.Origin[2]-f.Target[2]) <= float64(plot)/2 {
		x, y := v.Origin[0]-f.Target[0], v.Origin[1]-f.Target[1]
		if math.Hypot(x, y) <= CameraPanLimit(f.Target, plot, v.Expected()) {
			return [2]float32{float32(x), float32(y)}
		}
	}
	return [2]float32{}
}

func (s MainCameraScroll) Coverage(in MapNavigation, width, height int, seconds, limit float64) (travel [2]float32) {
	if !(seconds > 0 && limit > 0 && s.Speed > 0) || !in.PlainScroll(int32(width), int32(height)) {
		return
	}
	d := s.direction(in, width, height)
	length := math.Hypot(d[0], d[1])
	if !(length > 0) || math.IsInf(length, 0) {
		return
	}
	scale := min(float64(s.Speed)*seconds, limit/length)
	return [2]float32{float32(d[0] * scale), float32(d[1] * scale)}
}

func (s MainCameraScroll) Preview(in MapNavigation, width, height int, elapsed float64, plot float32) (offset [2]float64) {
	if !(s.Speed > 0 && plot > 0 && elapsed > 0) || !in.PlainScroll(int32(width), int32(height)) {
		return
	}
	offset = s.direction(in, width, height)
	travel := float64(s.Speed) * elapsed * min(5*elapsed, .3)
	for i := range offset {
		offset[i] *= travel
	}
	length := math.Hypot(offset[0], offset[1])
	if !(length > 0) || math.IsInf(length, 0) {
		return [2]float64{}
	}

	limit := float64(plot) * .5
	if start := limit * (2.0 / 3); length > start {
		t := max(0, 1-(length-start)/limit)
		distance := limit - (limit-start)*t*t*t
		for i := range offset {
			offset[i] *= distance / length
		}
	}
	return
}
