//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/presentation"
)

const (
	sourceRendererOutside uint32 = iota
	sourceRendererInside
	sourceRendererWaitingForDisplay
)

type sourceRendererGroupKind uint8

const (
	sourceRendererNoGroup sourceRendererGroupKind = iota
	sourceRendererDefaultViewport
	sourceRendererPrivateImageGroup
)

type sourceRendererGroupReference struct {
	kind                                 sourceRendererGroupKind
	window, group, renderTarget, texture uint64
}

type sourceRenderIdentity struct {
	window, renderTarget, texture     uint64
	windowID, renderThread, glContext int64
	width, height                     uint32
	backend                           string
}

func (a sourceRenderIdentity) valid() bool {
	return a.window != 0 && a.renderTarget != 0 && a.texture != 0 &&
		a.windowID >= 0 && a.renderThread != 0 && a.width != 0 && a.height != 0 &&
		(a.backend == "rd" || (a.backend == "gl_compatibility" && a.glContext != 0))
}

type sourceRenderRDState struct {
	frameHoldKnown, frameHoldMatches                                                                     bool
	frameHoldToken, frameHoldPins, commandFrameHold                                                      int64
	geometryPermit, frameSubmissionFailed, rejectedFrameDrained                                          bool
	matches, recordingOpen, drawList, computeList, raytracingList, colorPermit                           bool
	device, driver, activeToken, recordingSerial, frameSlot, framesDrawn, commandBuffer, pinnedResources int64
}

type sourceNativeOutcome struct {
	called, known, completed bool
}

type sourceRenderScopeResult struct {
	sourceNativeOutcome
	earlyFrameID                                            int64
	earlyConsumer                                           uint64
	identity                                                sourceRenderIdentity
	token, nonce                                            int64
	active, closed, beginCompleted, endCalled, endCompleted bool
	contextMatches, commandPermitActive                     bool
	pinnedResources                                         int64
	selectedGroup, selectedImage, selectedRenderTarget      uint64
	rd                                                      sourceRenderRDState
}

type sourceRenderWindowState struct {
	available, known, backendReady, physicalScopeActive bool
	identity                                            sourceRenderIdentity
	token, nonce                                        int64
	selectedGroup, selectedImage, selectedRenderTarget  uint64
	rd                                                  sourceRenderRDState
	lastClosed                                          sourceRenderScopeResult
	normal                                              sourceNormalState
}

type sourceRenderColorResult struct {
	sourceNativeOutcome
	privateImageColorPrefix
	token, nonce                  int64
	scopeMatches, commandFinished bool
}

type sourceRenderGroupEndResult struct {
	sourceNativeOutcome
	token, nonce                          int64
	endCalled, endCompleted, scopeMatches bool
}

type sourceRendererNative interface {
	observeSourceRenderWindow() (sourceRenderWindowState, error)
	beginSourceRenderScope(int64) (sourceRenderScopeResult, error)
	observeSourceRenderScope(int64) (sourceRenderScopeResult, error)
	endSourceRenderScope(int64) (sourceRenderScopeResult, error)
	beginSourceRenderColor(int64, uint64, uint64, uint32) (sourceRenderColorResult, error)
	endSourceRenderGroup(int64, uint64) (sourceRenderGroupEndResult, error)
}

type sourceRendererGroupHold struct {
	group    presentation.PrivateSceneRenderTargetGroup
	pending  error
	released bool
}

func retainSourceRendererGroup(group presentation.PrivateSceneRenderTargetGroup) (*sourceRendererGroupHold, error) {
	if group == nil {
		return nil, errors.New("source current group has no physical lifetime receiver")
	}
	if err := group.RetainCurrentRenderTargetGroup(); err != nil {
		return nil, err
	}
	return &sourceRendererGroupHold{group: group}, nil
}

func (h *sourceRendererGroupHold) release() error {
	if h == nil || h.released {
		return nil
	}
	if err := resumePrivateImageCall(&h.pending, h.group.ReleaseCurrentRenderTargetGroup); err != nil {
		return err
	}
	h.released = true
	return nil
}

type sourceRendererNativeFrame struct {
	nonce           int64
	token           int64
	beginSlot       *uint32
	beginStored     bool
	endSlot         *uint32
	endValue        uint32
	endStored       bool
	last            sourceRenderScopeResult
	normalEnclosing bool
	earlyFrameID    int64
	earlyConsumer   uint64

	normalEndCheckCalled bool

	replacedGroups []*sourceRendererGroupHold
}

type sourceRendererFrameOwner struct {
	window                      *Window
	native                      sourceRendererNative
	identity                    sourceRenderIdentity
	bound                       bool
	bindError                   error
	retired                     bool
	unboundNative               bool
	unframed                    *sourceRendererUnframedSelection
	normalState, offscreenState uint32
	normalDisplays              uint32
	defaultGroup, currentGroup  sourceRendererGroupReference
	currentHold                 *sourceRendererGroupHold
	retiringHolds               []*sourceRendererGroupHold
	nextNonce                   int64
	frame                       *sourceRendererNativeFrame
	early                       *SourceFrameV2
	earlyPending                *sourceEarlyAcquire
	earlyFailure                error
	groupActive                 bool
	groupKnown                  bool
	initializer                 *sourceRendererColorInitialization
	normal7                     *sourceRendererNormal7

	rootOnscreen, lastOnscreen *sourceRendererOnscreenGroup
	onscreenInitialized        bool
	onscreenBindError          error
}

func (w *Window) currentSourceRendererFrame() (*sourceRendererFrameOwner, error) {
	r := w.sourceRendererFrame
	if r == nil || r.window != w || w.sourceRendererFrameBinding != r || !r.bound || r.retired || r.native == nil {
		var cause error
		if r != nil {
			cause = r.bindError
		}
		return nil, errors.Join(errors.New("actual SOURCE renderer frame receiver is unavailable"), cause)
	}
	return r, nil
}

func (r *sourceRendererFrameOwner) current() error {
	if r == nil || r.window == nil {
		return errors.New("SOURCE renderer frame has no Window owner")
	}
	actual, err := r.window.currentSourceRendererFrame()
	if err != nil || actual != r {
		return errors.Join(err, errors.New("SOURCE renderer owner changed during the physical prefix"))
	}
	return nil
}

func (r *sourceRendererFrameOwner) entered() bool {
	return (r.normalState == sourceRendererInside && r.offscreenState == 0) ||
		(r.normalState == sourceRendererOutside && r.offscreenState == 1)
}

func (r *sourceRendererFrameOwner) busy() bool {
	return r != nil && (r.unboundNative || r.unframed != nil || r.frame != nil || r.early != nil || r.earlyPending != nil || r.initializer != nil || r.normal7 != nil || r.groupActive || len(r.retiringHolds) != 0 || r.onscreenRetirementPending())
}

func (r *sourceRendererFrameOwner) drainHolds() error {
	for len(r.retiringHolds) != 0 {
		if err := r.retiringHolds[0].release(); err != nil {
			return err
		}
		r.retiringHolds[0] = nil
		r.retiringHolds = r.retiringHolds[1:]
	}
	return nil
}

func (r *sourceRendererFrameOwner) selectCurrent(ref sourceRendererGroupReference, hold *sourceRendererGroupHold) {

	old := r.currentHold
	r.currentGroup, r.currentHold = ref, hold
	if old != nil {
		if f := r.frame; f != nil && f.last.active {
			f.replacedGroups = append(f.replacedGroups, old)
		} else {
			r.retiringHolds = append(r.retiringHolds, old)
		}
	}
}

func (r *sourceRendererFrameOwner) resetCurrentAfterEnd() {
	old := r.currentHold
	r.currentGroup, r.currentHold = r.defaultGroup, nil
	if old != nil {
		r.retiringHolds = append(r.retiringHolds, old)
	}
}

func (r *sourceRendererFrameOwner) acceptScope(v sourceRenderScopeResult) error {
	f := r.frame
	if f == nil || !v.known || v.nonce != f.nonce {
		return errors.New("native scope result lacks its exact request nonce")
	}
	if v.token == 0 {
		if v.completed || v.active || v.closed || v.beginCompleted || f.token != 0 {
			return errors.New("native no-acquisition refusal contains an owned prefix")
		}
		f.last = v
		return nil
	}
	if v.token < 0 || (f.token != 0 && v.token != f.token) || v.identity != r.identity ||
		v.earlyFrameID != f.earlyFrameID || v.earlyConsumer != f.earlyConsumer ||
		v.active == v.closed || (v.endCompleted && (!v.closed || !v.endCalled)) {
		return errors.New("native scope result changed its actual owner or lifetime")
	}

	if f.token != 0 && f.last.active && v.active && f.last.identity.backend == "rd" &&
		(v.rd.device != f.last.rd.device || v.rd.driver != f.last.rd.driver ||
			v.rd.recordingSerial != f.last.rd.recordingSerial ||
			v.rd.frameSlot != f.last.rd.frameSlot || v.rd.framesDrawn != f.last.rd.framesDrawn ||
			v.rd.commandBuffer != f.last.rd.commandBuffer) {
		return errors.New("native scope changed its captured RD recording")
	}
	f.token, f.last = v.token, v
	if v.beginCompleted && !f.beginStored {
		*f.beginSlot = 1
		f.beginStored = true
	}
	if v.endCompleted {

		r.retiringHolds = append(r.retiringHolds, f.replacedGroups...)
		f.replacedGroups = nil

		r.groupActive, r.groupKnown = false, true
		if i := r.initializer; i != nil {
			i.bindingReleased, i.currentUnknown = true, false
			i.markSelected(false)
		}
		if p := r.normal7; p != nil && p.frame == f {
			p.binding.bindingReleased, p.binding.currentUnknown = true, false
			p.binding.markSelected(false)
		}
	}
	if v.endCompleted && f.endSlot != nil && !f.endStored {
		r.resetCurrentAfterEnd()
		*f.endSlot = f.endValue
		f.endStored = true
	}
	return nil
}

func (r *sourceRendererFrameOwner) resolveScope() error {
	if err := r.current(); err != nil {
		return err
	}
	f := r.frame
	if f == nil {
		return nil
	}
	var observedErr error
	if f.token == 0 {
		state, err := r.native.observeSourceRenderWindow()
		observedErr = err
		if !state.known || state.identity != r.identity {
			return errors.Join(err, errors.New("unknown scope cannot recover its actual Window"))
		}
		switch {
		case state.physicalScopeActive && state.nonce == f.nonce && state.token > 0:
			f.token = state.token
		case state.lastClosed.known && state.lastClosed.nonce == f.nonce && state.lastClosed.token > 0:
			return errors.Join(err, r.acceptScope(state.lastClosed))
		default:
			return errors.Join(err, errors.New("native scope result remains unresolved; no matching request nonce"))
		}
	}
	v, err := r.native.observeSourceRenderScope(f.token)
	return errors.Join(observedErr, err, r.acceptScope(v))
}

func (r *sourceRendererFrameOwner) begin(offscreen bool) (sourceNativeOutcome, error) {
	result := sourceNativeOutcome{known: true}
	if err := r.current(); err != nil {
		return result, err
	}
	if r.normalState != sourceRendererOutside || r.offscreenState != 0 || r.frame != nil || r.early != nil || r.earlyPending != nil ||
		r.groupActive || !r.groupKnown || r.unframed != nil || len(r.retiringHolds) != 0 {
		return result, errors.New("SOURCE frame begin refused its current enum or pending owner")
	}
	if r.nextNonce == math.MaxInt64 {
		return result, errors.New("native scope request nonce exhausted")
	}
	r.nextNonce++
	slot := &r.normalState
	if offscreen {
		slot = &r.offscreenState
	}
	r.frame = &sourceRendererNativeFrame{nonce: r.nextNonce, beginSlot: slot}
	result.called, result.known = true, false
	v, err := r.native.beginSourceRenderScope(r.nextNonce)
	if e := r.acceptScope(v); e != nil {
		return result, errors.Join(err, e)
	}
	result.known, result.completed = true, v.beginCompleted
	if !v.completed {
		err = errors.Join(err, errors.New("physical scope admission did not fully complete"))
	}
	if v.token == 0 {
		r.frame = nil
	}
	if e := r.current(); e != nil {
		err = errors.Join(err, e)
	}
	if !result.completed {
		err = errors.Join(err, errors.New("provider refused actual SOURCE frame admission"))
	}
	return result, err
}

func (r *sourceRendererFrameOwner) end(offscreen bool) (sourceNativeOutcome, error) {
	result := sourceNativeOutcome{known: true}
	if err := r.current(); err != nil {
		return result, err
	}
	if offscreen {
		if r.offscreenState != 1 || r.normalState != sourceRendererOutside {
			return result, errors.New("SOURCE offscreen end refused its current fields")
		}
	} else if r.normalState != sourceRendererInside || r.offscreenState != 0 {
		return result, errors.New("SOURCE normal end refused its current enum")
	}
	f := r.frame
	if f == nil {
		return result, errors.New("entered SOURCE frame has no actual native token")
	}
	if f.normalEnclosing {
		return result, errors.New("SOURCE normal end requires its actual post-viewport END callback")
	}
	if f.token == 0 {
		if err := r.resolveScope(); err != nil {
			return result, err
		}
	}
	if f.endSlot == nil {
		f.endSlot, f.endValue = &r.normalState, sourceRendererWaitingForDisplay
		if offscreen {
			f.endSlot, f.endValue = &r.offscreenState, 0
		}
	}
	result.called, result.known = true, false
	v, err := r.native.endSourceRenderScope(f.token)
	if e := r.acceptScope(v); e != nil {
		return result, errors.Join(err, e)
	}
	result.known, result.completed = true, v.endCompleted
	if v.endCompleted {
		r.frame = nil
		err = errors.Join(err, r.drainHolds())
	}
	err = errors.Join(err, r.current())
	if !result.completed {
		err = errors.Join(err, errors.New("provider retained the unfinished native frame end"))
	}
	return result, err
}

func (r *sourceRendererFrameOwner) finishUnenteredScope() error {
	if r.frame == nil {
		return nil
	}
	if err := r.resolveScope(); err != nil {
		return err
	}
	f := r.frame
	if f.last.beginCompleted {
		return errors.New("recovered entered frame requires its actual SOURCE end")
	}
	v, err := r.native.endSourceRenderScope(f.token)
	if e := r.acceptScope(v); e != nil {
		return errors.Join(err, e)
	}
	if !v.endCompleted {
		return errors.Join(err, errors.New("partial physical admission remains owned"))
	}
	r.frame = nil
	return errors.Join(err, r.drainHolds())
}

func (r *sourceRendererFrameOwner) admitInitializer() error {
	if err := r.current(); err != nil {
		return err
	}
	if r.initializer != nil || r.unframed != nil || !r.groupKnown || len(r.retiringHolds) != 0 {
		return errors.New("SOURCE renderer retains unfinished constructor cleanup")
	}
	state, err := r.native.observeSourceRenderWindow()
	if err != nil {
		return err
	}
	if !state.known || !state.backendReady || state.identity != r.identity ||
		state.selectedGroup != 0 || r.groupActive {
		return errors.New("initializer admission found an unavailable Window or foreign physical group")
	}
	if r.frame == nil {
		if state.physicalScopeActive || r.entered() {
			return errors.New("initializer has no matching owned physical frame")
		}
		return nil
	}
	f := r.frame
	if f.token <= 0 || !r.entered() || !state.physicalScopeActive ||
		state.token != f.token || state.nonce != f.nonce {
		return errors.New("initializer cannot borrow an unresolved or foreign command scope")
	}
	if err := r.resolveScope(); err != nil {
		return err
	}
	if !f.last.active || !f.last.beginCompleted || !f.last.contextMatches {
		return errors.New("initializer lost its entered native context")
	}
	return nil
}

func sourceRendererRefusal(operation string) error {
	return fmt.Errorf("actual SOURCE renderer %s did not complete", operation)
}
