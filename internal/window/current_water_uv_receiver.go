//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/presentation"
)

var errWaterPublication = errors.New("projected Water needs the exact applied Unit publication")

func (l *Land) currentWaterUVFrameAdmission(publication *presentation.UnitFramePublication) (bool, error) {

	if l != nil && l.fullWater != nil && (publication == nil || publication != l.appliedUnits.publication) {
		return false, errWaterPublication
	}
	if ready, err := l.CanApplyCurrentUnitFrame(publication); err != nil || !ready {
		return false, err
	}
	frame := publication.Frame
	if frame.Ordinal != l.unitFrameOrdinal {
		return false, nil
	}
	if err := l.currentUnitFrameLandscapeAdmission(frame); err != nil {
		return false, err
	}
	if l.mapped == nil || l.mapped.frame == nil || *l.mapped.frame != frame.Camera {
		return false, errors.New("Water and the applied WORLD camera came from different publications")
	}
	return true, nil
}

func (l *Land) ApplyCurrentWaterUV(publication *presentation.UnitFramePublication) (bool, error) {
	return l.applyCurrentWaterUV(publication, nil, nil)
}

func (l *Land) ApplyCurrentWaterUVForFrameV2(publication *presentation.UnitFramePublication, frame *SourceFrameV2) (bool, error) {
	if err := l.checkSourceEarlyBegin(frame); err != nil {
		return false, err
	}
	applied, err := l.applyCurrentWaterUV(publication, frame, nil)
	return applied, frame.renderer.rememberEarlyError(err)
}

func (l *Land) applyCurrentWaterUV(publication *presentation.UnitFramePublication, frame *SourceFrameV2, upload *waterUpload) (bool, error) {
	if l == nil {
		return false, errors.New("Water has no actual WORLD receiver")
	}
	if err := l.window.check(); err != nil {
		return false, err
	}
	if frame == nil && l.window.normalCallbackV2 {
		return false, errors.New("V2 Water requires its explicit acquired-frame publication seam")
	}
	if ready, err := l.currentWaterUVFrameAdmission(publication); err != nil || !ready {
		return false, err
	}
	binding, err := currentWaterUVPublication(l.waterUV, publication)
	if err != nil || publication.Water == nil {
		return false, err
	}
	if l.fullWater != nil {
		return l.applyFullWaterPublicationForFrame(publication, binding, frame, upload)
	}
	if err := l.bindCurrentWaterUV(binding); err != nil {
		return false, err
	}
	l.waterUV = binding
	l.recordWaterSample()
	return true, nil
}

func (l *Land) bindCurrentWaterUVMaterial(material nodeRef, binding *currentWaterUVBinding) error {
	if material == nil {
		return nil
	}
	upload, err := prepareWaterUVUpload(nil, binding)
	if err != nil {
		return err
	}
	return l.writeWaterUVMaterial(material, &upload)
}

func (l *Land) writeWaterUVMaterial(material nodeRef, upload *waterUVUpload) error {
	if material == nil {
		return nil
	}
	s := scene{w: l.window}
	return upload.apply(func(name string, value float64) error {
		s.set(material, "set_shader_parameter", name, value)
		return s.err
	})
}

func (l *Land) bindCurrentWaterUV(binding *currentWaterUVBinding) error {
	previous := l.waterUV
	if l.waterUVIncomplete {
		previous = nil
	}
	return l.uploadCurrentWaterUV(previous, binding)
}

func (l *Land) uploadCurrentWaterUV(previous, binding *currentWaterUVBinding) error {
	upload, err := prepareWaterUVUpload(previous, binding)
	if err != nil {
		return err
	}
	plotUpload := upload
	if len(l.plotGround) > 0 && l.fullWater != nil {
		plotUpload, err = prepareWaterUVUpload(l.plotCameraUV(previous), l.plotCameraUV(binding))
		if err != nil {
			return err
		}
	}
	if upload.count == 0 && plotUpload.count == 0 {
		return err
	}

	l.waterUVIncomplete = true
	if l.mapped != nil {
		var applied nodeRef
		for _, patch := range l.mapped.chunks {
			if patch.water == nil || patch.water == applied {
				continue
			}
			if err := l.writeWaterUVMaterial(patch.water, &upload); err != nil {
				return err
			}
			applied = patch.water
		}
	}
	for _, patch := range l.plotGround {
		if err := l.writeWaterUVMaterial(patch.water, &plotUpload); err != nil {
			return err
		}
	}
	if p := l.captureWater; p != nil {
		if p.water == nil {
			return errors.New("missing minimap water material")
		}
		if err := l.writeWaterUVMaterial(p.water, &upload); err != nil {
			return err
		}
	}
	l.waterUVIncomplete = false
	return nil
}

func (l *Land) retainCurrentWaterUV(previous *Land) error {
	if previous.waterUV == nil {
		return nil
	}
	source := previous.waterUV.source
	if previous.unitFrameIncarnation == 0 ||
		(l.unitFrameIncarnation != 0 && l.unitFrameIncarnation != previous.unitFrameIncarnation) ||
		source.Incarnation != previous.unitFrameIncarnation || source.Ordinal > previous.unitFrameOrdinal {
		return errors.New("retained Water observation belongs to another WORLD")
	}

	if (l.fullWater != nil) != (previous.fullWater != nil) {
		return nil
	}
	copy := *previous.waterUV
	if err := l.uploadCurrentWaterUV(nil, &copy); err != nil {
		return err
	}
	l.waterUV = &copy
	l.recordWaterSample()
	return nil
}

func (l *Land) recordWaterSample() {
	if l.report.Water == nil {
		return
	}
	if l.waterUV != nil {
		source := l.waterUV.source
		l.report.Water.SourceUV = &source
		l.report.Water.Seconds = nil
		return
	}
	if l.waterClock != nil {
		seconds := l.waterClock.waterSeconds
		l.report.Water.Seconds = &seconds
		l.report.Water.SourceUV = nil
	}
}
