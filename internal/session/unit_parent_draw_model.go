// SPDX-License-Identifier: MIT
package session

import "bonasusx5/internal/presentation"

type unitParentDrawCalls interface {
	billboard() error
	visible() (bool, error)
	flags() uint32
	root(presentation.UnitCurrentParentRole) int
	priority() (int32, error)
	class() (int32, error)
	emit(presentation.UnitCurrentParentRole, int, int32, int32) error
	debugEnabled() bool
	debug() error
}

func drawUnitParentModel(c unitParentDrawCalls) error {
	if err := c.billboard(); err != nil {
		return err
	}
	visible, err := c.visible()
	if err != nil {
		return err
	}
	emit := func(role presentation.UnitCurrentParentRole) error {
		priority, err := c.priority()
		if err != nil {
			return err
		}
		class, err := c.class()
		if err != nil {
			return err
		}
		root := c.root(role)
		return c.emit(role, root, class, class*100000+priority)
	}
	if visible && c.flags()&0x20 != 0 && c.flags()&0x40 == 0 && c.root(presentation.UnitCurrentParentModel) >= 0 {

		if err := emit(presentation.UnitCurrentParentModel); err != nil {
			return err
		}
		if c.debugEnabled() {
			if err := c.debug(); err != nil {
				return err
			}
		}
	}
	for _, role := range [...]presentation.UnitCurrentParentRole{presentation.UnitCurrentParentOverlay8C, presentation.UnitCurrentParentOverlay90} {
		if c.root(role) >= 0 {
			if err := emit(role); err != nil {
				return err
			}
		}
	}
	return nil
}
