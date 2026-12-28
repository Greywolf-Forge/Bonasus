//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

func (pass *currentUnitDrawPass) captureSourcePart(part *spatialPart) error {
	if pass.sourceCapture == nil {
		return nil
	}
	stencil := pass.sourceStencil
	pass.sourceStencil = [11]uint32{}
	return pass.sourceCapture(part, stencil)
}

func (w *Window) captureCurrentSourcePart(part *spatialPart, stencil [11]uint32) error {
	return w.freezeCurrentSourcePart(part, stencil, false)
}

func (w *Window) freezeCurrentSourcePart(part *spatialPart, stencil [11]uint32, isolated bool) (err error) {
	if part == nil {
		return errors.New("source completion lost its native part")
	}
	previous := part.sourceDraw
	part.sourceDraw = currentSourceNativeInstance{}
	defer func() {
		if err != nil {

			s := scene{w: w}
			if part.node != nil {
				s.set(part.node, "set_visible", false)
			}
			part.visible = false
			err = errors.Join(err, s.err)
		}
	}()

	if !part.displayPending && (isolated || previous.objectID != 0 && previous.objectID == part.displayInstance) {
		err = w.validateSpatialPartTarget(part)
	} else {
		err = w.commitSpatialPartTarget(part)
	}
	if err != nil {
		return err
	}
	id, err := w.validatedSourceInstanceID(part)
	if err != nil {
		return err
	}
	var candidate uint64
	if !isolated && id == previous.objectID {
		candidate = previous.materialID
	}
	snapshot, err := w.snapshotCurrentSourceMaterial(part, id, isolated, candidate)
	if err != nil {
		return err
	}
	part.sourceDraw = currentSourceNativeInstance{objectID: id, materialID: snapshot, stencil: stencil}
	if w.measureAssets {
		w.unitDrawWork.SourceNativeCompletedParts++
	}
	return nil
}

func (w *Window) appendCurrentSourceParts(operation *currentSourceNativeOperation, pass *currentUnitDrawPass, first int) error {
	if operation == nil {
		return errors.New("source occurrence has no destination operation")
	}
	parts, err := pass.currentSourcePartStorage()
	if err != nil {
		return err
	}
	if first < 0 || first > pass.reached || pass.reached > len(parts) {
		return errors.New("source occurrence changed its reached native part range")
	}
	if pass.target != nil {
		if err := pass.context.check(); err != nil {
			return err
		}
	}
	for i := first; i < pass.reached; i++ {
		part := &parts[i]
		if !part.visible {
			continue
		}
		frozen := part.sourceDraw
		if frozen.objectID == 0 || frozen.materialID == 0 {
			return errors.New("source part bypassed its completed native material snapshot")
		}
		id, err := w.currentSourceInstanceIdentity(part)
		if err != nil {
			return err
		}
		if id != frozen.objectID {
			return errors.New("source part changed its native identity after completion")
		}
		operation.instances = append(operation.instances, frozen)
	}
	return nil
}

func (pass *currentUnitDrawPass) currentSourcePartStorage() ([]spatialPart, error) {
	if pass == nil || pass.figure == nil {
		return nil, errors.New("source occurrence has no physical figure")
	}
	if draw := pass.target; draw != nil {
		if pass.figure.current == nil || draw.retiring || draw.target == nil || draw.figure != pass.figure.current ||
			draw.borrow != pass.context.target || draw.target.borrow != draw.borrow || draw.target.failure != nil {
			return nil, errors.New("source occurrence changed its subordinate target cursor")
		}
		return draw.parts, nil
	}
	return pass.figure.parts, nil
}
