//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
)

type unitSubQueueOwner struct {
	*unitSubDefaultCommand
	sub                    *unitSubRuntime
	queue                  []*unitSubCommand
	queueTime, queueOrigin float32
	needsApply             bool
}
type unitSubDefaultCommand struct {
	kind            unitSubDefaultKind
	patrol          formation.SourceAirPatrol
	defaultEvent    int32
	defaultComplete bool
	released        bool
}

func (sub *unitSubRuntime) sourceQueue() (*unitSubQueueOwner, error) {
	q := sub.unitSubQueueOwner
	if q == nil || q.sub != sub {
		return nil, errors.New("Unit Sub lacks its actual +CC queue owner")
	}
	return q, nil
}
func (command *unitSubCommand) sourceDuration() (float32, error) {
	if command == nil || command.released {
		return 0, errors.New("Unit command duration reached a missing/released owner")
	}
	switch command.kind {
	case unitSequence, unitParallel:
		return command.groupDuration()
	case unitWarmup, unitTemporaryHide, unitPosition, unitDelay, unitMovement, unitAnimationPath, unitAnimationMode, unitCameraCommand, unitFlag:

		if !unitSubFinite(command.duration) || command.duration < 0 && command.kind != unitDelay {
			return 0, errors.New("invalid Unit command duration")
		}
		return command.duration, nil
	default:
		return 0, &nap.UnsupportedCurrent{Operation: "Unit queue duration requires its actual command vtable"}
	}
}
func (command *unitSubCommand) retireSourceCommand() error {
	if command == nil || command.released {
		return errors.New("Unit command destructor reached a missing/released owner")
	}
	switch command.kind {
	case unitWarmup, unitTemporaryHide, unitPosition, unitDelay, unitAnimationPath, unitAnimationMode, unitCameraCommand, unitFlag:

	case unitSequence, unitParallel:
		if command.group == nil {
			return errors.New("Unit command lost its owned group")
		}
		for _, child := range command.group.members {
			if err := child.retireSourceCommand(); err != nil {
				return err
			}
		}
		command.group = nil
	case unitMovement:

		command.movement = formation.Movement{}
	default:
		return &nap.UnsupportedCurrent{Operation: "Unit queue destructor requires its actual command vtable"}
	}
	command.released = true
	return nil
}

func (q *unitSubQueueOwner) retire() error {
	for len(q.queue) > 0 {
		duration, err := q.queue[0].sourceDuration()
		if err != nil {
			return err
		}
		if current := q.queue[0]; current != nil {
			if err := current.retireSourceCommand(); err != nil {
				return err
			}
			q.queue[0] = nil
		}
		copy(q.queue, q.queue[1:])
		q.queue[len(q.queue)-1] = nil
		q.queue = q.queue[:len(q.queue)-1]
		q.queueOrigin = unitSubAdd(duration, q.queueOrigin)
		if !unitSubFinite(q.queueOrigin) {
			return errors.New("Unit queue destructor origin overflow after command removal")
		}
	}
	if current := q.unitSubDefaultCommand; current != nil {
		if err := current.retireSourceDefault(); err != nil {
			return err
		}
		q.unitSubDefaultCommand = nil
	}
	q.queue = nil
	return nil
}
func (sub *unitSubRuntime) retireSourceQueueOwner() error {
	q := sub.unitSubQueueOwner
	if q == nil {
		return nil
	}
	if q.sub != sub {
		return errors.New("Unit Sub retirement reached a foreign +CC owner")
	}
	if err := q.retire(); err != nil {
		return err
	}
	sub.unitSubQueueOwner = nil
	return nil
}
