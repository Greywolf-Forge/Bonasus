// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

func (l *cityLSystemMemberList) insertGoals(goals []lsystem.CityGoal) error {
	if l == nil || l.head == nil {
		return errors.New("City goal insertion lacks its constructed list sentinel")
	}
	position, previous := l.head, l.head.prev
	for _, goal := range goals {

		node := &cityLSystemMemberLink{next: position, prev: position.prev, goal: goal}

		if uint32(0x0fffffff)-l.count < 1 {

			for position.prev != previous {
				added := position.prev
				added.prev.next = added.next
				added.next.prev = added.prev
				added.next, added.prev = nil, nil
				l.count--
			}
			return errors.New("city goal list exceeds its size limit")
		}
		l.count++
		position.prev = node
		node.prev.next = node
	}
	return nil
}

func (l *cityLSystemMemberList) eachGoal(visit func(lsystem.CityGoal) error) error {
	if l == nil || l.head == nil || visit == nil {
		return errors.New("City goal traversal lacks its physical list/caller")
	}
	for node := l.head.next; node != l.head; node = node.next {
		goal := node.goal
		if err := visit(goal); err != nil {
			return err
		}
	}
	return nil
}

func (c *cityLSystemRuntime) replaceGoals(goals []lsystem.CityGoal) error {
	if c == nil {
		return errors.New("City goal replacement lacks its retained owner")
	}
	if c.failure != nil {
		return c.failure
	}
	if !c.ready || c.terminalStarted || c.library == nil || c.instances == nil {
		return c.fail(errors.New("City goal replacement outside its live LSystem"))
	}
	c.members.clear()
	if err := c.members.insertGoals(goals); err != nil {
		return c.fail(err)
	}
	return nil
}

func (c *cityLSystemRuntime) prepareGoals(goals []lsystem.CityGoal, genericCount int32) error {
	if err := c.replaceGoals(goals); err != nil {
		return err
	}
	c.genericRemaining = int32(uint32(genericCount) * 2)
	c.genericInitialized = true
	return nil
}

func (c *cityLSystemRuntime) generateRetainedLayout(layout lsystem.CityLayout) error {
	if c == nil {
		return errors.New("City layout lacks its retained owner")
	}
	if c.failure != nil {
		return c.failure
	}
	if !c.ready || !c.genericInitialized || c.terminalStarted || c.library == nil || c.instances == nil ||
		layout.Definition != c.library.definition {
		return c.fail(errors.New("City layout lost its actual definition/instance owner"))
	}
	layout.Draw = c.random.Draw
	if err := layout.GenerateOnWithGoals(c.instances, c.members.eachGoal, &c.genericRemaining); err != nil {
		return c.fail(err)
	}
	c.members.clear()
	return nil
}
