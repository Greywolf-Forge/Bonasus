//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import "errors"

type sourceSceneCompletion struct {
	observed         bool
	backendCompleted uint64
	epoch            uint32
}

func (w *Window) initializeSourceSceneCompletion() {
	w.sourceSceneCompletion = sourceSceneCompletion{observed: true}
}

func (w *Window) observeSourceSceneCompletion(progress DrawProgress) error {
	state := &w.sourceSceneCompletion
	if !state.observed {
		return errors.New("renderer scene completion has no reached constructor")
	}

	state.epoch += uint32(progress.Completed - state.backendCompleted)
	state.backendCompleted = progress.Completed
	return nil
}

type privateSceneDrawScope struct {
	target   *privateSceneTarget
	progress DrawProgress
	ownScene bool
	ended    bool
}

func (p *GeometryResidency) beginPrivateSceneDraw(held *privateSceneTarget) (*privateSceneDrawScope, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	w := p.w
	if w.drawFailure != nil {
		return nil, w.drawFailure
	}
	if held == nil || held.pool != p || !held.ready || held.drawing || w.privateSceneScope != nil {
		return nil, errors.New("PrivateScene DRAW requires its sole live target scope")
	}
	if err := w.checkSynchronousRenderer(); err != nil {
		return nil, err
	}
	progress, err := w.DrawProgress()
	if err != nil {
		return nil, err
	}
	own := !w.drawRunning
	if own {
		if progress.Begun != progress.Completed || w.nativeIterating || w.nativeDraining {
			return nil, errors.New("PrivateScene own DRAW overlaps an unfinished native iteration")
		}
	} else if progress != w.drawFrame || progress.Begun != progress.Completed+1 {
		return nil, errors.New("PrivateScene outer DRAW lost its actual renderer scope")
	}
	if err := w.observeSourceSceneCompletion(progress); err != nil {
		return nil, err
	}
	scope := &privateSceneDrawScope{target: held, progress: progress, ownScene: own}
	held.drawing = true
	w.privateSceneScope = scope
	return scope, nil
}

func (p *GeometryResidency) checkPrivateSceneDrawScope(scope *privateSceneDrawScope) error {
	w := p.w
	if scope == nil || w.privateSceneScope != scope || scope.target == nil ||
		scope.target.pool != p || !scope.target.drawing || !scope.target.ready || scope.ended {
		return errors.New("Skin palette lost its actual private target scope")
	}
	if err := w.checkSynchronousRenderer(); err != nil {
		return err
	}
	progress, err := w.DrawProgress()
	if err != nil {
		return err
	}
	if progress != scope.progress {
		return errors.New("private palette borrow crossed a native renderer completion")
	}
	if scope.ownScene {
		if w.drawRunning || progress.Begun != progress.Completed {
			return errors.New("private palette own scene changed its renderer owner")
		}
	} else if !w.drawRunning || progress != w.drawFrame || progress.Begun != progress.Completed+1 {
		return errors.New("private palette lost its active outer scene")
	}
	return w.observeSourceSceneCompletion(progress)
}

func (w *Window) completePrivateSceneDraw(scope *privateSceneDrawScope, before, after privateSceneNativeFrame) bool {
	if scope == nil || w.privateSceneScope != scope || scope.ended ||
		after.Epoch == before.Epoch || after.Status != privateSceneRawFrameSubmitted ||
		after.Reason != privateSceneRawReasonNone ||
		!after.RawSceneClearSubmitted || !after.ScenePathCompleted {
		return false
	}
	if scope.ownScene {
		w.sourceSceneCompletion.epoch++
	}
	scope.ended = true
	return true
}
