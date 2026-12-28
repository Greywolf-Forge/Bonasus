//go:build libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"reflect"
	"sync/atomic"

	"bonasusx5/internal/platform"
)

type privateSceneImageCallOwner struct {
	threadID int
	binding  atomic.Pointer[privateSceneImageBinding]
	closed   atomic.Bool
}

type privateSceneImageBinding struct {
	transport PrivateSceneImageTransport
}

func (o *privateSceneImageCallOwner) bind(transport PrivateSceneImageTransport) (func(), error) {
	if o.closed.Load() {
		return nil, ErrClosed
	}
	if transport == nil {
		return nil, errors.New("private image call requires the current Host transport")
	}
	value := reflect.ValueOf(transport)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return nil, errors.New("private image call has a nil Host transport")
		}
	}
	binding := &privateSceneImageBinding{transport: transport}
	o.binding.Store(binding)
	return func() {

		o.binding.CompareAndSwap(binding, nil)
	}, nil
}

func (o *privateSceneImageCallOwner) route(threadID int, call PrivateSceneImageCall,
	direct func() (PrivateSceneImageReply, error)) (PrivateSceneImageReply, error) {
	if o.closed.Load() {
		return PrivateSceneImageReply{}, ErrClosed
	}
	if o.threadID == 0 {
		return PrivateSceneImageReply{}, errors.New("private image call has no presentation owner thread")
	}
	if threadID == o.threadID {
		return direct()
	}
	binding := o.binding.Load()
	if binding == nil {
		return PrivateSceneImageReply{}, errors.New("private image call has no current Host transport")
	}

	return binding.transport.PrivateSceneImageCall(call)
}

func (o *privateSceneImageCallOwner) close() {
	o.closed.Store(true)
	o.binding.Store(nil)
}

func (p *GeometryResidency) BindPrivateSceneImageTransport(transport PrivateSceneImageTransport) (func(), error) {
	if p == nil || p.privateSceneImageCalls.threadID != platform.ThreadID() {
		return nil, errors.New("private image transport binding is off its presentation owner thread")
	}
	if err := p.check(); err != nil {
		return nil, err
	}
	return p.privateSceneImageCalls.bind(transport)
}

func (p *GeometryResidency) dispatchPrivateSceneImage(call PrivateSceneImageCall) (PrivateSceneImageReply, error) {
	if p == nil || call.pool != p {
		return PrivateSceneImageReply{}, errors.New("private image call has no matching actual pool")
	}
	return p.privateSceneImageCalls.route(platform.ThreadID(), call, func() (PrivateSceneImageReply, error) {
		return p.w.ApplyPrivateSceneImageCall(call)
	})
}

func (w *Window) ApplyPrivateSceneImageCall(call PrivateSceneImageCall) (PrivateSceneImageReply, error) {
	var reply PrivateSceneImageReply
	p := call.pool
	if w == nil || p == nil || p.w != w {
		return reply, errors.New("private image call belongs to another Window")
	}
	tid := platform.ThreadID()
	if w.tid != tid || p.privateSceneImageCalls.threadID != tid {
		return reply, errors.New("private image call is off its actual presentation owner thread")
	}
	if err := call.checkOperands(); err != nil {
		return reply, err
	}
	if p.privateSceneImageCalls.closed.Load() {
		return reply, ErrClosed
	}
	if err := p.check(); err != nil {
		return reply, err
	}
	var err error
	switch call.kind {
	case privateImageCreateTexture:
		reply.Texture, err = p.createCurrentRenderedTextureOnOwner(call.process, call.width, call.height, call.preferences)
	case privateImageCreateGroup:
		reply.Group, err = p.createPrivateSceneRenderTargetGroupOnOwner(call.buffer, call.defaultDepth, call.sameDepth)
	case privateImageRetainGroup, privateImageReleaseGroup:
		if call.kind == privateImageRetainGroup {
			err = call.group.retainCurrentRenderTargetGroupOnOwner()
		} else {
			err = call.group.releaseCurrentRenderTargetGroupOnOwner()
		}
	case privateImageDeletePayload, privateImageBorrowShader:
		if call.kind == privateImageDeletePayload {
			err = call.payload.deleteCurrentRenderedTextureDataOnOwner()
		} else {
			reply.Shader, err = call.payload.borrowCurrentShaderTextureObjectOnOwner()
		}
	case privateImageRetainBuffer, privateImageReleaseBuffer:
		if call.kind == privateImageRetainBuffer {
			err = call.bufferData.retainCurrentBufferDataOnOwner()
		} else {
			err = call.bufferData.releaseCurrentBufferDataOnOwner()
		}
	case privateImageResume:
		err = call.continuation.resumeOnOwner()
	default:
		return reply, errors.New("private image call has no reached operation")
	}
	return reply, p.privateSceneImageResultError(err)
}

func (c PrivateSceneImageCall) checkOperands() error {
	switch c.kind {
	case privateImageCreateTexture, privateImageCreateGroup:
		return nil
	case privateImageRetainGroup, privateImageReleaseGroup:
		if c.group != nil && c.group.pool == c.pool {
			return nil
		}
		return errors.New("private image call has a foreign actual group")
	case privateImageDeletePayload, privateImageBorrowShader:
		if c.payload != nil && c.payload.image != nil && c.payload.image.pool == c.pool {
			return nil
		}
		return errors.New("private image call has a foreign actual payload")
	case privateImageRetainBuffer, privateImageReleaseBuffer:
		if c.bufferData != nil && c.bufferData.pool == c.pool {
			return nil
		}
		return errors.New("private image call has foreign actual buffer data")
	case privateImageResume:
		if c.continuation != nil && c.continuation.pool == c.pool && c.continuation.reached != nil {
			return nil
		}
		return errors.New("private image continuation belongs to another actual pool")
	default:
		return errors.New("private image call has no reached operation")
	}
}

type privateSceneImageTransportError struct {
	cause        error
	continuation *privateSceneImageContinuation
}

func (e *privateSceneImageTransportError) Error() string { return e.cause.Error() }
func (e *privateSceneImageTransportError) Unwrap() error { return e.cause }

func (e *privateSceneImageTransportError) Resume() error {
	if e == nil || e.continuation == nil || e.continuation.pool == nil {
		return errors.New("private image error has no reached continuation")
	}
	c := e.continuation
	_, err := c.pool.dispatchPrivateSceneImage(PrivateSceneImageCall{
		pool: c.pool, kind: privateImageResume, continuation: c,
	})
	return err
}

func (p *GeometryResidency) privateSceneImageResultError(err error) error {
	if err == nil {
		return nil
	}
	if prior, ok := err.(*privateSceneImageTransportError); ok &&
		prior.continuation != nil && prior.continuation.pool == p {
		return err
	}
	next, ok := err.(interface{ Resume() error })
	if !ok {
		return err
	}
	return &privateSceneImageTransportError{cause: err, continuation: &privateSceneImageContinuation{
		pool: p, reached: next,
	}}
}

func (c *privateSceneImageContinuation) resumeOnOwner() error {
	if c.reached == nil || c.consumed {
		return errors.New("private image continuation is absent or was already reached")
	}

	c.consumed = true
	return c.reached.Resume()
}
