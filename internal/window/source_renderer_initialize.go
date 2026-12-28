//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/presentation"
)

type sourceRendererConstructorTrace struct {
	beforeNormal, beforeOffscreen                                                  uint32
	frameBeginAttempted, groupBeginAttempted, groupEndAttempted, frameEndAttempted bool
	frameBegin, groupBegin, groupEnd, frameEnd                                     sourceNativeOutcome
}

type sourceRendererColorTarget struct {
	reference sourceRendererGroupReference
	owner     presentation.PrivateSceneRenderTargetGroup

	normal7Color *uint32
}

type sourceRendererColorInitialization struct {
	window                                           *Window
	renderer                                         *sourceRendererFrameOwner
	clear                                            sourceRendererClearSnapshot
	target                                           sourceRendererColorTarget
	prospective                                      *sourceRendererGroupHold
	prefix                                           sourceRenderColorResult
	end                                              sourceRenderGroupEndResult
	trace                                            sourceRendererConstructorTrace
	bodyStarted, bodyFinished, finished              bool
	bindingReleased, currentAssigned, currentUnknown bool
	originalError                                    error
}

func (i *sourceRendererColorInitialization) owner() (*sourceRendererFrameOwner, error) {
	r, err := i.window.currentSourceRendererFrame()
	if err != nil || r != i.renderer {
		return nil, errors.Join(err, errors.New("initializer cannot continue on a replacement renderer"))
	}
	return r, nil
}

func (i *sourceRendererColorInitialization) markSelected(selected bool) {
	if group, ok := i.target.owner.(*privateSceneRenderTargetGroup); ok {
		group.selected = selected
	}
}

func (i *sourceRendererColorInitialization) acceptBinding() error {
	r := i.renderer
	if i.currentAssigned {
		return nil
	}
	if i.prospective == nil {
		return errors.New("acquired color binding lost its pre-call current-group hold")
	}
	r.selectCurrent(i.target.reference, i.prospective)
	i.prospective, i.currentAssigned, i.currentUnknown = nil, true, false
	r.groupActive, r.groupKnown = true, true
	i.markSelected(true)
	return nil
}

func (i *sourceRendererColorInitialization) beginGroup() (sourceNativeOutcome, error) {
	result := sourceNativeOutcome{known: true}
	r, err := i.owner()
	if err != nil {
		return result, err
	}
	if !r.entered() || r.frame == nil || r.frame.token <= 0 ||
		!r.frame.last.beginCompleted || !r.frame.last.active || r.groupActive {
		return result, sourceRendererRefusal("mode1 group begin")
	}
	ref := i.target.reference
	if ref.kind != sourceRendererPrivateImageGroup || ref.window != r.identity.window ||
		ref.group == 0 || ref.texture == 0 || ref.renderTarget == 0 {
		return result, errors.New("mode1 group has no exact retained native identity")
	}
	i.prospective, err = retainSourceRendererGroup(i.target.owner)
	if err != nil {
		return result, err
	}

	i.clear, err = i.window.sourceRendererClear.snapshot()
	if err != nil {
		return result, err
	}
	result.called, result.known = true, false
	v, callErr := r.native.beginSourceRenderColor(r.frame.token, ref.group, ref.texture, i.clear.packedARGB)
	i.prefix = v

	bindingOwned := v.token == r.frame.token && v.nonce == r.frame.nonce && v.scopeMatches
	if !bindingOwned {
		i.prefix.bindingKnown = false
	}
	if i.prefix.bindingKnown {
		result.known, result.completed = true, v.bindingAcquired
		r.groupKnown = true
		if v.bindingAcquired {
			callErr = errors.Join(callErr, i.acceptBinding())
		} else {
			i.bindingReleased = true
		}
	} else if v.beginCalled {
		r.groupKnown, i.currentUnknown = false, true
	}
	if !bindingOwned {
		callErr = errors.Join(callErr, errors.New("mode1 result lacks its exact owned native scope"))
	}
	if !v.known {
		callErr = errors.Join(callErr, errors.New("mode1 response remains incomplete beyond its binding prefix"))
	}
	if !v.clearKnown || !v.clearCalled || !v.clearResult || !v.commandFinished || !v.completed {
		callErr = errors.Join(callErr, sourceRendererRefusal("physical color clear"))
	}
	if !result.completed {
		callErr = errors.Join(callErr, sourceRendererRefusal("mode1 group begin"))
	}
	return result, callErr
}

func (i *sourceRendererColorInitialization) observeBinding() error {
	r, err := i.owner()
	if err != nil {
		return err
	}
	if err = r.resolveScope(); err != nil {
		return err
	}
	if r.frame == nil {
		return errors.New("group observation lost its owning native frame")
	}
	v, ref := r.frame.last, i.target.reference
	if v.closed && v.endCompleted {
		i.bindingReleased = true
		r.groupActive, r.groupKnown = false, true
		i.markSelected(false)
		return nil
	}
	if !v.active || !v.contextMatches || v.commandPermitActive {
		return errors.New("group recovery has no live matching command context")
	}
	switch {
	case v.selectedGroup == ref.group && v.selectedImage == ref.texture && v.selectedRenderTarget == ref.renderTarget:
		i.prefix.bindingKnown, i.prefix.bindingAcquired = true, true
		return i.acceptBinding()
	case v.selectedGroup == 0 && v.selectedImage == 0 && v.selectedRenderTarget == 0:
		i.bindingReleased = true
		r.groupActive, r.groupKnown = false, true
		i.markSelected(false)

		return nil
	default:
		return errors.New("group recovery found another physical selection")
	}
}

func (i *sourceRendererColorInitialization) endGroup() (sourceNativeOutcome, error) {
	result := sourceNativeOutcome{known: true}
	r, err := i.owner()
	if err != nil {
		return result, err
	}
	if i.bindingReleased {
		return sourceNativeOutcome{known: true, completed: i.end.known && i.end.endCompleted}, nil
	}
	if i.prefix.beginCalled && (!i.prefix.bindingKnown || (i.end.called && !i.end.known)) {
		if err = i.observeBinding(); err != nil {
			return result, err
		}
		if i.bindingReleased {
			return result, nil
		}
	}
	if !i.prefix.bindingAcquired || r.frame == nil || !r.entered() {
		return result, sourceRendererRefusal("matching group end")
	}
	result.called, result.known = true, false
	v, callErr := r.native.endSourceRenderGroup(r.frame.token, i.target.reference.group)
	i.end = v
	if !v.known || v.token != r.frame.token || v.nonce != r.frame.nonce || !v.scopeMatches ||
		(v.endCompleted && !v.endCalled) || (v.completed && !v.endCompleted) {
		i.end.known = false
		return result, errors.Join(callErr, errors.New("group end returned an unknown, foreign or inconsistent prefix"))
	}
	result.known, result.completed = true, v.endCompleted
	if v.endCompleted {
		i.bindingReleased = true
		r.groupActive, r.groupKnown = false, true
		i.markSelected(false)
	} else {
		callErr = errors.Join(callErr, sourceRendererRefusal("matching group end"))
	}
	return result, callErr
}

func (i *sourceRendererColorInitialization) run(resolve func() (sourceRendererColorTarget, error)) error {
	if i.bodyStarted || i.renderer.initializer != i {
		return errors.New("SOURCE initializer body cannot be replayed")
	}
	i.bodyStarted = true
	r := i.renderer
	i.trace.beforeNormal, i.trace.beforeOffscreen = r.normalState, r.offscreenState
	var result error
	if r.offscreenState == 0 && r.normalState == sourceRendererOutside {
		i.trace.frameBeginAttempted = true
		var err error
		i.trace.frameBegin, err = r.begin(true)
		result = errors.Join(result, err)
	}

	i.trace.groupBeginAttempted = true
	if _, err := i.owner(); err != nil {
		result = errors.Join(result, err)
	} else if target, err := resolve(); err != nil {
		result = errors.Join(result, err)
	} else {
		i.target = target
		i.trace.groupBegin, err = i.beginGroup()
		result = errors.Join(result, err)
	}

	i.trace.groupEndAttempted = true
	var err error
	i.trace.groupEnd, err = i.endGroup()
	result = errors.Join(result, err)
	if r, ownerErr := i.owner(); ownerErr != nil {
		result = errors.Join(result, ownerErr)
	} else if r.offscreenState == 1 && r.normalState == sourceRendererOutside {

		i.trace.frameEndAttempted = true
		i.trace.frameEnd, err = r.end(true)
		result = errors.Join(result, err)
	}
	i.bodyFinished, i.originalError = true, result
	return result
}

func (i *sourceRendererColorInitialization) finish() error {
	if i.finished {
		return nil
	}
	r, err := i.owner()
	if err != nil {
		return err
	}
	if !i.bodyFinished {
		return errors.New("initializer cleanup entered before its source body returned")
	}
	if r.frame != nil {
		if err = r.resolveScope(); err != nil {
			return err
		}
	}
	if i.prefix.beginCalled && !i.bindingReleased {
		if _, err = i.endGroup(); err != nil {
			return err
		}
	}
	if !i.prefix.beginCalled {
		i.bindingReleased = true
	}
	if r.frame != nil && r.frame.last.closed && r.frame.last.endCompleted && r.frame.endStored {
		r.frame = nil
	}
	if r.frame != nil {
		switch {
		case r.offscreenState == 1 && r.normalState == sourceRendererOutside:
			if _, err = r.end(true); err != nil {
				return err
			}
		case !r.frame.last.beginCompleted:
			if err = r.finishUnenteredScope(); err != nil {
				return err
			}
		case r.normalState == sourceRendererInside && r.offscreenState == 0:
			if !i.bindingReleased || i.currentUnknown {
				return errors.New("outer frame retains an unresolved current-group prefix")
			}
		default:
			return errors.New("native frame cannot be released through this SOURCE state")
		}
	}
	if i.currentUnknown && r.frame != nil {
		return errors.New("unknown current selection still needs its actual outer frame end")
	}
	if err = i.prospective.release(); err != nil {
		return err
	}
	if err = r.drainHolds(); err != nil {
		return err
	}
	i.finished = true
	if r.initializer == i {
		r.initializer = nil
	}
	return nil
}
