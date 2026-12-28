//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (l *Land) physicalMainFrame() (*presentation.WorldFrame, bool) {
	if l == nil || l.mapped == nil || l.mapped.frame == nil || !l.mapped.frame.PhysicalMain {
		return nil, false
	}
	return l.mapped.frame, true
}

func (l *Land) InstallPhysicalMainCamera(frame presentation.WorldFrame) error {
	if err := l.window.check(); err != nil {
		return err
	}
	if !frame.PhysicalMain || frame.Script.Known || l.mapped == nil ||
		l.mapped.frame != nil || l.ordinaryZoom != nil ||
		frame.Width != l.viewport[0] || frame.Height != l.viewport[1] {
		return errors.New("initial physical Main frame does not match the new Window viewport")
	}
	if l.units == nil {
		if err := l.unitViewport(frame.Width, frame.Height); err != nil {
			return err
		}
	}
	return l.applyUnitCameraFrame(frame)
}

func (l *Land) CompletePhysicalMainCamera(incarnation uint32, frame presentation.WorldFrame) error {
	if err := l.window.check(); err != nil {
		return err
	}
	prior, ok := l.physicalMainFrame()
	if !ok || incarnation == 0 || l.unitFrameIncarnation != incarnation ||
		!frame.PhysicalMain || !frame.Script.Known || prior.Script.Known {
		return errors.New("cold Script completion lost its physical camera continuation")
	}
	compare := frame
	compare.Script = prior.Script
	if compare != *prior {
		return errors.New("cold Script completion changed an already applied physical camera")
	}
	completed := frame
	l.mapped.frame = &completed
	l.report.Frame = &completed
	return nil
}

func (l *Land) BindCurrentPlotCamera(frame presentation.UnitFrame) error {
	if l == nil {
		return errors.New("Plot camera requires a live Land")
	}
	if err := l.window.check(); err != nil {
		return err
	}
	owner := l.plotPublications
	if owner == nil || owner.poseDomain != PlotPoseSource {
		return nil
	}
	if err := l.checkCompletedMain(frame); err != nil {
		return err
	}
	if l.plotFrameCameraBound || l.plotFramePublication != nil {
		return errors.New("SOURCE Plot BEGIN already has its completed camera")
	}
	l.plotFrameCamera, l.plotFrameCameraBound = frame.Camera, true
	return nil
}

func (l *Land) checkCompletedMain(frame presentation.UnitFrame) error {
	if _, physical := l.physicalMainFrame(); !physical ||
		!frame.Camera.PhysicalMain || !frame.Camera.Script.Known ||
		frame.Incarnation != l.unitFrameIncarnation || frame.Ordinal == 0 ||
		frame.Ordinal < l.unitFrameOrdinal ||
		[2]int{frame.Camera.Width, frame.Camera.Height} != l.viewport {
		return errors.New("physical Main continuation lost its completed WORLD camera")
	}
	if err := l.currentUnitFrameLandscapeAdmission(frame); err != nil {
		return err
	}
	owner := l.plotPublications
	if owner == nil || owner.poseDomain != PlotPoseSource {
		return nil
	}
	if err := l.plotContinuationError(); err != nil {
		return err
	}
	if l.root == nil || l.units == nil || owner.window != l.window || owner.incarnation == 0 ||
		owner.incarnation != frame.Incarnation || l.plotFrameOrdinal != frame.Ordinal || l.window.drawRunning {
		return errors.New("physical Main does not belong to this SOURCE Plot BEGIN")
	}
	if _, attached := owner.lands[l]; !attached {
		return errors.New("physical Main reached a detached Plot Land")
	}
	return nil
}

func (l *Land) ApplyPhysicalMainCamera(publication *presentation.UnitFramePublication) error {
	if err := l.window.check(); err != nil {
		return err
	}
	if publication == nil {
		return errors.New("physical Main continuation lacks its completed frame")
	}
	frame := publication.Frame
	if err := l.checkCompletedMain(frame); err != nil {
		return err
	}
	owner := l.plotPublications
	if owner == nil || owner.poseDomain != PlotPoseSource {
		return l.applyUnitCameraFrame(frame.Camera)
	}
	if !l.plotFrameCameraBound || l.plotFrameCamera != frame.Camera ||
		l.plotFramePublication != nil && l.plotFramePublication != publication {
		return errors.New("physical Main differs from the completed SOURCE Plot camera")
	}
	if err := l.applyUnitCameraFrame(frame.Camera); err != nil {
		return err
	}
	l.plotFramePublication = publication
	return nil
}
