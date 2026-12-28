//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type privateSceneAlphaState struct {
	installed           nap.CurrentAlphaAccumulatorSlot
	initialized, closed bool
	frame               *privateSceneAlphaFrame
}

type privateSceneAlphaFrame struct {
	target                               *privateSceneTarget
	captured                             nap.CurrentAlphaAccumulatorReference
	installed, captureKnown, drawEntered bool
	stopped                              error
}

func (w *Window) initializePrivateSceneAlpha() error {
	if w == nil || w.privateSceneAlpha.initialized {
		return errors.New("PrivateScene renderer accumulator constructor is unavailable or repeated")
	}
	w.privateSceneAlpha.initialized = true
	return nil
}

func (s *privateSceneAlphaState) start(held *privateSceneTarget) (*privateSceneAlphaFrame, error) {
	if s == nil || !s.initialized || s.closed || held == nil || held.spec.Alpha == nil {
		return nil, errors.New("PrivateScene renderer accumulator owner is unavailable")
	}
	if s.frame != nil {
		if s.frame.stopped != nil {
			return nil, s.frame.stopped
		}
		return nil, errors.New("PrivateScene renderer accumulator already has an active frame")
	}
	f := &privateSceneAlphaFrame{target: held}
	s.frame = f
	return f, nil
}

func (s *privateSceneAlphaState) install(f *privateSceneAlphaFrame) error {
	if s.frame != f || f == nil || f.installed || f.stopped != nil {
		return errors.New("PrivateScene accumulator install lost its reached frame")
	}
	alpha := f.target.spec.Alpha
	if err := alpha.SaveInstalled(s.installed.Borrow()); err != nil {
		return err
	}
	value, err := alpha.Accumulator()
	if err != nil {
		return err
	}
	if err := s.installed.Set(value); err != nil {
		return err
	}
	f.installed = true
	return nil
}

func (s *privateSceneAlphaState) capture(f *privateSceneAlphaFrame) error {
	if f == nil || s.frame != f || !f.installed || f.captureKnown || f.stopped != nil {
		return errors.New("PrivateScene accumulator capture lost its reached frame")
	}

	f.captured, f.captureKnown = s.installed.Borrow(), true
	return nil
}

func (s *privateSceneAlphaState) stop(f *privateSceneAlphaFrame, cause error) error {
	if f != nil && s.frame == f && f.stopped == nil {
		f.stopped = cause
	}
	return cause
}

func (s *privateSceneAlphaState) restore(f *privateSceneAlphaFrame) error {
	if f == nil || s.frame != f || !f.captureKnown {
		return errors.New("PrivateScene accumulator restore lost its reached frame")
	}
	if f.stopped != nil {
		return f.stopped
	}
	saved, err := f.target.spec.Alpha.Saved()
	if err != nil {
		return err
	}
	if err := s.installed.Set(saved); err != nil {
		return err
	}
	s.frame = nil
	return nil
}

func (w *Window) closePrivateSceneAlpha() error {
	if w == nil {
		return errors.New("PrivateScene renderer accumulator terminal has no Window")
	}
	s := &w.privateSceneAlpha
	if !s.initialized || s.closed {
		return nil
	}
	if err := s.installed.Release(); err != nil {
		return err
	}
	s.closed, s.frame = true, nil
	return nil
}

var _ presentation.PrivateSceneTargetFrameRenderer = (*GeometryResidency)(nil)
var _ presentation.PrivateSceneTargetFrameSplitRenderer = (*GeometryResidency)(nil)
var _ presentation.PrivateSceneTargetFrameScope = (*privateSceneAlphaFrame)(nil)

func (p *GeometryResidency) BeginPrivateSceneTargetFrame(token presentation.PrivateSceneTarget) (presentation.PrivateSceneTargetFrameScope, error) {
	held, err := p.privateSceneTarget(token)
	if err != nil {
		return nil, err
	}
	state := &p.w.privateSceneAlpha
	frame, err := state.start(held)
	if err != nil {
		return nil, err
	}
	if err := p.beginPrivateSceneTargetFrame(held); err != nil {
		return frame, state.stop(frame, err)
	}
	if err := state.install(frame); err != nil {
		return frame, state.stop(frame, err)
	}
	if err := p.selectPrivateSceneTargetFrame(held); err != nil {
		return frame, state.stop(frame, err)
	}
	if err := state.capture(frame); err != nil {
		return frame, state.stop(frame, err)
	}
	return frame, nil
}

func (p *GeometryResidency) checkPrivateSceneFrameTarget(frame *privateSceneAlphaFrame) error {
	if err := p.check(); err != nil {
		return err
	}
	if frame == nil || frame.target == nil || frame.target.pool != p || p.w.privateSceneAlpha.frame != frame {
		return errors.New("PrivateScene scope lost its actual pool, target or frame")
	}
	held, err := p.privateSceneTarget(frame.target.token)
	if err != nil {
		return errors.Join(frame.stopped, err)
	}
	if held != frame.target || !held.ready || held.terminalPhase != 0 || held.terminalPending != nil {
		return errors.Join(frame.stopped, errors.New("PrivateScene scope target is retiring or unavailable"))
	}
	return nil
}

func (f *privateSceneAlphaFrame) CapturePrivateSceneAlpha() (nap.CurrentAlphaAccumulatorReference, bool, error) {
	if f == nil || f.target == nil || f.target.pool == nil {
		return nap.CurrentAlphaAccumulatorReference{}, false, errors.New("PrivateScene capture has no actual frame owner")
	}
	p := f.target.pool
	if err := p.checkPrivateSceneFrameTarget(f); err != nil {
		return nap.CurrentAlphaAccumulatorReference{}, false, err
	}
	if f.stopped != nil {
		return nap.CurrentAlphaAccumulatorReference{}, false, f.stopped
	}
	if !f.captureKnown {
		return nap.CurrentAlphaAccumulatorReference{}, false, errors.New("PrivateScene frame has not reached its actual Alpha capture")
	}
	return f.captured, true, nil
}

func (p *GeometryResidency) FinishPrivateSceneTargetFrame(scope presentation.PrivateSceneTargetFrameScope, consumeErr error) error {
	frame, ok := scope.(*privateSceneAlphaFrame)
	if !ok {
		return errors.Join(consumeErr, errors.New("PrivateScene finish has no actual renderer frame"))
	}
	if err := p.checkPrivateSceneFrameTarget(frame); err != nil {
		return errors.Join(consumeErr, err)
	}
	state := &p.w.privateSceneAlpha
	if frame.stopped != nil {
		return frame.stopped
	}
	if consumeErr != nil {
		return state.stop(frame, consumeErr)
	}
	if !frame.captureKnown || !frame.drawEntered {
		return state.stop(frame, errors.New("PrivateScene frame finish requires its reached captured DRAW"))
	}
	if err := p.endPrivateSceneTargetFrame(frame.target); err != nil {
		return state.stop(frame, err)
	}
	if err := state.restore(frame); err != nil {
		return state.stop(frame, err)
	}
	return nil
}

func (p *GeometryResidency) PrivateSceneTargetFrameActive() (bool, error) {
	if err := p.check(); err != nil {
		return false, err
	}
	return p.w.privateSceneAlpha.frame != nil, nil
}

func (p *GeometryResidency) WithPrivateSceneTargetFrame(token presentation.PrivateSceneTarget,
	consume func(nap.CurrentAlphaAccumulatorReference, bool) error) error {
	if consume == nil {
		return errors.New("PrivateScene target frame has no synchronous consumer")
	}
	scope, err := p.BeginPrivateSceneTargetFrame(token)
	if err != nil {
		return err
	}
	captured, known, err := scope.CapturePrivateSceneAlpha()
	if err != nil {
		return p.FinishPrivateSceneTargetFrame(scope, err)
	}
	return p.FinishPrivateSceneTargetFrame(scope, consume(captured, known))
}

func (p *GeometryResidency) consumePrivateSceneAlpha(held *privateSceneTarget,
	draw presentation.PrivateSceneDraw,
	render func(nap.CurrentDrawObject, nap.CurrentCullProjection) error) error {
	if p == nil || p.w == nil || held == nil || held.pool != p || render == nil {
		return errors.New("PrivateScene Alpha has no actual geometry receiver")
	}
	frame := p.w.privateSceneAlpha.frame
	if frame == nil || frame.target != held || !frame.captureKnown || frame.drawEntered {
		return errors.New("PrivateScene Alpha lost its captured target frame")
	}
	if frame.stopped != nil {
		return frame.stopped
	}
	pass, captured, err := draw.AlphaInput()
	if err != nil {
		return err
	}
	if captured != frame.captured {
		return errors.New("PrivateScene Alpha capture differs from the pre-cull renderer slot")
	}
	frame.drawEntered = true
	if captured.IsNull() {
		tree, root, projection, _, _, _, err := draw.Observe()
		if err != nil {
			return err
		}
		return currentCullRows(tree, root, -1, projection, render)
	}
	geometry := func(g nap.CurrentAccumulatorGeometry) error {
		item, span, err := g.DrawObject()
		if err != nil {
			return err
		}
		return render(item, span)
	}
	registered, err := nap.PresentCurrentAccumulatorRenderer(geometry)
	if err != nil {
		return err
	}
	if err := captured.Register(pass, registered); err != nil {
		return err
	}
	finished, err := nap.PresentCurrentAccumulatorRenderer(geometry)
	if err != nil {
		return err
	}
	return captured.Finish(finished)
}
