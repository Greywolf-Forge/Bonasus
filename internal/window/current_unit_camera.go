//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"

	"bonasusx5/internal/presentation"
)

func (l *Land) UseCurrentUnitFrames(incarnation uint32) error {
	if err := l.window.check(); err != nil {
		return err
	}
	if incarnation == 0 || l.mapped == nil || l.capture != nil {
		return errors.New("CURRENT Unit frames require the actual mapped WORLD")
	}
	if l.unitFrameIncarnation != 0 && l.unitFrameIncarnation != incarnation {
		return errors.New("CURRENT Unit frame owner changed without WORLD retirement")
	}
	l.unitFrameIncarnation = incarnation
	return nil
}

func (l *Land) currentUnitFrameLandscapeAdmission(frame presentation.UnitFrame) error {
	var actual float32
	if l.source != nil {
		if h, _ := l.source.LightingSource(); h != nil {
			actual = h.PlotSize()
		}
	}
	return currentUnitFramePlotSizeAdmission(frame.PlotSize, actual)
}

func currentUnitFramePlotSizeAdmission(published, actual float32) error {
	if !(published > 0) || published != actual {
		return errors.New("CURRENT frame lost its WORLD landscape scale")
	}
	return nil
}

func (l *Land) NextUnitFrameCamera() (presentation.WorldFrame, float32, error) {
	if err := l.window.check(); err != nil {
		return presentation.WorldFrame{}, 0, err
	}
	if l.mapped == nil || l.source == nil {
		return presentation.WorldFrame{}, 0, errors.New("Unit frame lacks the mapped perspective camera")
	}
	h, _ := l.source.LightingSource()
	if h == nil || !(h.PlotSize() > 0) {
		return presentation.WorldFrame{}, 0, errors.New("Unit frame lacks its WORLD plot size")
	}
	if frame, ok := l.physicalMainFrame(); ok {
		if !frame.Script.Known {
			return presentation.WorldFrame{}, 0, errors.New("physical Main bootstrap Script is incomplete")
		}
		return *frame, h.PlotSize(), nil
	}
	if l.ordinaryZoom == nil {
		return presentation.WorldFrame{}, 0, errors.New("Unit frame lacks legacy camera controls")
	}
	xy := l.CameraTargetXY(h.PlotSize())
	frame, err := l.ordinaryZoom.FrameAtScale([3]float64{float64(xy[0]), float64(xy[1]), float64(l.targetZ)}, float64(l.bearing), l.scale, l.offensiveLens)
	frame.CameraRequestSerial = l.cameraRequestSerial
	return frame, h.PlotSize(), err
}

func (l *Land) applyUnitCameraFrame(frame presentation.WorldFrame) error {
	if l.units == nil || l.mapped == nil || l.source == nil || frame.Width <= 0 || frame.Height <= 0 || !(frame.Near > 0 && frame.Far > frame.Near) {
		return errors.New("invalid applied Unit WORLD frame")
	}
	for _, value := range [][3]float64{frame.Target, frame.Eye, frame.Right, frame.Up, frame.Forward} {
		for _, word := range value {
			if math.IsNaN(word) || math.IsInf(word, 0) {
				return errors.New("nonfinite applied Unit WORLD camera")
			}
		}
	}
	u := l.units

	if l.displayPan == nil && u.pan.offset == (vec2{}) && u.pan.zoom == (vec3{}) && l.mapped.frame != nil && *l.mapped.frame == frame && !u.rivers.dirty && !u.routes.dirty && !u.planes.dirty {
		return nil
	}
	h, _ := l.source.LightingSource()
	if h == nil || !(h.PlotSize() > 0) {
		return errors.New("applied Unit camera lost its WORLD landscape")
	}
	xy := [2]float32{float32(frame.Target[0]), float32(frame.Target[1])}
	images, err := h.CameraImages(frame, xy)
	if err != nil {
		return err
	}
	if err = l.syncGround(frame, h, images); err != nil {
		return err
	}
	if err = u.planes.projectImages(l, frame, h.PlotGrid(), float64(h.PlotSize()), images); err != nil {
		return err
	}
	if err = u.rivers.projectImages(l, frame, h.PlotGrid(), float64(h.PlotSize()), images); err != nil {
		return err
	}
	if err = u.routes.projectImages(l, frame, h.PlotGrid(), float64(h.PlotSize()), images); err != nil {
		return err
	}
	if l.report.Rivers != nil {
		l.report.DrawCalls += u.rivers.draws - l.report.Rivers.WrappedDraws
		l.report.Rivers.WrappedDraws = u.rivers.draws
	}
	if l.report.Routes != nil {
		l.report.DrawCalls += u.routes.draws - l.report.Routes.WrappedDraws
		l.report.Routes.WrappedDraws = u.routes.draws
	}
	s := scene{w: l.window}
	if err := u.pan.apply(&s, vec2{}); err != nil {
		return err
	}
	s.applyPerspective(u.camera, frame, h.PlotGrid(), float64(h.PlotSize()))
	if s.err != nil {
		return s.err
	}
	l.displayPan = nil
	l.mapped.frame, l.report.Frame = &frame, &frame
	return nil
}
