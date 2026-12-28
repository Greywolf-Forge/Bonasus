// SPDX-License-Identifier: MIT
package window

import (
	"errors"
	"reflect"
	"sync/atomic"

	"bonasusx5/internal/nap"
)

type sourceTextureReleaseOwner struct {
	threadID int
	binding  atomic.Pointer[sourceTextureReleaseBinding]
	closed   atomic.Bool
}

type sourceTextureReleaseBinding struct {
	transport   nap.CurrentSourceTextureReleaseTransport
	diagnostics bool
}

func (o *sourceTextureReleaseOwner) bind(transport nap.CurrentSourceTextureReleaseTransport) (func(), error) {
	if o.closed.Load() {
		return nil, ErrClosed
	}
	if transport == nil || (reflect.ValueOf(transport).Kind() == reflect.Pointer && reflect.ValueOf(transport).IsNil()) {
		return nil, errors.New("source texture release requires the current renderer transport")
	}
	binding := &sourceTextureReleaseBinding{transport: transport}
	if d, ok := transport.(interface{ SourceTextureReleaseDiagnostics() bool }); ok {
		binding.diagnostics = d.SourceTextureReleaseDiagnostics()
	}
	o.binding.Store(binding)
	return func() {

		o.binding.CompareAndSwap(binding, nil)
	}, nil
}

func (o *sourceTextureReleaseOwner) release(threadID int, resident nap.CurrentSourceTextureResident, direct func() error) error {
	if o.closed.Load() {
		return ErrClosed
	}
	if o.threadID == 0 {
		return errors.New("source texture release has no presentation owner thread")
	}
	if threadID == o.threadID {
		return direct()
	}
	binding := o.binding.Load()
	if binding == nil {
		return errors.New("source texture release has no current renderer transport")
	}

	return binding.transport.ReleaseSourceTexture(resident)
}

func (o *sourceTextureReleaseOwner) close() {
	o.closed.Store(true)
	o.binding.Store(nil)
}
