//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/pc24"
)

func unitCommandGroup(kind unitSubCommandKind, children ...*unitSubCommand) (*unitSubCommand, error) {
	c := &unitSubCommand{kind: kind, group: &unitSubGroup{members: children}}
	duration, err := c.groupDuration()
	if err != nil {
		return nil, err
	}
	c.duration = duration
	return c, nil
}

func (c *unitSubCommand) groupDuration() (float32, error) {
	if c.group == nil || c.kind != unitSequence && c.kind != unitParallel {
		return 0, errors.New("Unit command lacks a sequence or parallel vector")
	}
	var total float32
	for _, child := range c.group.members {
		d, err := child.sourceDuration()
		if err != nil {
			return 0, err
		}
		if c.kind == unitSequence {
			total = unitSubAdd(total, d)
		} else {
			total = max(total, d)
		}
	}
	if !unitSubFinite(total) {
		return 0, errors.New("Unit group duration overflow")
	}
	return total, nil
}

func (c *unitSubCommand) storeDuration(seconds float32) error {
	if !unitSubFinite(seconds) {
		return errors.New("Unit command duration overflow")
	}
	previous, err := c.sourceDuration()
	if err != nil {
		return err
	}
	switch c.kind {
	case unitSequence, unitParallel:
		if previous > 0 {
			ratio := pc24.Div(float64(seconds), float64(previous))
			for _, child := range c.group.members {
				scaled := float32(pc24.Mul(float64(child.duration), ratio))
				if err := child.storeDuration(scaled); err != nil {
					return err
				}
			}
		}
		c.duration, err = c.groupDuration()
		return err
	case unitMovement:
		if err := c.movement.SourceDurationStore(seconds); err != nil {
			return err
		}
	}
	c.duration = seconds
	_, err = c.sourceDuration()
	return err
}

func (sub *unitSubRuntime) stepSequence(g *unitSubGroup, elapsed float32, call unitSubCall) error {
	relative := unitSubSub(elapsed, g.elapsed)
	for g.next < len(g.members) {
		cmd := g.members[g.next]
		duration := cmd.duration
		if relative <= 0 && relative != duration {
			break
		}
		if relative < duration {
			return sub.stepCommand(cmd, relative, call)
		}
		g.next++
		if err := sub.stepCommand(cmd, duration, call); err != nil {
			return err
		}
		g.elapsed = unitSubAdd(g.elapsed, duration)
		relative = unitSubSub(elapsed, g.elapsed)
		if g.next < len(g.members) {
			if err := sub.applyCommand(g.members[g.next], call); err != nil {
				return err
			}
		}
	}
	return nil
}
