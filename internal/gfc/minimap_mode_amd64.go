// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
)

type minimapModeCall struct {
	child    *minimapCameraState
	mode     int32
	phase    uint8
	stopped  error
	returned bool
}

func newMinimapModeCall(child *minimapCameraState, mode int32) *minimapModeCall {
	return &minimapModeCall{child: child, mode: mode}
}

func (c *minimapModeCall) stop(err error) error {
	c.stopped = fmt.Errorf("minimap mode phase %d: %w", c.phase, err)
	return c.stopped
}

func (c *minimapModeCall) run() error {
	if c == nil {
		return errors.New("minimap mode has no active call")
	}
	if c.stopped != nil {
		return c.stopped
	}
	if c.returned {
		return nil
	}
	if c.child == nil {
		return c.stop(errors.New("minimap mode has no child node"))
	}

	if uint32(c.mode)+1 <= 4 {
		order := [4]int{0, 2, 1, 3}
		for c.phase < 4 {
			slot := order[c.phase]
			hidden := false
			switch c.mode {
			case -1:
				hidden = slot == 0 || slot == 1
			case 0:
				hidden = slot == 1
			case 1:
				hidden = slot == 0
			case 2:
				hidden = slot == 2 || slot == 1
			case 3:

			}
			ref := c.child.layers70[slot].Borrow()
			tree, id, err := ref.Resolve()
			if err != nil {
				return c.stop(err)
			}

			if err := tree.Hide(id, hidden); err != nil {
				return c.stop(err)
			}
			c.phase++
		}
	}
	c.child.mode80 = c.mode
	c.returned = true
	return nil
}
