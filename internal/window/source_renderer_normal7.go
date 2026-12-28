//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"math"
	"slices"

	"bonasusx5/internal/presentation"
)

type sourceRendererNormal7Native interface {
	beginSourceRenderNormal7(int64, uint64, uint64, uint32, float32, uint32) (sourceNormal7BeginResult, error)
	drawSourceRenderNormal7(int64, uint64, []currentSourceNativeOperation) (sourceNormal7DrawResult, error)
	privateImageGroupObserve(uint64) (privateImageGroupState, error)
}

type sourceNormal7BeginResult struct {
	color                                                       sourceRenderColorResult
	reference                                                   sourceRendererGroupReference
	frame                                                       privateSceneNativeFrame
	depthStencilCalled, depthStencilResult, attachmentsObserved bool
	generation, clearSerial, initializedAspects                 int64
}

type sourceNormal7DrawResult struct {
	called, known, scopeMatches, commandFinished, lastRecording bool
	token, nonce, operationCount, operationsCompleted           int64
	generation, clearSerial, initializedAspects                 int64
	reference                                                   sourceRendererGroupReference
	frame                                                       privateSceneNativeFrame
	provenanceKnown                                             bool
	producer                                                    SourceNormalProducerWrite
	provenanceError                                             string
}

type sourceNormal7Production struct {
	window       *Window
	renderer     *sourceRendererFrameOwner
	frame        *sourceRendererNativeFrame
	target       *privateSceneTarget
	targetOwner  presentation.PrivateSceneRenderTargetGroup
	progress     DrawProgress
	reference    sourceRendererGroupReference
	token, nonce int64
	clear        sourceRendererClearSnapshot
	depth        float32
	stencil      uint32
	before       privateSceneNativeFrame
	begin        sourceNormal7BeginResult
	draw         sourceNormal7DrawResult
	end          sourceRenderGroupEndResult
	completed    bool
}

type sourceRendererNormal7 struct {
	binding sourceRendererColorInitialization
	frame   *sourceRendererNativeFrame
	target  *privateSceneTarget
	scope   *privateSceneDrawScope
}

func (r *sourceRendererFrameOwner) admitSourceNormal7(ref sourceRendererGroupReference) error {
	if err := r.current(); err != nil {
		return err
	}
	f := r.frame
	if f == nil || !f.normalEnclosing || f.token <= 0 || f.nonce <= 0 ||
		!f.beginStored || !f.last.known || !f.last.active || !f.last.beginCompleted || !f.last.contextMatches ||
		f.last.token != f.token || f.last.nonce != f.nonce ||
		f.last.commandPermitActive || f.endSlot != nil || !r.window.drawRunning ||
		r.normalState != sourceRendererInside || r.offscreenState != 0 ||
		r.groupActive || !r.groupKnown || r.normal7 != nil || r.initializer != nil || r.unframed != nil {
		return errors.New("scoped normal7 requires the already entered returning normal callback")
	}
	if ref.kind != sourceRendererPrivateImageGroup || ref.window != r.identity.window ||
		ref.group == 0 || ref.texture == 0 || ref.renderTarget == 0 {
		return errors.New("scoped normal7 requires the same Window's actual image group")
	}
	return nil
}

func (p *sourceRendererNormal7) finish() error {
	if p.binding.finished {
		return nil
	}
	if p.binding.renderer.frame != p.frame {
		return errors.New("normal7 cleanup refuses a replacement frame")
	}
	if err := p.binding.finish(); err != nil {
		return err
	}
	r := p.binding.renderer
	if p.target != nil {
		p.target.drawing = false
		if r.window.privateSceneScope == p.scope {
			r.window.privateSceneScope = nil
		}
	}
	if r.normal7 == p {
		r.normal7 = nil
	}
	return nil
}

func (r *sourceRendererFrameOwner) executeSourceNormal7(target sourceRendererColorTarget,
	operations []currentSourceNativeOperation, holdSlot **sourceRendererGroupHold) (out sourceNormal7Production, err error) {
	if err = r.admitSourceNormal7(target.reference); err != nil {
		return out, err
	}
	native, ok := r.native.(sourceRendererNormal7Native)
	if !ok {
		return out, errors.New("actual Window lacks the scoped normal7 bridge")
	}
	hasRecording := false
	for _, op := range operations {
		if op.sourceCamera {
			return out, errors.New("scoped normal7 does not support replacement source_camera")
		}
		hasRecording = hasRecording || op.clear || len(op.instances) != 0
	}
	var hold *sourceRendererGroupHold
	if holdSlot != nil {
		hold = *holdSlot
		if hold == nil || hold.released || hold.pending != nil || hold.group != target.owner || hold == r.currentHold {
			return out, errors.New("normal7 lost the original prospective target hold")
		}
		if slices.Contains(r.retiringHolds, hold) || slices.Contains(r.frame.replacedGroups, hold) {
			return out, errors.New("normal7 prospective hold is already retiring")
		}
	} else {
		var e error
		hold, e = retainSourceRendererGroup(target.owner)
		if e != nil {
			return out, e
		}
	}
	pending := &sourceRendererNormal7{frame: r.frame, binding: sourceRendererColorInitialization{
		window: r.window, renderer: r, target: target, prospective: hold}}
	r.normal7 = pending
	if holdSlot != nil {
		*holdSlot = nil
	}
	i := &pending.binding
	out = sourceNormal7Production{window: r.window, renderer: r, frame: r.frame, progress: r.window.drawFrame,
		reference: target.reference, targetOwner: target.owner, token: r.frame.token, nonce: r.frame.nonce}
	defer func() {
		i.bodyFinished, i.originalError = true, err
		finishErr := pending.finish()
		out.end = i.end
		if err == nil && finishErr == nil && (!i.end.known || !i.end.endCompleted) {
			finishErr = errors.New("normal7 has no observed exact group end")
		}
		err = errors.Join(err, finishErr)
		out.completed = err == nil
		if r.normal7 == pending {
			err = &privateImageError{err, pending.finish}
		}
	}()
	if err = r.current(); err != nil || r.frame != pending.frame {
		return out, errors.Join(err, errors.New("normal7 owner changed during target retain"))
	}
	if err = r.resolveScope(); err != nil {
		return out, err
	}
	f := r.frame
	if f != pending.frame || !f.normalEnclosing || r.normalState != sourceRendererInside || r.offscreenState != 0 ||
		!r.window.drawRunning || !f.last.active || !f.last.contextMatches || f.last.commandPermitActive ||
		f.last.selectedGroup != 0 || f.last.selectedImage != 0 || f.last.selectedRenderTarget != 0 {
		return out, errors.New("normal7 admission found a selected or unfinished native command")
	}
	state, e := native.privateImageGroupObserve(target.reference.group)
	if e != nil {
		return out, e
	}
	ref := target.reference
	if state.window != ref.window || state.image != ref.texture || state.target != ref.renderTarget ||
		!state.ready || state.selected {
		return out, errors.New("normal7 cold group changed its actual Window/image/target")
	}
	out.before = state.frame

	if err = r.current(); err != nil || r.frame != f || !f.normalEnclosing ||
		r.normalState != sourceRendererInside || r.offscreenState != 0 || !r.window.drawRunning {
		return out, errors.Join(err, errors.New("normal7 owner changed before current clear read"))
	}
	current, e := r.window.sourceRendererClear.currentOperands(
		r.window.sourceRendererWord3E4, r.window.sourceRendererWord3E4Observed)
	if e != nil {
		return out, e
	}

	if target.normal7Color != nil {
		current.packedARGB = *target.normal7Color
	}
	i.clear = sourceRendererClearSnapshotOf(current.packedARGB)
	out.clear, out.depth, out.stencil = i.clear, current.sourceDepth, current.stencil

	if math.IsNaN(float64(out.depth)) || math.IsInf(float64(out.depth), 0) || out.depth < 0 || out.depth > 1 {
		return out, errors.New("scoped normal7 current source depth is outside the backend domain")
	}
	out.begin, err = native.beginSourceRenderNormal7(f.token, ref.group, ref.texture, i.clear.packedARGB, out.depth, out.stencil)
	b := out.begin.color
	i.prefix = b
	matched := b.token == f.token && b.nonce == f.nonce && b.scopeMatches
	if b.bindingKnown && (!b.bindingAcquired || matched) {
		r.groupKnown = true
		if b.bindingAcquired {
			err = errors.Join(err, i.acceptBinding())
		} else {
			i.bindingReleased = true
		}
	} else if b.beginCalled {
		i.prefix.bindingKnown = false
		i.currentUnknown, r.groupKnown = true, false
	}
	if err != nil {
		return out, err
	}
	v := out.begin
	if !matched || !b.known || !b.completed || !b.bindingAcquired || !b.clearKnown ||
		!b.clearCalled || !b.clearResult || !b.commandFinished || !v.depthStencilCalled ||
		!v.depthStencilResult || !v.attachmentsObserved || v.generation <= 0 || v.clearSerial <= 0 ||
		v.initializedAspects != 6 || v.reference != ref || v.frame.Epoch == out.before.Epoch ||
		v.frame.Status != privateSceneRawFramePending || v.frame.Reason != privateSceneRawReasonNone ||
		!v.frame.RawSceneClearSubmitted || v.frame.ScenePathCompleted {
		return out, errors.New("normal7 has no exact eager color and DS6 result")
	}
	if err = r.current(); err != nil || r.frame != f || !f.normalEnclosing ||
		r.normalState != sourceRendererInside || r.offscreenState != 0 || !r.window.drawRunning {
		return out, errors.Join(err, errors.New("normal7 frame changed before ordered body"))
	}
	out.draw, err = native.drawSourceRenderNormal7(f.token, ref.group, operations)
	if err != nil {
		return out, err
	}
	d := out.draw
	if !d.called || !d.known || !d.scopeMatches || !d.commandFinished ||
		d.token != f.token || d.reference != ref || d.operationCount != int64(len(operations)) ||
		d.operationsCompleted != d.operationCount || d.frame.Epoch != v.frame.Epoch ||
		d.frame.EngineFrame != v.frame.EngineFrame || d.frame.Status != privateSceneRawFrameSubmitted ||
		d.frame.Reason != privateSceneRawReasonNone || !d.frame.RawSceneClearSubmitted || !d.frame.ScenePathCompleted ||
		(hasRecording && !d.lastRecording) ||
		(d.lastRecording && (d.nonce != f.nonce || d.generation != v.generation ||
			d.clearSerial < v.clearSerial || d.initializedAspects != 6)) {
		return out, errors.New("normal7 ordered body/direct publication has no exact complete result")
	}

	if err = r.resolveScope(); err != nil {
		return out, err
	}
	if r.frame != f || !f.last.active || !f.last.contextMatches || f.last.commandPermitActive ||
		f.last.selectedGroup != ref.group || f.last.selectedImage != ref.texture || f.last.selectedRenderTarget != ref.renderTarget {
		return out, errors.New("normal7 publication lost its exact frame binding")
	}
	return out, nil
}

func (p *GeometryResidency) drawSourceNormal7Target(token presentation.PrivateSceneTarget,
	operations []currentSourceNativeOperation) (out sourceNormal7Production, err error) {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return out, err
	}
	g := held.imageGroup
	if !held.ready || held.port == nil || held.camera == 0 || g == nil || g.pool != p ||
		!g.ready || g.retiring || g.selected || held.camera != g.state.camera {
		return out, errors.New("scoped normal7 requires its cold completed same-pool target")
	}
	r, err := p.w.currentSourceRendererFrame()
	if err != nil {
		return out, err
	}
	ref := sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup,
		window: g.state.window, group: g.native, texture: g.state.image, renderTarget: g.state.target}
	if err = r.admitSourceNormal7(ref); err != nil {
		return out, err
	}
	scope, err := p.beginPrivateSceneDraw(held)
	if err != nil {
		return out, err
	}
	held.published = false
	out, err = r.executeSourceNormal7(sourceRendererColorTarget{reference: ref, owner: g}, operations, nil)
	out.target, out.progress = held, scope.progress
	held.lastFrame = out.draw.frame
	if err == nil && !p.w.completePrivateSceneDraw(scope, out.before, out.draw.frame) {
		err = errors.New("scoped normal7 target did not complete its exact physical scene")
	}
	if r.normal7 != nil {
		r.normal7.target, r.normal7.scope = held, scope
	} else {
		held.drawing = false
		if p.w.privateSceneScope == scope {
			p.w.privateSceneScope = nil
		}
	}
	out.completed = out.completed && err == nil
	held.published = out.completed
	if err != nil && p.w.drawFailure == nil {
		p.w.drawFailure = err
	}
	return out, err
}
