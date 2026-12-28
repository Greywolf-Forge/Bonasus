// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type minimapProcessPixelAssignment struct {
	process   *ffontProcess
	index     int
	candidate *nap.CurrentPixelData
	old       *nap.CurrentPixelData
	phase     uint8
	running   bool
	completed bool
	stopped   error
}

func (c *minimapProcessPixelAssignment) run() error {
	if c == nil {
		return errors.New("minimap process pixel assignment has no call frame")
	}
	if c.completed {
		return nil
	}
	if c.stopped != nil {
		return c.stopped
	}
	if c.running {
		return errors.New("minimap process pixel assignment is already executing")
	}
	c.running = true
	defer func() { c.running = false }()
	stop := func(err error) error { c.stopped = err; return err }
	for {
		switch c.phase {
		case 0:
			if c.process == nil || c.process.issuer == nil || c.index < 0 || c.index >= 4 {
				return stop(errors.New("minimap pixel assignment has no actual process slot"))
			}

			c.old = c.process.minimapPixels[c.index]
			if c.old == c.candidate {
				c.completed = true
				return nil
			}
			c.phase = 1
		case 1:
			if c.old != nil {
				if err := c.old.Release(); err != nil {
					return stop(err)
				}
			}
			c.phase = 2
		case 2:
			c.process.minimapPixels[c.index] = c.candidate
			c.phase = 3
		case 3:
			if c.candidate != nil {
				if err := c.candidate.Retain(); err != nil {
					return stop(err)
				}
			}
			c.phase = 4
		case 4:
			c.completed = true
			return nil
		default:
			return stop(errors.New("unknown minimap pixel assignment phase"))
		}
	}
}

type minimapStorageLayersReleaseCall struct {
	child     *minimapCameraState
	process   *ffontProcess
	pixels    *nap.CurrentPixelData
	index     uint8
	phase     uint8
	running   bool
	completed bool
	stopped   error
}

func (c *minimapStorageLayersReleaseCall) run() error {
	if c == nil {
		return errors.New("minimap layer retirement has no call frame")
	}
	if c.completed {
		return nil
	}
	if c.stopped != nil {
		return c.stopped
	}
	if c.running {
		return errors.New("minimap layer retirement is already executing")
	}
	c.running = true
	defer func() { c.running = false }()
	stop := func(err error) error { c.stopped = err; return err }
	if c.child == nil || c.process == nil || c.process.issuer == nil {
		return stop(errors.New("minimap layer retirement has no actual child/process"))
	}
	for {
		switch c.phase {
		case 0:
			if c.index == 4 {
				c.completed = true
				return nil
			}
			if err := c.child.layers70[c.index].Clear(); err != nil {
				return stop(err)
			}
			c.phase = 1
		case 1:

			if err := c.child.source60[c.index].Clear(); err != nil {
				return stop(err)
			}
			c.phase = 2
		case 2:

			c.pixels = c.process.minimapPixels[c.index]
			if c.pixels == nil {
				c.index++
				c.phase = 0
				continue
			}
			if err := c.pixels.Release(); err != nil {
				return stop(err)
			}
			c.phase = 3
		case 3:
			c.process.minimapPixels[c.index] = nil
			c.index++
			c.phase = 0
		default:
			return stop(errors.New("unknown minimap layer retirement phase"))
		}
	}
}
