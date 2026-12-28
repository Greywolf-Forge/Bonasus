//go:build bts319 && libgodot && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package main

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (b *worldLink) admitUnitFrame(world *worldObservation, incarnation uint32, ordinal uint64) (bool, error) {
	if world == nil || world.unitIncarnation == 0 {
		return false, errors.New("applied Unit frame lacks WORLD incarnation")
	}
	if ordinal == 0 {
		return true, nil
	}
	tail, err := b.completedUnitFrame(world, incarnation, ordinal)
	return tail != nil, err
}

func (b *worldLink) completedUnitFrame(world *worldObservation, incarnation uint32, ordinal uint64) (*unitCurrentCommit, error) {
	if world == nil || world.unitIncarnation == 0 {
		return nil, errors.New("applied Unit frame lacks WORLD incarnation")
	}
	if incarnation == 0 || ordinal == 0 {
		return nil, errors.New("issued Unit frame lacks its physical identity")
	}
	tail := b.unitCurrentTail.Load()
	if tail != nil {
		if tail.world == nil || tail.value == nil ||
			tail.value.Frame.Incarnation == 0 || tail.value.Frame.Ordinal == 0 ||
			tail.world.unitIncarnation != tail.value.Frame.Incarnation {
			return nil, errors.New("invalid Unit frame completion publication")
		}
		frame := tail.value.Frame
		if frame.Incarnation == incarnation {
			if frame.Ordinal > ordinal {
				return nil, errors.New("Unit frame publication exceeds the issued ordinal")
			}
			if frame.Ordinal == ordinal {
				return tail, nil
			}
		}
	}
	if world.unitIncarnation != incarnation {
		return nil, errors.New("WORLD incarnation changed before Unit frame completion")
	}
	return nil, nil
}

type pendingSceneFrame struct {
	navigation *worldCameraNavigation
	begin      *unitFrameBegin
	frame      presentation.UnitFrame
	focused    bool
	started    bool
	entered    bool
	failure    error
}

func (f *pendingSceneFrame) resumeWorld(b *worldLink, observed *worldObservation, apply func(*worldObservation) error, suffix func(*unitCurrentCommit) error) (bool, error) {
	var captured *worldObservation
	if pending := b.sourceTexturePending.Load(); pending != nil && f.started && !f.entered && f.failure == nil {
		captured = pending.world.Load()
		if captured == nil {
			return false, nil
		}
	}
	return f.resume(b, observed, func(tail *unitCurrentCommit) error {
		target := tail.world
		if captured != nil {
			if captured.unitIncarnation != f.frame.Incarnation || captured.surface == nil {
				return errors.New("pending source texture lost its captured WORLD")
			}
			if captured.revision > target.revision {
				target = captured
			}
		}
		if target.revision > observed.revision {
			if err := apply(target); err != nil {
				return err
			}
		}

		return suffix(tail)
	})
}

func (f *pendingSceneFrame) resume(b *worldLink, world *worldObservation, suffix func(*unitCurrentCommit) error) (bool, error) {
	if f.failure != nil {
		return false, f.failure
	}
	if !f.started {
		return false, nil
	}
	if f.entered {
		if f.failure != nil {
			return false, f.failure
		}
		return false, errors.New("Window frame suffix already entered")
	}
	tail, err := b.completedUnitFrame(world, f.frame.Incarnation, f.frame.Ordinal)
	if err != nil || tail == nil {
		return false, err
	}
	if world.unitIncarnation != f.frame.Incarnation {
		return false, errors.New("Window frame suffix lost its WORLD incarnation")
	}
	if suffix == nil {
		return false, errors.New("Window frame has no continuation")
	}

	f.entered = true
	f.failure = suffix(tail)
	return true, f.failure
}

func (f *pendingSceneFrame) queuedForReplay() bool {
	return f != nil && !f.started && !f.entered && f.failure == nil
}

func (f *pendingSceneFrame) checkDraw() error {
	if f == nil {
		return nil
	}
	return errors.New("WORLD DRAW before its Engine frame continuation")
}
