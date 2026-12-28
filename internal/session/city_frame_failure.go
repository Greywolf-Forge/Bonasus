//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

type cityFrameFailure struct {
	phase string
	cause error
}

func (e *cityFrameFailure) Error() string { return "City " + e.phase + " stopped: " + e.cause.Error() }
func (e *cityFrameFailure) Unwrap() error { return e.cause }

func cityFrameError(c *cityEntityRuntime, phase string, err error) error {
	if err == nil {
		return nil
	}
	if c != nil {
		err = c.fail(err)
	}
	return &cityFrameFailure{phase: phase, cause: err}
}
