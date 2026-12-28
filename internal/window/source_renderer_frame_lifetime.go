//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"fmt"
	"slices"
)

func (w *Window) initializeSourceRendererFrame() error {
	if !w.observedMapping {
		return errors.New("SOURCE frame owner requires the observed initial native client")
	}
	if w.sourceRendererFrame != nil || w.sourceRendererFrameBinding != nil {
		return errors.New("SOURCE frame owner was already bound or refused")
	}
	r := &sourceRendererFrameOwner{window: w, native: w, groupKnown: true}
	w.sourceRendererFrame, w.sourceRendererFrameBinding = r, r
	lease, root, rootErr := w.acquireSourceOnscreenColor()

	_ = r.initializeOnscreenColor(lease, root, rootErr)
	var state sourceRenderWindowState
	var callErr error
	unwind := w.withNativeCall(func() {
		if callErr = w.checkSynchronousRenderer(); callErr != nil {
			return
		}
		state, callErr = w.observeSourceRenderWindow()
	})
	terminalErr := state.normal.v2Retirement(state, false)
	r.unboundNative = state.available && (!state.known || state.physicalScopeActive || state.selectedGroup != 0 || terminalErr != nil)
	if err := errors.Join(callErr, unwind, terminalErr); err != nil {
		r.bindError = err
		return nil
	}
	if !state.known || !state.backendReady || !state.identity.valid() ||
		state.physicalScopeActive || state.selectedGroup != 0 || state.lastClosed.known {
		r.bindError = errors.New("SOURCE frame owner cannot bind a missing, late or foreign native context")
		return nil
	}
	r.identity = state.identity
	r.defaultGroup = sourceRendererGroupReference{kind: sourceRendererDefaultViewport,
		window: state.identity.window, renderTarget: state.identity.renderTarget, texture: state.identity.texture}
	r.currentGroup, r.bound = r.defaultGroup, true
	return nil
}

func (w *Window) beginSourceRendererNormalFrame() (sourceNativeOutcome, error) {
	return w.sourceRendererFrameCall(false, true)
}
func (w *Window) beginSourceRendererOffscreenFrame() (sourceNativeOutcome, error) {
	return w.sourceRendererFrameCall(true, true)
}
func (w *Window) endSourceRendererNormalFrame() (sourceNativeOutcome, error) {
	return w.sourceRendererFrameCall(false, false)
}
func (w *Window) endSourceRendererOffscreenFrame() (sourceNativeOutcome, error) {
	return w.sourceRendererFrameCall(true, false)
}
func (w *Window) sourceRendererFrameCall(offscreen, begin bool) (sourceNativeOutcome, error) {
	var result sourceNativeOutcome
	if err := w.check(); err != nil {
		return result, err
	}
	r, err := w.currentSourceRendererFrame()
	if err != nil {
		return result, err
	}
	var callErr error
	unwind := w.withNativeCall(func() {
		if callErr = w.checkSynchronousRenderer(); callErr != nil {
			return
		}
		if begin {
			result, callErr = r.begin(offscreen)
		} else {
			result, callErr = r.end(offscreen)
		}
	})
	return result, errors.Join(callErr, unwind)
}

type sourceRendererUnframedSelection struct {
	group *privateSceneRenderTargetGroup
	hold  *sourceRendererGroupHold
}

func (r *sourceRendererFrameOwner) finishUnframedSelection() error {
	pending := r.unframed
	if pending == nil {
		return nil
	}
	state, err := r.window.privateImageGroupObserve(pending.group.native)
	if err != nil {
		return err
	}
	g := pending.group
	if state.window != r.identity.window || state.image != g.state.image || state.target != g.state.target ||
		(state.selected && state.normalMode != 7) {
		return errors.New("unframed current observation changed its actual group")
	}
	if state.selected {
		r.selectCurrent(sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup,
			window: state.window, group: g.native, renderTarget: state.target, texture: state.image}, pending.hold)
		g.selected = true
		pending.hold = nil
	}
	if err := pending.hold.release(); err != nil {
		return err
	}
	r.unframed = nil
	return r.drainHolds()
}

func (w *Window) beginSourceRendererNormal7Group(g *privateSceneRenderTargetGroup, clear [4]float32) (bool, error) {
	r := w.sourceRendererFrame
	if r == nil || !r.bound {
		if w.sourceRendererFrameBusy() {
			return false, errors.New("unbound renderer retains unresolved physical ownership")
		}
		return w.privateImageGroupScope(g.native, true, clear)
	}
	if err := r.current(); err != nil {
		return false, err
	}
	if r.busy() || r.unframed != nil {
		return false, errors.New("unscoped normal7 cannot enter an owned command scope")
	}
	hold, err := retainSourceRendererGroup(g)
	if err != nil {
		return false, err
	}
	pending := &sourceRendererUnframedSelection{group: g, hold: hold}
	r.unframed = pending
	var accepted bool
	var callErr error
	unwind := w.withNativeCall(func() {
		accepted, callErr = w.privateImageGroupScope(g.native, true, clear)
		if accepted {
			r.selectCurrent(sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup,
				window: g.state.window, group: g.native, renderTarget: g.state.target, texture: g.state.image}, hold)
			pending.hold, r.unframed = nil, nil
			callErr = errors.Join(callErr, r.drainHolds())
		} else if callErr == nil {
			if e := hold.release(); e != nil {
				callErr = e
			} else {
				r.unframed = nil
			}
		} else {
			callErr = errors.Join(callErr, r.finishUnframedSelection())
		}
	})
	err = errors.Join(callErr, unwind)
	if err != nil && r.unframed != nil {
		return accepted, &privateImageError{err, r.finishUnframedSelection}
	}
	return accepted, err
}

func (w *Window) closeSourceRendererFrame() error {
	if w.sourceRendererFrameBinding != w.sourceRendererFrame {
		return errors.New("Window shutdown refuses a replaced SOURCE renderer owner")
	}
	r := w.sourceRendererFrameBinding
	if r == nil {
		return nil
	}
	if r.retired {
		return r.drainHolds()
	}
	if !r.bound {
		if r.unboundNative {
			state, err := w.observeSourceRenderWindow()
			terminalErr := state.normal.v2Retirement(state, w.normalCallbackAttempted)
			if err != nil || terminalErr != nil || !state.known || state.physicalScopeActive || state.selectedGroup != 0 {
				return errors.Join(err, terminalErr, errors.New("unbound renderer has unresolved physical scope ownership"))
			}
			r.unboundNative = false
		}
		if err := r.drainHolds(); err != nil {
			return err
		}
		if err := r.closeOnscreenColor(); err != nil {
			return err
		}
		r.retired = true
		return nil
	}
	var callErr error
	unwind := w.withNativeCall(func() {
		if callErr = r.finishUnframedSelection(); callErr != nil {
			return
		}

		if r.initializer != nil {
			callErr = r.initializer.finish()
			if r.groupActive || !r.groupKnown {
				return
			}
		}
		if r.normal7 != nil {
			if err := r.normal7.finish(); err != nil {
				callErr = errors.Join(callErr, err)
				return
			}
		}
		normalRetired := false
		if (r.frame != nil && r.frame.normalEnclosing) || r.early != nil || r.earlyPending != nil {
			done, err := w.retireSourceNormalEnclosing(r)
			callErr = errors.Join(callErr, err)
			if !done {
				return
			}
			normalRetired = true
		}
		if r.frame != nil {
			if err := r.resolveScope(); err != nil {
				callErr = errors.Join(callErr, err)
				return
			}
			var err error
			switch {
			case r.frame.last.closed && r.frame.last.endCompleted && r.frame.endStored:
				r.frame = nil
			case r.normalState == sourceRendererInside && r.offscreenState == 0:
				_, err = r.end(false)
			case r.offscreenState == 1 && r.normalState == sourceRendererOutside:
				_, err = r.end(true)
			case !r.frame.last.beginCompleted:
				err = r.finishUnenteredScope()
			default:
				err = errors.New("Window teardown cannot close a mismatched SOURCE frame")
			}
			if err != nil {
				callErr = errors.Join(callErr, err)
				return
			}
		}
		if r.initializer != nil {
			if err := r.initializer.finish(); err != nil {
				callErr = errors.Join(callErr, err)
				return
			}
		}
		for _, target := range w.privateSceneTargets {
			if target.frameInitialization != nil && !target.frameInitialization.finished {
				if err := target.frameInitialization.finish(); err != nil {
					callErr = errors.Join(callErr, err)
					return
				}
			}
		}
		if w.normalCallbackAttempted && !normalRetired {
			done, err := w.retireSourceNormalEnclosing(r)
			callErr = errors.Join(callErr, err)
			if !done {
				return
			}
		}

		if r.currentHold != nil {
			r.retiringHolds = append(r.retiringHolds, r.currentHold)
			r.currentHold = nil
		}
		if err := r.drainHolds(); err != nil {
			callErr = errors.Join(callErr, err)
			return
		}
		state, err := r.native.observeSourceRenderWindow()
		terminalErr := state.normal.v2Retirement(state, w.normalCallbackAttempted)
		callErr = errors.Join(callErr, err, terminalErr)
		if state.normal.version == 2 {
			callErr = errors.Join(callErr, state.normal.operationError())
		}
		if terminalErr != nil || r.early != nil || r.earlyPending != nil ||
			!state.known || state.identity != r.identity || state.physicalScopeActive ||
			(state.normal.known && (state.normal.active || state.normal.cleanupPending)) {
			r.unboundNative = true
			callErr = errors.Join(callErr, fmt.Errorf("Window still has an unknown or foreign physical command owner: known=%t expected=%+v actual=%+v scope_active=%t normal_known=%t normal_active=%t normal_cleanup_pending=%t", state.known, r.identity, state.identity, state.physicalScopeActive, state.normal.known, state.normal.active, state.normal.cleanupPending))
			return
		}
		r.unboundNative = false
		if err := r.closeOnscreenColor(); err != nil {
			callErr = errors.Join(callErr, err)
			return
		}
		r.retired = true
	})
	return errors.Join(callErr, unwind)
}

func (w *Window) sourceRendererFrameBusy() bool {
	return w != nil && (w.sourceRendererFrameBinding != w.sourceRendererFrame || w.sourceRendererFrame.busy())
}

func (w *Window) confirmSourceRendererFrameIdle() error {
	r := w.sourceRendererFrameBinding
	if r == nil || !r.bound {
		return nil
	}
	state, err := r.native.observeSourceRenderWindow()
	terminalErr := state.checkIdleOwner(r.identity, w.normalCallbackAttempted)
	r.unboundNative = terminalErr != nil
	return errors.Join(err, terminalErr)
}

func (state sourceRenderWindowState) checkIdleOwner(expected sourceRenderIdentity, callbackOwned bool) error {
	terminalErr := state.normal.v2Retirement(state, callbackOwned)
	if terminalErr != nil || !state.known || state.identity != expected || state.physicalScopeActive ||
		state.selectedGroup != 0 || state.selectedImage != 0 || state.selectedRenderTarget != 0 ||
		(state.normal.known && (state.normal.active || state.normal.cleanupPending)) {
		return errors.Join(terminalErr, errors.New("native Window retains an unknown or selected source context"))
	}
	return nil
}

func (w *Window) retireSourceRendererGroupHold(hold *sourceRendererGroupHold) error {
	if hold == nil || hold.released {
		return nil
	}
	r := w.sourceRendererFrameBinding
	if r == nil || r.window != w {
		return errors.New("source group retirement lost its original Window frame owner")
	}
	if r.currentHold == hold || r.frame != nil && slices.Contains(r.frame.replacedGroups, hold) {
		return errors.New("source group hold already belongs to the selected or recording frame")
	}
	if !slices.Contains(r.retiringHolds, hold) {
		r.retiringHolds = append(r.retiringHolds, hold)
	}
	return r.drainHolds()
}
