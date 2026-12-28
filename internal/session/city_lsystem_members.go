// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/lsystem"
	"errors"
)

func (c *cityLSystemRuntime) clearAnimationWrappers() error {
	if c == nil {
		return nil
	}
	for i := 0; i < len(c.wrappers); i++ {
		wrapper := c.wrappers[i]
		if wrapper == nil {
			continue
		}
		if err := wrapper.Destroy(); err != nil {
			return err
		}
		c.wrappers[i] = nil
	}
	c.wrappers = nil
	return nil
}

type cityLSystemMemberLink struct {
	next, prev *cityLSystemMemberLink
	goal       lsystem.CityGoal
}

type cityLSystemMemberList struct {
	head  *cityLSystemMemberLink
	count uint32
	flag  byte
}

func (l *cityLSystemMemberList) initialize() {
	l.head = new(cityLSystemMemberLink)
	l.head.next, l.head.prev = l.head, l.head
	l.count, l.flag = 0, 0
}

func (l *cityLSystemMemberList) clear() {

	if l.head == nil {
		return
	}
	next := l.head.next
	l.head.next, l.head.prev = l.head, l.head
	l.count = 0

	for next != l.head {
		node := next
		next = node.next

		node.next, node.prev = nil, nil
	}
}

func (c *cityLSystemRuntime) retireMembers() (err error) {
	if c == nil || c.terminalDone {
		return nil
	}

	if c.groundCall != nil || c.regenerationActive || c.preparationCut != nil {
		return errors.Join(errors.New("City terminal reached a stopped layout call"), c.failure)
	}
	defer func() {
		if err != nil && c.terminalFailure == nil {
			c.terminalFailure = err
		}
	}()
	c.terminalStarted = true
	if c.terminalPhase == 0 {
		c.sdkCity = 0
		c.terminalPhase = 1
	}
	if c.terminalPhase == 1 {
		if err := c.clearAnimationWrappers(); err != nil {
			return err
		}
		c.points[2] = nil
		c.wrappers = nil
		c.points[1] = nil
		c.points[0] = nil
		c.members.clear()
		c.members.head = nil
		c.terminalPhase = 2
	}
	if c.terminalPhase == 2 {
		if err := c.graph.retireOwners(); err != nil {
			return err
		}
		c.region.Clear()

		c.terminalPhase = 3
	}
	if err := c.eraseAndClearInstances(); err != nil {
		return err
	}
	c.ready = false
	c.terminalPhase = 4
	c.terminalDone = true
	return nil
}
