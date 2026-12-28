//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import "errors"

func (b *worldLink) privateSceneNativeError(err error) error {
	if err == nil {
		return nil
	}
	resume, ok := err.(privateSceneNativeContinuation)
	if !ok {
		return err
	}
	return &worldPrivateSceneNativeError{link: b, cause: err, resume: resume}
}

type worldPrivateSceneNativeError struct {
	link   *worldLink
	cause  error
	resume privateSceneNativeContinuation
}

func (e *worldPrivateSceneNativeError) Error() string { return e.cause.Error() }
func (e *worldPrivateSceneNativeError) Unwrap() error { return e.cause }

func (e *worldPrivateSceneNativeError) Resume() error {
	if e == nil || e.link == nil || e.resume == nil {
		return errors.New("private scene continuation lost its actual Window owner")
	}

	out := e.link.privateSceneRequest(privateSceneRequest{
		operation: resumePrivateSceneNative, resume: e.resume,
	})
	return e.link.privateSceneNativeError(out.err)
}
