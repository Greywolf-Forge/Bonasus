// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentPixelOperationCleanupError struct {
	cause               error
	pixels              []*CurrentPixelData
	palette             *CurrentPixelPalette
	sources             []*CurrentSourceTextureSlot
	rawSources          []CurrentSourceTextureReference
	innerDone, finished bool
}

func (e *CurrentPixelOperationCleanupError) Error() string {
	if e == nil || e.cause == nil {
		return "pixel operation cleanup is pending"
	}
	return "pixel operation cleanup is pending: " + e.cause.Error()
}
func (e *CurrentPixelOperationCleanupError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.cause
}
func (e *CurrentPixelOperationCleanupError) FinishCleanup() error {
	if e == nil || e.finished {
		return nil
	}
	if !e.innerDone {
		var inner interface{ FinishCleanup() error }
		if errors.As(e.cause, &inner) {
			if err := inner.FinishCleanup(); err != nil {
				return err
			}
		}
		e.innerDone = true
	}

	for len(e.sources) != 0 {
		i := len(e.sources) - 1
		if err := e.sources[i].Clear(); err != nil {
			return err
		}
		e.sources = e.sources[:i]
	}
	for len(e.rawSources) != 0 {
		i := len(e.rawSources) - 1
		p := e.rawSources[i].source
		if p != nil && p.references == 0 {
			if err := p.destroy(); err != nil {
				return err
			}
		}
		e.rawSources = e.rawSources[:i]
	}
	for len(e.pixels) != 0 {
		i := len(e.pixels) - 1
		if err := e.pixels[i].Release(); err != nil {
			return err
		}
		e.pixels = e.pixels[:i]
	}
	if p := e.palette; p != nil {
		if p.references != 0 {
			return errors.New("unadopted palette cleanup reached another owning slot")
		}
		p.retired, p.constructing = true, false
		if err := p.destroy(); err != nil {
			return err
		}
		e.palette = nil
	}
	e.finished = true
	return nil
}
