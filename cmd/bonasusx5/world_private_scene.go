//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type privateSceneOperation uint8

const (
	createPrivateSceneTarget privateSceneOperation = iota
	drawPrivateSceneTarget
	destroyPrivateSceneTarget
	setPrivateSceneTargetClear
	initializePrivateSceneTargetFrame
	beginPrivateSceneTargetFrame
	finishPrivateSceneTargetFrame
	readPrivateSceneImagePool
	resumePrivateSceneNative
)

type privateSceneNativeContinuation interface{ Resume() error }

type privateSceneRequest struct {
	operation  privateSceneOperation
	target     presentation.PrivateSceneTarget
	spec       presentation.PrivateSceneTargetSpec
	draw       presentation.PrivateSceneDraw
	clear      [4]float32
	process    *nap.EffectIssuer
	scope      presentation.PrivateSceneTargetFrameScope
	consumeErr error
	resume     privateSceneNativeContinuation
}

type privateSceneReply struct {
	target       presentation.PrivateSceneTarget
	scope        presentation.PrivateSceneTargetFrameScope
	alpha        nap.CurrentAlphaAccumulatorReference
	captureKnown bool
	captureErr   error
	pool         *presentation.PrivateSceneImagePool
}

func (r *privateSceneRequest) terminal() bool {
	return r != nil && (r.operation == finishPrivateSceneTargetFrame ||
		r.operation == destroyPrivateSceneTarget || r.operation == resumePrivateSceneNative)
}

func (b *worldLink) privateSceneRequest(request privateSceneRequest) geometryReply {
	return b.sendPrivateSceneRequest(geometryRequest{operation: privateSceneGeometry, privateScene: &request}, request.terminal())
}

func (b *worldLink) sendPrivateSceneRequest(request geometryRequest, terminal bool) geometryReply {
	if b == nil {
		return geometryReply{err: errors.New("private scene transport has no application owner")}
	}
	if !terminal {
		return b.geometryRequest(request)
	}
	request.reply = make(chan geometryReply, 1)
	b.geometry <- request
	return <-request.reply
}

func (b *worldLink) CreatePrivateSceneTarget(spec presentation.PrivateSceneTargetSpec) (presentation.PrivateSceneTarget, error) {
	out := b.privateSceneRequest(privateSceneRequest{operation: createPrivateSceneTarget, spec: spec})
	return out.privateScene.target, out.err
}

func (b *worldLink) DrawPrivateSceneTarget(target presentation.PrivateSceneTarget, draw presentation.PrivateSceneDraw) error {
	return b.privateSceneRequest(privateSceneRequest{operation: drawPrivateSceneTarget, target: target, draw: draw}).err
}

func (b *worldLink) DestroyPrivateSceneTarget(target presentation.PrivateSceneTarget) error {
	return b.privateSceneRequest(privateSceneRequest{operation: destroyPrivateSceneTarget, target: target}).err
}

func (b *worldLink) SetPrivateSceneTargetClear(target presentation.PrivateSceneTarget, clear [4]float32) error {
	err := b.privateSceneRequest(privateSceneRequest{operation: setPrivateSceneTargetClear, target: target, clear: clear}).err
	return b.privateSceneNativeError(err)
}

func (b *worldLink) InitializePrivateSceneTargetFrame(target presentation.PrivateSceneTarget) error {
	err := b.privateSceneRequest(privateSceneRequest{operation: initializePrivateSceneTargetFrame, target: target}).err
	return b.privateSceneNativeError(err)
}

func (b *worldLink) PrivateSceneImagePool(process *nap.EffectIssuer) (*presentation.PrivateSceneImagePool, error) {
	out := b.privateSceneRequest(privateSceneRequest{operation: readPrivateSceneImagePool, process: process})
	return out.privateScene.pool, out.err
}

func (b *worldLink) WithPrivateSceneTargetFrame(target presentation.PrivateSceneTarget, consume func(nap.CurrentAlphaAccumulatorReference, bool) error) error {
	if consume == nil {
		return errors.New("private scene frame has no actual SDK consumer")
	}
	begin := b.privateSceneRequest(privateSceneRequest{operation: beginPrivateSceneTargetFrame, target: target})
	if begin.err != nil {

		return begin.err
	}
	if begin.privateScene.scope == nil {
		return errors.New("private scene Begin succeeded without its actual frame")
	}
	consumeErr := begin.privateScene.captureErr
	if consumeErr == nil {

		consumeErr = consume(begin.privateScene.alpha, begin.privateScene.captureKnown)
	}
	return b.privateSceneRequest(privateSceneRequest{
		operation: finishPrivateSceneTargetFrame,
		scope:     begin.privateScene.scope, consumeErr: consumeErr,
	}).err
}

func (r *privateSceneRequest) answer(backend nap.GeometryResidencyBackend) (privateSceneReply, error) {
	var out privateSceneReply
	if r == nil {
		return out, errors.New("private scene request lost its typed payload")
	}
	unsupported := &nap.UnsupportedCurrent{Operation: "renderer has no reached private scene operation receiver"}
	switch r.operation {
	case createPrivateSceneTarget:
		if receiver, ok := backend.(presentation.PrivateSceneRenderer); ok {
			var err error
			out.target, err = receiver.CreatePrivateSceneTarget(r.spec)
			return out, err
		}
	case drawPrivateSceneTarget:
		if receiver, ok := backend.(presentation.PrivateSceneRenderer); ok {
			return out, receiver.DrawPrivateSceneTarget(r.target, r.draw)
		}
	case destroyPrivateSceneTarget:
		if receiver, ok := backend.(presentation.PrivateSceneRenderer); ok {
			return out, receiver.DestroyPrivateSceneTarget(r.target)
		}
	case setPrivateSceneTargetClear:
		if receiver, ok := backend.(presentation.PrivateSceneTargetClearSetter); ok {
			return out, receiver.SetPrivateSceneTargetClear(r.target, r.clear)
		}
	case initializePrivateSceneTargetFrame:
		if receiver, ok := backend.(presentation.PrivateSceneTargetFrameInitializer); ok {
			return out, receiver.InitializePrivateSceneTargetFrame(r.target)
		}
	case beginPrivateSceneTargetFrame:
		if receiver, ok := backend.(presentation.PrivateSceneTargetFrameSplitRenderer); ok {
			var err error
			out.scope, err = receiver.BeginPrivateSceneTargetFrame(r.target)
			if err != nil {
				return out, err
			}
			if out.scope == nil {
				return out, errors.New("renderer Begin returned no physical private frame")
			}
			out.alpha, out.captureKnown, out.captureErr = out.scope.CapturePrivateSceneAlpha()
			return out, nil
		}
	case finishPrivateSceneTargetFrame:
		if receiver, ok := backend.(presentation.PrivateSceneTargetFrameSplitRenderer); ok {

			return out, receiver.FinishPrivateSceneTargetFrame(r.scope, r.consumeErr)
		}
	case readPrivateSceneImagePool:
		if receiver, ok := backend.(presentation.PrivateSceneImagePoolProvider); ok {
			var err error
			out.pool, err = receiver.PrivateSceneImagePool(r.process)
			return out, err
		}
	case resumePrivateSceneNative:
		if r.resume == nil {
			return out, errors.New("private scene native continuation was not captured")
		}
		return out, r.resume.Resume()
	default:
		return out, errors.New("unknown private scene operation")
	}
	return out, unsupported
}

func privateSceneFrameActive(backend nap.GeometryResidencyBackend) (bool, error) {
	if backend == nil {
		return true, errors.New("private scene frame observation has no actual renderer owner")
	}
	receiver, ok := backend.(presentation.PrivateSceneTargetFrameSplitRenderer)
	if !ok {
		return false, &nap.UnsupportedCurrent{Operation: "renderer has no physical PrivateScene frame observation"}
	}
	return receiver.PrivateSceneTargetFrameActive()
}

type worldDrawMode uint8

const (
	drawBlocked worldDrawMode = iota
	drawResidentOnly
	drawWorld
)

func (b *worldLink) drawModeOnWindow(backend nap.GeometryResidencyBackend, pending *pendingSceneFrame) (worldDrawMode, error) {
	if b == nil {
		return drawBlocked, errors.New("renderer draw gate has no application owner")
	}
	active, err := privateSceneFrameActive(backend)
	if err != nil || active || b.residentDrawingBlocked() {
		return drawBlocked, err
	}
	if b.rendererRetirementActive {
		if pending != nil && !pending.queuedForReplay() {
			return drawBlocked, nil
		}
		return drawResidentOnly, nil
	}
	return drawWorld, nil
}

var (
	_ presentation.PrivateSceneRenderer               = (*worldLink)(nil)
	_ presentation.PrivateSceneTargetClearSetter      = (*worldLink)(nil)
	_ presentation.PrivateSceneTargetFrameInitializer = (*worldLink)(nil)
	_ presentation.PrivateSceneTargetFrameRenderer    = (*worldLink)(nil)
	_ presentation.PrivateSceneImagePoolProvider      = (*worldLink)(nil)
)
