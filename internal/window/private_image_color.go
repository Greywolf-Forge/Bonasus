//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"slices"
)

type privateImageColorPrefix struct {
	beginCalled, bindingKnown, bindingAcquired bool
	clearKnown, clearCalled, clearResult       bool
}

type privateImageColorInitialization struct {
	target                  *privateSceneTarget
	group                   *privateSceneRenderTargetGroup
	clear                   sourceRendererClearSnapshot
	prefix                  privateImageColorPrefix
	endCalled, endCompleted bool
	released                bool
	releasePending          error
	sourceFrame             *privateSceneTargetInitialization
}

func (p *GeometryResidency) privateImageColorTarget(held *privateSceneTarget, owner *privateImageColorInitialization) (*privateSceneRenderTargetGroup, error) {
	if err := p.check(); err != nil {
		return nil, err
	}
	w := p.w
	if held == nil || held.pool != p || !held.ready || held.port == nil || held.drawing ||
		!slices.Contains(w.privateSceneTargets, held) || held.colorInit != owner {
		return nil, errors.New("color-only initialization requires its actual live idle target")
	}
	g := held.imageGroup
	if g == nil || g.pool != p || !g.ready || g.retiring || g.references == 0 || g.native == 0 || g.selected ||
		g.image == nil || g.image.pool != p || !g.image.ShaderTextureObjectReady() {
		return nil, errors.New("color-only initialization requires its actual retained group and image")
	}
	if held.spec.Images == nil {
		return nil, errors.New("color-only target lost its actual SOURCE image/group slots")
	}
	group, err := held.spec.Images.Group()
	if err != nil {
		return nil, err
	}
	texture, err := held.spec.Images.Texture()
	if err != nil {
		return nil, err
	}
	rendered, err := texture.RenderedTexture()
	if err != nil {
		return nil, err
	}
	data, err := rendered.RendererData()
	if err != nil {
		return nil, err
	}
	payload, ok := data.(*renderedImagePayload)
	if group != g || rendered != g.image.texture || !ok || payload == nil || payload.phase != 0 || payload.image != g.image {
		return nil, errors.New("color-only target SOURCE slots no longer name its actual group/image payload")
	}
	if w.privateSceneAlpha.frame != nil || w.privateSceneScope != nil {
		return nil, errors.New("color-only initialization overlaps an entered source DRAW")
	}
	return g, nil
}

func (p *GeometryResidency) holdPrivateImageColor(held *privateSceneTarget) (*privateImageColorInitialization, error) {
	g, err := p.privateImageColorTarget(held, nil)
	if err != nil {
		return nil, err
	}
	clear, err := p.w.sourceRendererClear.snapshot()
	if err != nil {
		return nil, err
	}
	if err = g.RetainCurrentRenderTargetGroup(); err != nil {
		return nil, err
	}
	init := &privateImageColorInitialization{target: held, group: g, clear: clear}
	held.colorInit = init
	return init, nil
}

func (p *GeometryResidency) beginPrivateImageColor(held *privateSceneTarget) (*privateImageColorInitialization, error) {
	init, err := p.holdPrivateImageColor(held)
	if err != nil {
		return nil, err
	}
	w, g, clear := p.w, init.group, init.clear
	var callErr error
	unwind := w.withNativeCall(func() {
		if callErr = w.checkSynchronousRenderer(); callErr != nil {
			return
		}
		init.prefix, callErr = w.privateImageGroupBeginColor(held, clear.packedARGB)
		if init.prefix.bindingKnown && init.prefix.bindingAcquired {
			g.selected = true
		}
	})
	return init, errors.Join(callErr, unwind)
}

func (init *privateImageColorInitialization) finish() error {
	if init != nil && init.sourceFrame != nil {
		return init.sourceFrame.finish()
	}
	if init == nil || init.target == nil || init.group == nil || init.group.pool == nil {
		return errors.New("color-only cleanup has no actual retained prefix")
	}
	if init.released {
		return nil
	}
	p, held, g := init.group.pool, init.target, init.group
	if err := p.check(); err != nil {
		return &privateImageError{err, init.finish}
	}
	if held.pool != p || held.colorInit != init || held.imageGroup != g ||
		!slices.Contains(p.w.privateSceneTargets, held) {
		return errors.New("color-only cleanup lost its exact target/group hold")
	}
	var callErr error
	unwind := p.w.withNativeCall(func() {

		if init.prefix.beginCalled && !init.prefix.bindingKnown {
			state, err := p.w.privateImageGroupObserve(g.native)
			if err != nil {
				callErr = err
				return
			}
			if state.image != g.state.image || state.target != g.state.target || state.window != g.state.window ||
				(state.selected && state.normalMode != 1) {
				callErr = errors.New("color-only cleanup observed another native group binding")
				return
			}
			init.prefix.bindingKnown, init.prefix.bindingAcquired = true, state.selected
			g.selected = state.selected

		}
		if init.prefix.bindingAcquired && !init.endCompleted {
			init.endCalled = true
			accepted, err := p.w.privateImageGroupScope(g.native, false, [4]float32{})
			if accepted {
				init.endCompleted, g.selected = true, false
			}
			if err != nil {
				callErr = err
				return
			}
			if !accepted {
				callErr = errors.New("provider refused matching color-only group end")
				return
			}
		}
		if err := resumePrivateImageCall(&init.releasePending, g.ReleaseCurrentRenderTargetGroup); err != nil {
			callErr = err
			return
		}
		init.released, held.colorInit = true, nil
	})
	if err := errors.Join(callErr, unwind); err != nil {
		return &privateImageError{err, init.finish}
	}
	return nil
}

func (init *privateImageColorInitialization) releaseSourceFrameHold() error {
	if init.released {
		return nil
	}
	p, held, g := init.group.pool, init.target, init.group
	if err := p.check(); err != nil {
		return err
	}
	if held.pool != p || held.colorInit != init || held.imageGroup != g ||
		!slices.Contains(p.w.privateSceneTargets, held) {
		return errors.New("SOURCE initializer lost its exact final target hold")
	}
	if err := resumePrivateImageCall(&init.releasePending, g.ReleaseCurrentRenderTargetGroup); err != nil {
		return err
	}
	init.released, held.colorInit = true, nil
	return nil
}
