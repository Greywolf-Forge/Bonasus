//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/presentation"
)

var _ presentation.PrivateSceneTargetFrameInitializer = (*GeometryResidency)(nil)

type privateSceneTargetInitialization struct {
	hold      *privateImageColorInitialization
	source    *sourceRendererColorInitialization
	bodyErr   error
	unwindErr error
	finished  bool
}

func (p *GeometryResidency) InitializePrivateSceneTargetFrame(token presentation.PrivateSceneTarget) error {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return err
	}
	if held.frameInitialization != nil {
		return &privateImageError{errors.New("private target initializer body was already reached"), held.frameInitialization.resumeResult}
	}
	w := p.w
	var init *privateSceneTargetInitialization
	var callErr error

	unwind := w.withNativeCall(func() {
		r, err := w.currentSourceRendererFrame()
		if err != nil {
			callErr = err
			return
		}
		if err = w.checkSynchronousRenderer(); err != nil {
			callErr = err
			return
		}
		if err = r.admitInitializer(); err != nil {
			callErr = err
			return
		}
		hold, err := p.holdPrivateImageColor(held)
		if err != nil {
			callErr = err
			return
		}
		policy := &sourceRendererColorInitialization{window: w, renderer: r, clear: hold.clear}
		init = &privateSceneTargetInitialization{hold: hold, source: policy}
		held.frameInitialization, hold.sourceFrame, r.initializer = init, init, policy
		init.bodyErr = policy.run(func() (sourceRendererColorTarget, error) {
			group, err := p.privateImageColorTarget(held, hold)
			if err != nil {
				return sourceRendererColorTarget{}, err
			}
			if group != hold.group {
				return sourceRendererColorTarget{}, errors.New("target +44 changed after the actual frame begin")
			}
			state, err := w.privateImageGroupObserve(group.native)
			if err != nil {
				return sourceRendererColorTarget{}, err
			}
			if !state.ready || state.selected || state.window != r.identity.window ||
				state.image != group.state.image || state.target != group.state.target ||
				state.width != group.state.width || state.height != group.state.height {
				return sourceRendererColorTarget{}, errors.New("target group changed its actual backing after frame begin")
			}
			return sourceRendererColorTarget{
				reference: sourceRendererGroupReference{kind: sourceRendererPrivateImageGroup,
					window: state.window, group: group.native, renderTarget: state.target, texture: state.image},
				owner: group,
			}, nil
		})
		callErr = errors.Join(init.bodyErr, init.finish())
	})
	if init != nil && unwind != nil {
		init.unwindErr = errors.Join(init.unwindErr, unwind)
	}
	if err = errors.Join(callErr, unwind); err != nil {
		if init != nil {
			return &privateImageError{err, init.resumeResult}
		}
		return err
	}
	return nil
}

func (i *privateSceneTargetInitialization) resumeResult() error {
	if i == nil {
		return errors.New("SOURCE initializer result has no actual captured call")
	}
	cleanupErr := i.finish()
	if err := errors.Join(i.bodyErr, i.unwindErr, cleanupErr); err != nil {
		return &privateImageError{err, i.resumeResult}
	}
	return nil
}

func (i *privateSceneTargetInitialization) finish() error {
	if i == nil || i.hold == nil || i.source == nil {
		return errors.New("SOURCE initializer cleanup has no actual target hold")
	}
	if i.finished {
		return nil
	}
	p := i.hold.group.pool
	if err := p.check(); err != nil {
		return &privateImageError{err, i.finish}
	}
	var callErr error
	unwind := p.w.withNativeCall(func() {
		if callErr = i.source.finish(); callErr != nil {
			return
		}
		if callErr = i.hold.releaseSourceFrameHold(); callErr != nil {
			return
		}
		i.finished = true
	})
	if unwind != nil {
		i.unwindErr = errors.Join(i.unwindErr, unwind)
	}
	if err := errors.Join(callErr, unwind); err != nil {
		return &privateImageError{err, i.finish}
	}
	return nil
}
