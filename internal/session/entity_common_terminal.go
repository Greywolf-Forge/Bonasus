//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type entityCommonTerminalCall struct {
	cursor     *uint8
	base       uint8
	model      *cityModelRoot
	alpha      *nap.CurrentEntityAlphaState
	wrapper    **presentation.CurrentAnimationWrapper
	metadata   *nap.CurrentModelMetadata
	unregister func() error
	identity   interfaceEntityIdentity
}

func (h *services) retireEntityCommon(c entityCommonTerminalCall) error {
	if h == nil || c.cursor == nil || c.model == nil || c.alpha == nil ||
		c.wrapper == nil || c.metadata == nil || c.unregister == nil ||
		c.identity.alternatives() != 1 || c.base > 242 || *c.cursor < c.base {
		return errors.New("Common Entity terminal lacks its reached physical bindings")
	}
	for {
		switch *c.cursor - c.base {
		case 0:

			*c.cursor = c.base + 1
		case 1:
			if err := c.unregister(); err != nil {
				return err
			}
			*c.cursor = c.base + 2
		case 2:
			if err := c.alpha.RetireBuffers(); err != nil {
				return err
			}
			*c.cursor = c.base + 3
		case 3:

			if err := c.model.releaseModelOwner(); err != nil {
				return err
			}
			*c.cursor = c.base + 4
		case 4:

			*c.cursor = c.base + 5
		case 5:

			if h.done {
				*c.cursor = c.base + 7
			} else {
				*c.cursor = c.base + 6
			}
		case 6:
			if err := h.clearHoveredEntityIf(c.identity); err != nil {
				return err
			}
			*c.cursor = c.base + 7
		case 7:
			if wrapper := *c.wrapper; wrapper != nil {
				if err := wrapper.Destroy(); err != nil {
					return err
				}
				*c.wrapper = nil
			}
			*c.cursor = c.base + 8
		case 8:
			if err := c.unregister(); err != nil {
				return err
			}
			*c.cursor = c.base + 9
		case 9:
			c.metadata.RetireBuffers()
			*c.cursor = c.base + 10
		case 10:

			*c.cursor = c.base + 11
		case 11:

			*c.cursor = c.base + 12
		case 12:
			if err := c.model.releaseModelOwner(); err != nil {
				return err
			}
			*c.cursor = c.base + 13
		case 13:
			return nil
		default:
			return errors.New("Common Entity terminal lost its retained source cursor")
		}
	}
}
