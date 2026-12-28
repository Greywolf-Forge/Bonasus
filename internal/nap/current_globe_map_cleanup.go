// SPDX-License-Identifier: MIT
package nap

import "errors"

type CurrentGlobeMapCleanupError struct {
	cause       error
	property    *NIFTexturingPropertyRaw
	replacement *currentTextureMapReplacement
	maps        []*NIFTextureDescriptorRaw
	transforms  []*NIFTextureTransformRaw
	done        bool
}

func (e *CurrentGlobeMapCleanupError) Error() string {
	return "Globe Map caller cleanup is pending: " + e.cause.Error()
}
func (e *CurrentGlobeMapCleanupError) Unwrap() error { return e.cause }

func (e *CurrentGlobeMapCleanupError) FinishCleanup() error {
	if e == nil || e.done {
		return nil
	}
	if e.replacement != nil {
		if e.property.current == nil {
			return errors.New("Globe Map cleanup lost its physical property")
		}
		if e.property.current.mapReplacement == e.replacement {
			if err := e.property.FinishCurrentTextureMapReplacement(); err != nil {
				return err
			}
		} else if !e.replacement.stored {
			return errors.New("Globe Map cleanup lost its pending replacement")
		}
		e.property, e.replacement = nil, nil
	}
	for len(e.maps) != 0 {
		d := e.maps[0]

		if d.currentMap.property == nil && d.currentMap.incomingFor == nil {
			if err := destroyCurrentTextureMap(d); err != nil {
				return err
			}
		}
		e.maps = e.maps[1:]
	}
	for len(e.transforms) != 0 {
		t := e.transforms[0]
		body := t.currentTextureBody()
		if body.current.owner == nil {
			body.current.retired = true
			*t = *body
		}
		e.transforms = e.transforms[1:]
	}
	if err := finishGlobeMapCleanupCause(e.cause); err != nil {
		return err
	}
	e.done = true
	return nil
}

func finishGlobeMapCleanupCause(cause error) error {
	switch e := cause.(type) {
	case interface{ FinishCleanup() error }:
		return e.FinishCleanup()
	case interface{ Unwrap() []error }:
		for _, child := range e.Unwrap() {
			if err := finishGlobeMapCleanupCause(child); err != nil {
				return err
			}
		}
	case interface{ Unwrap() error }:
		return finishGlobeMapCleanupCause(e.Unwrap())
	}
	return nil
}

func keepGlobeMapLocals(cause error, properties []*NIFTexturingPropertyRaw, maps []*NIFTextureDescriptorRaw, transforms []*NIFTextureTransformRaw) error {
	if cause == nil {
		return nil
	}
	e := &CurrentGlobeMapCleanupError{cause: cause}
	for _, d := range maps {
		if d == nil || d.currentMap == nil || d.currentMap.retired {
			continue
		}
		for _, p := range properties {
			if p != nil && p.current != nil && p.current.mapReplacement != nil &&
				p.current.mapReplacement.incoming.currentMap == d.currentMap {
				e.property, e.replacement = p, p.current.mapReplacement
			}
		}
		if d.currentMap.property == nil && d.currentMap.incomingFor == nil {
			e.maps = append(e.maps, d)
		}
	}
	for _, t := range transforms {
		body := t.currentTextureBody()
		if body != nil && body.current.initialized && !body.current.retired && body.current.owner == nil {
			e.transforms = append(e.transforms, t)
		}
	}
	if e.replacement == nil && len(e.maps) == 0 && len(e.transforms) == 0 {
		return cause
	}
	return e
}
