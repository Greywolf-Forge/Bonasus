//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (sub *unitSubRuntime) motionBlurQueueSample(seconds float32) ([3]float32, error) {
	if _, err := sub.sourceQueue(); err != nil {
		return [3]float32{}, err
	}
	if !unitSubFinite(seconds) || seconds < 0 {
		return [3]float32{}, errors.New("Unit motion-blur queue has invalid sample time")
	}
	local, err := sub.currentLocal()
	if err != nil {
		return [3]float32{}, err
	}
	point := local.Translation
	for _, command := range sub.queue {
		duration, err := command.sourceDuration()
		if err != nil {
			return [3]float32{}, err
		}

		if seconds < duration {
			return command.motionBlurSamplePosition(point, seconds)
		}
		point, err = command.motionBlurFinalPosition(point)
		if err != nil {
			return [3]float32{}, err
		}
		seconds = unitSubSub(seconds, duration)
	}
	return point, nil
}

func (sub *unitSubRuntime) motionBlurQueueEndpoint() ([3]float32, error) {
	if _, err := sub.sourceQueue(); err != nil {
		return [3]float32{}, err
	}
	local, err := sub.currentLocal()
	if err != nil {
		return [3]float32{}, err
	}
	point := local.Translation
	for _, command := range sub.queue {
		point, err = command.motionBlurFinalPosition(point)
		if err != nil {
			return [3]float32{}, err
		}
	}
	return point, nil
}

func (command *unitSubCommand) motionBlurSamplePosition(point [3]float32, seconds float32) ([3]float32, error) {
	if command == nil || command.released {
		return [3]float32{}, errors.New("Unit motion-blur sample reached a missing/released command")
	}
	switch command.kind {
	case unitMovement:
		return command.movement.SourceSamplePosition(seconds)
	case unitDelay, unitWarmup, unitTemporaryHide, unitAnimationPath, unitAnimationMode, unitCameraCommand, unitFlag, unitSequence, unitParallel:

		return point, nil
	case unitPosition:

		return [3]float32{}, &nap.UnsupportedCurrent{Operation: "Unit motion-blur position command requires its actual positive-duration Sample"}
	default:
		return [3]float32{}, &nap.UnsupportedCurrent{Operation: "Unit motion-blur sample requires its actual command vtable"}
	}
}

func (command *unitSubCommand) motionBlurFinalPosition(point [3]float32) ([3]float32, error) {
	if command == nil || command.released {
		return [3]float32{}, errors.New("Unit motion-blur endpoint reached a missing/released command")
	}
	switch command.kind {
	case unitMovement:
		return command.movement.SourceTarget().Point, nil
	case unitPosition:
		return command.position.Point, nil
	case unitSequence, unitParallel:
		for _, child := range command.group.members {
			var err error
			point, err = child.motionBlurFinalPosition(point)
			if err != nil {
				return [3]float32{}, err
			}
		}
		return point, nil
	case unitDelay, unitWarmup, unitTemporaryHide, unitAnimationPath, unitAnimationMode, unitCameraCommand, unitFlag:
		return point, nil
	default:
		return [3]float32{}, &nap.UnsupportedCurrent{Operation: "Unit motion-blur endpoint requires its actual command vtable"}
	}
}
