//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "bonasusx5/internal/nap"

type bodyDiffuse uint8

const (
	diffuseUnknown bodyDiffuse = iota
	diffuseMaterial
	diffuseVertex
)

type bodyMaterialPrefix struct {
	next    int
	diffuse bodyDiffuse
}

func (pass *currentUnitDrawPass) previousDiffuse() bodyDiffuse {
	if pass.material.next != pass.reached {
		return diffuseUnknown
	}
	return pass.material.diffuse
}

func (pass *currentUnitDrawPass) completeBodyMaterial(sh *nap.RestShape) {
	prev := pass.previousDiffuse()
	pass.material = bodyMaterialPrefix{next: pass.reached + 1}
	if sh != nil && deferredWorldAlpha(sh.Alpha, pass.deferAlpha) {
		pass.deferredMaterial = true
		pass.material.diffuse = prev
		return
	}
	if sh == nil || !currentDefaultMaterial(sh) || sh.Raster.Vertex == nil {
		return
	}
	if sh.Texturing != nil && sh.Texturing.ApplyMode == 0 {
		return
	}
	v := sh.Raster.Vertex
	if v.Light > 1 || v.Vertex > 2 {
		return
	}
	switch {
	case v.Light == 0:
		pass.material.diffuse = prev
	case v.Vertex == 2:
		pass.material.diffuse = diffuseVertex
	default:
		pass.material.diffuse = diffuseMaterial
	}
}

func (job *currentUnitSubmission) startBodyMaterial(pass *currentUnitDrawPass) {
	pass.material = bodyMaterialPrefix{next: pass.reached, diffuse: job.diffuse}
	job.diffuse = diffuseUnknown
}

func (job *currentUnitSubmission) endBodyMaterial(pass *currentUnitDrawPass, complete bool) {
	if complete {
		job.diffuse = pass.previousDiffuse()
	}
	if !complete || pass.deferredMaterial || len(pass.report.Partial) != 0 {
		job.brokenTail = true
	}
}

func (prev bodyDiffuse) lightlessColor(sh *nap.RestShape, observed currentRigidLightlessObservation, state OrdinaryLightingState) (currentLight0ColorPolicy, error) {
	if !observed.complete || !state.Observed || (prev != diffuseMaterial && prev != diffuseVertex) {
		return invariantLight0Color(sh, observed)
	}
	if err := validateLight0ColorShape(sh); err != nil {
		return currentLight0ColorPolicy{}, err
	}
	return currentLight0ColorPolicy{valid: true, diffuseColor0: state.ColorVertex && prev == diffuseVertex}, nil
}

type bodyMaterialTail struct {
	ordinal     uint64
	incarnation uint32
	diffuse     bodyDiffuse
}

func (job *currentUnitSubmission) takeBodyMaterial(l *Land) {
	o := l.window.currentLightOwnerOrNil()
	if o == nil {
		return
	}
	previous := o.bodyTail
	o.bodyTail = bodyMaterialTail{}
	frame := job.publication.Frame
	if previous.incarnation != 0 && previous.incarnation == frame.Incarnation && previous.incarnation == l.unitFrameIncarnation &&
		previous.ordinal == l.unitFrameOrdinal && previous.ordinal <= frame.Ordinal &&
		!frame.RenderInterfaceOnly && !frame.CaptureWorld && len(job.publication.Partial) == 0 {
		job.diffuse = previous.diffuse
	}
}

func (job *currentUnitSubmission) retainBodyMaterial(l *Land, applied bool) {
	if !applied || !job.done || job.brokenTail || job.diffuse == diffuseUnknown || job.next != len(job.publication.Draws) || len(job.publication.Partial) != 0 {
		return
	}
	o := l.window.currentLightOwnerOrNil()
	frame := job.publication.Frame
	if o == nil || frame.Incarnation == 0 || frame.Incarnation != l.unitFrameIncarnation || frame.Ordinal != l.unitFrameOrdinal ||
		frame.RenderInterfaceOnly || frame.CaptureWorld || !l.window.textures.ordinary.Observed {
		return
	}
	for i := range job.reports {
		if len(job.reports[i].Partial) != 0 {
			return
		}
	}
	o.bodyTail = bodyMaterialTail{ordinal: frame.Ordinal, incarnation: frame.Incarnation, diffuse: job.diffuse}
}
