//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"
	"time"

	"bonasusx5/internal/presentation"
)

func (l *Land) DisplayProjection() presentation.MapProjection {
	p := l.MapProjection()
	if l.displayPan != nil {
		p.Perspective = l.displayPan
	}
	return p
}

func residentPanCovered(current, next []groundImageArea) bool {
	if len(next) == 0 {
		return false
	}
	for _, a := range next {
		found := false
		for _, prev := range current {
			if a.shift == prev.shift && a.keys.In(prev.keys) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (l *Land) PanResidentView(frame presentation.UnitFrame, offset [2]float64) (bool, error) {
	if l == nil || l.window == nil {
		return false, nil
	}
	if err := l.window.check(); err != nil {
		return false, err
	}
	if l.plotCPU != nil {
		return false, nil
	}
	return l.panInstalledView(frame, offset, .5)
}

const (
	boundPanPlots   = presentation.BoundPanPlots
	sampledPanPlots = presentation.SampledPanPlots
)

func WithinScrollRange(d [2]float64, plot float32) bool {
	return plot > 0 && math.Hypot(d[0], d[1]) <= ScrollRange(plot)
}

func ScrollRange(plot float32) float64 { return sampledPanPlots * float64(plot) }

func (l *Land) PanSampledView(frame presentation.UnitFrame, offset [2]float64, expected *[3]float32) (bool, error) {
	if l == nil || l.window == nil {
		return false, nil
	}
	if err := l.window.check(); err != nil {
		return false, err
	}
	var travel [2]float64
	if l.HasBoundCamera(frame.Ordinal + 1) {
		if l.plotFrameCamera != frame.Camera {
			travel = sampledCameraPan(frame, l.plotFrameCamera, time.Second, expected)
			if travel == ([2]float64{}) {
				return false, nil
			}
		}
	} else if l.plotCPU != nil {
		return false, nil
	}
	lead := [2]float64{offset[0] - travel[0], offset[1] - travel[1]}
	if !WithinScrollRange(lead, frame.PlotSize) {
		return false, nil
	}
	return l.panInstalledView(frame, offset, 2*sampledPanPlots)
}

func boundPan(frame presentation.UnitFrame, goal presentation.WorldFrame, elapsed time.Duration) (offset [2]float64) {
	return sampledCameraPan(frame, goal, elapsed, nil)
}

func sampledCameraPan(frame presentation.UnitFrame, goal presentation.WorldFrame, elapsed time.Duration, expected *[3]float32) (offset [2]float64) {
	f := frame.Camera
	size := float64(frame.PlotSize)
	if !(size > 0 && frame.Delta > 0 && elapsed > 0) || !f.PhysicalMain || !goal.PhysicalMain ||
		f.Orthographic || goal.Orthographic || f.FlightMouse || goal.FlightMouse ||
		f.Width != goal.Width || f.Height != goal.Height || f.CameraRequestSerial != goal.CameraRequestSerial ||
		(f.Right != goal.Right || f.Forward != goal.Forward || f.Up != goal.Up) && !LensRounding(f, goal) ||
		f.Script.GlobePhase != goal.Script.GlobePhase || f.Current.SmoothTurn != goal.Current.SmoothTurn ||
		math.Abs(f.Eye[2]-goal.Eye[2]) > size/8 || math.Abs(f.Target[2]-goal.Target[2]) > size/8 {
		return
	}
	x, y := goal.Target[0]-f.Target[0], goal.Target[1]-f.Target[1]
	if math.Abs(goal.Eye[0]-f.Eye[0]-x) > size/256 || math.Abs(goal.Eye[1]-f.Eye[1]-y) > size/256 {
		return
	}
	d := math.Hypot(x, y)

	limit := presentation.CameraPanLimit(goal.Target, frame.PlotSize, expected)
	if !(d > 0 && d <= limit) {
		return
	}
	t := min(1, elapsed.Seconds()/float64(frame.Delta))
	return [2]float64{x * t, y * t}
}

func RecentCameraPan(a, b presentation.UnitFrame) [2]float64 {
	return recentCameraPan(a, b, nil)
}

func recentCameraPan(a, b presentation.UnitFrame, expected *[3]float32) [2]float64 {
	if a.Incarnation != b.Incarnation || a.Ordinal+1 != b.Ordinal || a.PlotSize != b.PlotSize ||
		a.CaptureWorld || a.RenderInterfaceOnly || b.CaptureWorld || b.RenderInterfaceOnly {
		return [2]float64{}
	}
	return sampledCameraPan(a, b.Camera, time.Second, expected)
}

func (l *Land) HasBoundCamera(ordinal uint64) bool {
	return l != nil && l.plotFrameCameraBound && l.plotFrameOrdinal == ordinal
}

func (l *Land) BoundCameraPan(frame presentation.UnitFrame, ordinal uint64) ([2]float64, bool) {
	if !l.HasBoundCamera(ordinal) || ordinal != frame.Ordinal+1 {
		return [2]float64{}, false
	}
	return displayedPan(frame, l.plotFrameCamera, time.Second, [2]float64{})
}

func displayedPan(frame presentation.UnitFrame, goal presentation.WorldFrame, elapsed time.Duration, origin [2]float64) ([2]float64, bool) {
	zero := [2]float64{}
	offset := boundPan(frame, goal, elapsed)
	if offset == zero && (origin == zero || goal != frame.Camera || frame.Delta <= 0 || elapsed <= 0) {
		return zero, false
	}
	if origin != zero {
		t := min(1, elapsed.Seconds()/float64(frame.Delta))
		for i, v := range origin {
			offset[i] += v * (1 - t)
		}

		if !panFits(offset, frame.PlotSize, boundPanPlots) && WithinScrollRange(origin, frame.PlotSize) {
			return zero, false
		}
	}
	return offset, true
}

func (l *Land) PanBoundView(frame presentation.UnitFrame, ordinal uint64, elapsed time.Duration, origin [2]float64) ([2]float64, error) {
	var zero [2]float64
	if l == nil || l.window == nil {
		return zero, nil
	}
	if err := l.window.check(); err != nil {
		return zero, err
	}
	if !l.HasBoundCamera(ordinal) || ordinal != frame.Ordinal+1 {
		return zero, nil
	}
	offset, ok := displayedPan(frame, l.plotFrameCamera, elapsed, origin)
	if !ok {
		return zero, nil
	}
	if last := l.displayPan; last != nil {

		for i, v := range offset {
			v -= origin[i]
			old := last.Target[i] - (frame.Camera.Target[i] + origin[i])
			if old*v < 0 || math.Abs(old) > math.Abs(v) {
				return zero, nil
			}
		}
	}
	ok, err := l.panInstalledView(frame, offset, boundPanPlots)
	if !ok || err != nil {
		return zero, err
	}
	return offset, nil
}

func (l *Land) panInstalledView(frame presentation.UnitFrame, offset [2]float64, maxPlots float64) (bool, error) {
	if !l.canSampleView(frame) {
		return false, nil
	}
	return l.panMainView(frame, offset, offset, maxPlots)
}

func (l *Land) canSampleView(frame presentation.UnitFrame) bool {
	f, ok := l.physicalMainFrame()
	return ok && l.window.mappedLand == l && l.units != nil && l.units.camera != nil && l.capture == nil &&
		l.source != nil && frame.Incarnation == l.unitFrameIncarnation && frame.Ordinal == l.unitFrameOrdinal &&
		*f == frame.Camera && !f.Orthographic && !f.FlightMouse && !frame.RenderInterfaceOnly && !frame.CaptureWorld
}

func (l *Land) panUploadingView(frame presentation.UnitFrame, shown, travel [2]float64) error {
	relative := [2]float64{shown[0] - travel[0], shown[1] - travel[1]}

	reversed := !panFits(relative, frame.PlotSize, sampledPanPlots) &&
		WithinScrollRange(shown, frame.PlotSize) && WithinScrollRange(travel, frame.PlotSize)
	if !reversed {
		applied, err := l.panMainView(frame, relative, shown, sampledPanPlots)
		if err != nil || applied {
			return err
		}
	}
	if l.displayPan != nil {
		return nil
	}

	return l.units.pan.apply(&scene{w: l.window}, vec2{float32(travel[0]), float32(travel[1])})
}

func panFits(offset [2]float64, plot float32, maxPlots float64) bool {
	return math.Hypot(offset[0], offset[1]) <= maxPlots*float64(plot)+1e-6
}

func (l *Land) panMainView(frame presentation.UnitFrame, offset, shader [2]float64, maxPlots float64) (bool, error) {
	f := &frame.Camera
	if !panFits(offset, frame.PlotSize, maxPlots) {
		return false, errors.New("resident camera displacement exceeds its map footprint")
	}
	next := shiftedCamera(*f, offset)
	return l.displayMainView(frame, next, vec2{float32(shader[0]), float32(shader[1])}, vec3{})
}

func (l *Land) displayMainView(frame presentation.UnitFrame, next presentation.WorldFrame, pan vec2, zoom vec3) (bool, error) {
	moved := next != frame.Camera
	if moved && l.units.pan.blocked {
		return false, nil
	}
	if !moved && l.displayPan == nil || l.displayPan != nil && *l.displayPan == next {
		return false, nil
	}
	h, _ := l.source.LightingSource()
	if h == nil || h.PlotSize() != frame.PlotSize {
		return false, errors.New("resident camera lost its installed ground")
	}
	if moved {
		images, err := h.CameraImages(next, [2]float32{float32(next.Target[0]), float32(next.Target[1])})
		if err != nil {
			return false, err
		}
		areas, _ := projectGroundAreas(l.mapped.areas, next, h, images)
		if !residentPanCovered(l.mapped.areas, areas) {
			return false, nil
		}
	}
	s := scene{w: l.window}
	if err := l.units.pan.applyView(&s, pan, zoom); err != nil {
		return false, err
	}
	s.applyPerspective(l.units.camera, next, h.PlotGrid(), float64(h.PlotSize()))
	if s.err != nil {
		return false, s.err
	}
	l.displayPan = nil
	if moved {
		l.displayPan = &next
	}
	if err := l.projectDisplayedOverlays(); err != nil {
		return false, err
	}
	return true, nil
}
