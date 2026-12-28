// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"
	"math"
)

type CurrentContourCleanupError struct {
	cause       error
	constructor *CurrentAVSlot
	output      *CurrentAVSlot
	pending     interface{ FinishCleanup() error }
	oldTerminal CurrentAVReference
	record      *CurrentContourRecordState
}

func (e *CurrentContourCleanupError) Error() string {
	return fmt.Sprintf("CURRENT contour cleanup pending: %v", e.cause)
}
func (e *CurrentContourCleanupError) Unwrap() error { return e.cause }

func (e *CurrentContourCleanupError) FinishCaller() error { return e.FinishCleanup() }

func (e *CurrentContourCleanupError) ResumeConstructor() error {
	if e == nil {
		return nil
	}
	resume, ok := e.pending.(interface{ ResumeConstructor() error })
	if !ok {
		return unsupportedCurrent("contour cleanup has no reached resumable constructor")
	}
	if err := resume.ResumeConstructor(); err != nil {
		e.cause = err
		return e
	}
	return nil
}

func (e *CurrentContourCleanupError) FinishCleanup() error {
	if e == nil {
		return nil
	}
	if e.pending != nil {
		if err := e.pending.FinishCleanup(); err != nil {
			e.cause = err
			return e
		}
		e.pending = nil
	}
	if !e.oldTerminal.IsNull() {
		if err := e.oldTerminal.FinishRelease(); err != nil {
			e.cause = err
			return e
		}
		e.oldTerminal = CurrentAVReference{}
	}
	for _, local := range []*CurrentAVSlot{e.output, e.constructor} {
		if local != nil {
			if err := local.Clear(); err != nil {
				e.cause = err
				return e
			}
		}
	}
	e.output, e.constructor = nil, nil
	return nil
}

func (e *CurrentContourCleanupError) stop(cause error) error {
	e.cause = cause

	errors.As(cause, &e.pending)
	return e
}

func (s *PlotMetadata) replacePhysicalContour(id int, useZ bool, call currentMetadataWalk) (int, string, error) {
	old := s.nodes[id]
	life, err := currentAVLifetimeOf(old)
	if err != nil {
		return id, "", err
	}
	if life.terminal || old.geometry == nil {
		return id, "", unsupportedCurrent("contour copy requires a live physical Geometry")
	}
	prototype, err := s.AVReference(id)
	if err != nil {
		return id, "", err
	}
	geometry, err := CopyPlotContourGeometry(old.currentShape(), useZ)
	if err != nil {
		return id, "", err
	}

	geometry.Shape.currentShader, geometry.Shape.currentShaderState = nil, nil
	geometry.Shape.ShaderImplementation = 0
	object, err := s.newCurrentGeneratedGeometry(geometry.Shape)
	if err != nil {
		return id, "", err
	}
	n := s.nodes[object]
	ref, err := s.AVReference(object)
	if err != nil {
		return id, "", err
	}
	locals := &CurrentContourCleanupError{constructor: new(CurrentAVSlot)}
	if err := locals.constructor.Set(ref); err != nil {
		return id, "", locals.stop(err)
	}

	skin, err := s.GeometrySkinReference(id)
	if err != nil {
		return id, "", locals.stop(err)
	}
	geometry.Shape.Bones, geometry.Shape.SkinIssue = 0, ""
	if !skin.IsNull() {
		if err := s.copyPhysicalContourSkin(n, skin.state); err != nil {
			return id, "", locals.stop(err)
		}
		geometry.Shape.Bones = len(n.geometry.skin.bones)
	}
	n.shape = &geometry.Shape
	geometry.Shape.Object = uint32(object)
	n.local = old.local
	n.local.Scale = math.Float32frombits(math.Float32bits(n.local.Scale) & 0x7fffffff)

	n.drawOrigin = old.currentDrawImport()
	if err := s.CopyOnlyProperties(object, prototype); err != nil {
		return id, "", locals.stop(err)
	}
	if err := s.PrepareUnitProperties(object); err != nil {
		return id, "", locals.stop(err)
	}
	locals.output = new(CurrentAVSlot)
	if err := locals.output.Set(ref); err != nil {
		return id, "", locals.stop(err)
	}
	if err := locals.constructor.Clear(); err != nil {
		return id, "", locals.stop(err)
	}
	locals.constructor = nil

	if err := s.update(object, true); err != nil {
		return id, "", locals.stop(err)
	}
	parent, source := old.parent, old.source
	if parent < 0 {
		return id, "", locals.stop(unsupportedCurrent("contour replacement requires its reached BODY attachment owner"))
	}
	if err := s.Detach(id); err != nil {
		if life.terminal && !life.retired {
			locals.oldTerminal = prototype
		}
		return id, "", locals.stop(err)
	}
	if err := s.Attach(parent, object, true); err != nil {
		return id, "", locals.stop(err)
	}
	if call.common {
		if call.prepare == nil {
			return id, "", locals.stop(unsupportedCurrent("common contour replacement lacks its reached parent Prepare"))
		}
		if err := call.prepare(parent); err != nil {
			return id, "", locals.stop(err)
		}
	} else {
		if err := s.PrepareUnitProperties(parent); err != nil {
			return id, "", locals.stop(err)
		}
		if err := s.RefreshLightScopes(parent); err != nil {
			return id, "", locals.stop(err)
		}
		if err := s.updateAndParents(parent); err != nil {
			return id, "", locals.stop(err)
		}
	}

	old.replacement = object + 1
	if call.publish != nil {
		call.publish(old, n)
	}
	reference := call.reference
	if !call.common {
		reference = func() (float32, error) { return s.referenceZ, nil }
	}
	if reference == nil {
		return id, "", locals.stop(unsupportedCurrent("common contour replacement lacks its late model Local.Z"))
	}
	if err := geometry.registerWorldReference(n.world, reference); err != nil {
		return id, "", locals.stop(err)
	}
	row := PlotContourRegistration{
		Object: object, Source: source, World: n.world, PlotContourGeometry: geometry,
	}
	if call.initializeContourRecord != nil {

		row.contourRecord = &CurrentContourRecordState{Byte10: 1, Byte11: 1}
		locals.record = row.contourRecord
		if err := call.initializeContourRecord(row.contourRecord); err != nil {
			return id, "", locals.stop(err)
		}

		row.contourRecord.Byte10 = 0
		if useZ {
			row.contourRecord.Byte10 = 1
		}
	}
	s.contours = append(s.contours, row)
	if call.common {

		n.geometry.data.current.commonContour = true
	}
	if err := locals.output.Clear(); err != nil {
		return object, "", locals.stop(err)
	}
	return object, "", nil
}
