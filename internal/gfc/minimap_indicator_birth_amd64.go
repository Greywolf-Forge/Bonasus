// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

type minimapIndicatorLink struct {
	value *minimapIndicator
	known bool
}

type minimapIndicatorBirthCall struct {
	child    *minimapCameraState
	mode     int32
	tree     *nap.CurrentTree
	process  *ffontProcess
	renderer FFontRendererSource

	index    int
	phase    uint8
	pending  *minimapIndicator
	running  bool
	returned bool
}

func (m *Minimap) initializeCameraGeometry(tree *nap.CurrentTree, process *ffontProcess, renderer FFontRendererSource) error {
	if m == nil || m.camera == nil {
		return errors.New("minimap geometry birth has no physical child")
	}
	if m.camera.indicatorBirth == nil {
		m.camera.indicatorBirth = &minimapIndicatorBirthCall{
			child: m.camera, mode: m.Mode, tree: tree, process: process, renderer: renderer,
		}
	}
	return m.camera.indicatorBirth.run()
}

func (c *minimapIndicatorBirthCall) run() error {
	if c.returned {
		return nil
	}
	if c.running {
		return errors.New("minimap geometry birth is already executing")
	}
	c.running = true
	defer func() { c.running = false }()
	for {
		switch c.phase {
		case 0:

			if c.mode == 2 {
				c.returned = true
				return nil
			}
			c.phase = 1
		case 1:
			if c.index == 11 {
				c.returned = true
				return nil
			}
			kind := minimapIndicatorLines
			if c.index >= 9 {
				kind = minimapIndicatorShape
			}
			if c.pending == nil {
				c.pending = &minimapIndicator{}
			}
			if err := c.pending.construct(c.tree, c.process, c.renderer, kind); err != nil {
				return err
			}
			c.phase = 2
		case 2:
			link := minimapIndicatorLink{value: c.pending, known: true}
			if c.index < 9 {
				c.child.lines88[c.index] = link
			} else {
				c.child.shapesB0[c.index-9] = link
			}

			c.phase = 3
		case 3:
			if err := c.pending.produce(); err != nil {
				return err
			}
			c.pending = nil
			c.index++
			c.phase = 1
		default:
			return errors.New("unknown minimap geometry birth phase")
		}
	}
}
