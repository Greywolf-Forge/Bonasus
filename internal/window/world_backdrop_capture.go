// SPDX-License-Identifier: MIT
package window

import (
	"errors"

	"bonasusx5/internal/presentation"
)

type worldBackdropCapture struct {
	incarnation uint32
	ordinal     uint64
	complete    bool
	armed       bool
}

func (c *worldBackdropCapture) waiting() bool { return c.ordinal != 0 }

func (c *worldBackdropCapture) request(frame presentation.UnitFrame, targetIncarnation uint32) error {
	if c.complete || c.waiting() {
		return errors.New("frozen background already has a capture or pending command")
	}
	if frame.Incarnation == 0 || frame.Incarnation != targetIncarnation || frame.Ordinal == 0 || !frame.CaptureWorld || !frame.RenderInterfaceOnly {
		return errors.New("frozen background requires its actual interface-only capture frame")
	}
	c.incarnation, c.ordinal = frame.Incarnation, frame.Ordinal
	return nil
}

func (c *worldBackdropCapture) matches(frame presentation.UnitFrame) bool {
	return c.waiting() && frame.CaptureWorld &&
		frame.Incarnation == c.incarnation && frame.Ordinal == c.ordinal
}

func (c *worldBackdropCapture) arm(frame presentation.UnitFrame) error {
	if !c.matches(frame) {
		return errors.New("frozen background arming belongs to another command")
	}
	c.armed = true
	return nil
}

func (c *worldBackdropCapture) finish(frame presentation.UnitFrame) error {
	if !c.matches(frame) || !c.armed {
		return errors.New("frozen background completion lacks its armed command")
	}
	c.incarnation, c.ordinal, c.complete, c.armed = 0, 0, true, false
	return nil
}

func (c *worldBackdropCapture) discard(frame presentation.UnitFrame) {
	if c.matches(frame) && !c.armed {
		c.incarnation, c.ordinal = 0, 0
	}
}
