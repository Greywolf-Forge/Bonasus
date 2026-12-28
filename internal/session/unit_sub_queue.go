//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/formation"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func unitSubFinite(value float32) bool {
	return !math.IsNaN(float64(value)) && !math.IsInf(float64(value), 0)
}
func unitSubAdd(a, b float32) float32 { return float32(pc24.Add(float64(a), float64(b))) }
func unitSubSub(a, b float32) float32 { return float32(pc24.Sub(float64(a), float64(b))) }

func (sub *unitSubRuntime) enqueue(command unitSubCommand) error {
	return sub.enqueueOwnedCommand(&command)
}
func (sub *unitSubRuntime) enqueueOwnedCommand(command *unitSubCommand) error {
	if command == nil || command.released {
		return errors.New("Unit queue append lacks its actual command owner")
	}
	if sub.failed != nil {
		return sub.failed
	}
	if _, err := sub.sourceQueue(); err != nil {
		return err
	}
	duration, err := command.sourceDuration()
	if err != nil {
		return err
	}
	command.duration = duration
	if len(sub.queue) == 0 {
		sub.needsApply = true
	}
	sub.queue = append(sub.queue, command)
	return nil
}
func (sub *unitSubRuntime) notify(event int32) { sub.defaultEvent, sub.defaultComplete = event, true }
func (sub *unitSubRuntime) applyCommand(command *unitSubCommand, call unitSubCall) error {
	switch command.kind {
	case unitFlag:
		if command.enable {
			sub.fields.Flags |= command.flag
		} else {
			sub.fields.Flags &^= command.flag
		}
	case unitSequence, unitParallel:
		for _, child := range command.group.members {
			if err := sub.applyCommand(child, call); err != nil {
				return err
			}
			if command.kind == unitSequence {
				break
			}
		}
	case unitAnimationPath:
		return sub.startPath(command.path, false, call)
	case unitAnimationMode:
		return sub.animationMode(command.mode, call)
	case unitWarmup:
		if err := sub.startPath(command.path, false, call); err != nil {
			return err
		}
		if sub.fields.Flags&0x40 == 0 {
			quantum := math.Float32frombits(0x3dfbe76d)
			for command.remaining > 0 {
				delta := min(command.remaining, quantum)
				command.remaining = unitSubSub(command.remaining, delta)

				if err := sub.updateModel(call); err != nil {
					return err
				}
				if err := sub.fields.AdvancePose(delta); err != nil {
					return err
				}
			}
		}
	case unitTemporaryHide:
		return sub.temporaryHide(command.hidden, call)
	case unitPosition:
		point := command.position.Point
		if err := sub.setPosition(point, true, call); err != nil {
			return err
		}
		return sub.setHeading(command.position.Yaw, 0, call)
	case unitMovement:
		if command.duration > math.Float32frombits(0x3dcccccd) && sub.fields.Flags&0x200 == 0 {
			return sub.startPath(1, false, call)
		}
	case unitCameraCommand:

		owner, err := postMenuOwner(call.queries.provider)
		if err != nil {
			return err
		}
		if owner != call.queries.host {
			return errors.New("unit: queue lost its SDK context")
		}
		control := owner.mainCamera
		if control == nil {
			return &nap.UnsupportedCurrent{Operation: "unit: queue has no main camera"}
		}
		return control.ApplyMainCameraNuke()
	case unitDelay:
	default:
		return errors.New("unknown Unit source command")
	}
	return nil
}
func (sub *unitSubRuntime) stepCommand(command *unitSubCommand, elapsed float32, call unitSubCall) error {
	switch command.kind {
	case unitParallel:
		for _, child := range command.group.members {
			if err := sub.stepCommand(child, elapsed, call); err != nil {
				return err
			}
		}
		return nil
	case unitSequence:
		return sub.stepSequence(command.group, elapsed, call)
	case unitMovement:
	default:
		return nil
	}
	figure, bank, err := command.movement.SourceSample(elapsed)
	if err != nil {
		return err
	}
	if err := sub.setPosition(figure.Point, command.movement.SourceGround(), call); err != nil {
		return err
	}
	return sub.setHeading(figure.Yaw, bank, call)
}

func (sub *unitSubRuntime) completeFront(call unitSubCall) error {
	duration := sub.queue[0].duration
	if sub.needsApply {
		sub.needsApply = false
		if err := sub.applyCommand(sub.queue[0], call); err != nil {
			return err
		}
	}
	if err := sub.stepCommand(sub.queue[0], duration, call); err != nil {
		return err
	}
	if err := sub.queue[0].retireSourceCommand(); err != nil {
		return err
	}
	sub.queue[0] = nil
	copy(sub.queue, sub.queue[1:])
	sub.queue[len(sub.queue)-1] = nil
	sub.queue = sub.queue[:len(sub.queue)-1]
	if len(sub.queue) == 0 {
		if err := sub.restartDefault(call); err != nil {
			return err
		}
	} else if err := sub.applyCommand(sub.queue[0], call); err != nil {
		return err
	}
	sub.queueOrigin = unitSubAdd(duration, sub.queueOrigin)
	if !unitSubFinite(sub.queueOrigin) {
		return errors.New("Unit queue origin overflow")
	}
	return nil
}

func (sub *unitSubRuntime) drainQueue(call unitSubCall) error {
	if _, err := sub.sourceQueue(); err != nil {
		return err
	}
	for len(sub.queue) > 0 {
		if err := sub.completeFront(call); err != nil {
			return err
		}
	}
	return nil
}

func (sub *unitSubRuntime) tickQueue(delta float32, call unitSubCall) error {
	if _, err := sub.sourceQueue(); err != nil {
		return err
	}
	if !unitSubFinite(delta) || delta < 0 {
		return errors.New("invalid Unit source queue delta")
	}
	if len(sub.queue) > 0 && sub.needsApply {
		sub.needsApply = false
		if err := sub.applyCommand(sub.queue[0], call); err != nil {
			return err
		}
		sub.queueOrigin = sub.queueTime
	}
	sub.queueTime = unitSubAdd(delta, sub.queueTime)
	if !unitSubFinite(sub.queueTime) {
		return errors.New("Unit queue time overflow")
	}
	if len(sub.queue) > 0 {
		relative := unitSubSub(sub.queueTime, sub.queueOrigin)
		for len(sub.queue) > 0 {
			duration := sub.queue[0].duration
			if relative <= 0 && relative != duration {
				break
			}
			if duration <= relative {
				if err := sub.completeFront(call); err != nil {
					return err
				}
				relative = unitSubSub(sub.queueTime, sub.queueOrigin)
			} else {
				if err := sub.stepCommand(sub.queue[0], relative, call); err != nil {
					return err
				}
				relative = 0
			}
		}
	}
	if len(sub.queue) == 0 {
		return sub.stepDefault(unitSubSub(sub.queueTime, sub.queueOrigin), call)
	}
	return nil
}
func (sub *unitSubRuntime) queueDuration() float32 {
	var total float32
	for _, command := range sub.queue {
		total = unitSubAdd(command.duration, total)
	}
	return total
}

func (sub *unitSubRuntime) rescaleQueue(seconds float32) error {
	total := sub.queueDuration()
	if !(total > 0) {
		return nil
	}
	if !unitSubFinite(seconds) || seconds < 0 {
		return errors.New("invalid Unit ExecuteMove duration")
	}
	ratio := float32(pc24.Div(float64(seconds), float64(total)))
	if !unitSubFinite(ratio) {
		return errors.New("Unit queue ratio overflow")
	}
	for i := range sub.queue {
		command := sub.queue[i]
		scaled := float32(pc24.Mul(float64(command.duration), float64(ratio)))
		if !unitSubFinite(scaled) {
			return errors.New("Unit queue duration overflow")
		}
		if err := command.storeDuration(scaled); err != nil {
			return err
		}
	}
	return nil
}
func (sub *unitSubRuntime) predicted() (formation.Figure, error) {
	local, err := sub.currentLocal()
	if err != nil {
		return formation.Figure{}, err
	}
	return predictUnitSub(local, sub.meshGroup, sub.queue), nil
}

func (sub *unitSubRuntime) joinableMovement() *unitSubCommand {
	for i := len(sub.queue) - 1; i >= 0; i-- {
		cmd := sub.queue[i]
		if cmd.kind == unitParallel || cmd.kind == unitSequence {
			return nil
		}
		if cmd.kind != unitMovement {
			continue
		}
		return cmd
	}
	return nil
}

func (sub *unitSubRuntime) appendFormationMove(target formation.Figure, speed float32, period [2]float32, chained bool) error {
	before, err := sub.predicted()
	if err != nil {
		return err
	}
	start := before
	var previous *unitSubCommand
	if chained {
		previous = sub.joinableMovement()
	}
	if previous != nil {
		mid := formation.SourceMovementMidYaw(before, target, period)
		joined := formation.SourceMovementJoinYaw(previous.movement.SourceTarget().Yaw, mid)
		previous.movement.SourceTargetYaw(joined)
		if err := previous.movement.RebuildSource(); err != nil {
			return err
		}
		previous.duration = previous.movement.SourceDuration()
		predicted, err := sub.predicted()
		if err != nil {
			return err
		}
		start.Yaw = predicted.Yaw
	}
	move, err := formation.NewSourceMovement(start, target, speed, period, true, 0)
	if err != nil {
		return err
	}
	return sub.enqueue(unitSubCommand{kind: unitMovement, duration: move.SourceDuration(), movement: move})
}
