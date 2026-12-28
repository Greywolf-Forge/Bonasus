//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/nap"
)

func (h *services) changeCityDetail(p gamecore.Provider, c *cityEntityRuntime, old, next uint32) error {
	if c == nil || c.binding == nil || !c.constructed {
		return errors.New("City mode callback lacks its physical owner")
	}
	if c.failure != nil {
		return c.failure
	}
	fog, err := h.currentFogEffect()
	if err != nil {
		return c.fail(err)
	}
	detach := false
	switch next {
	case 4:
		if old == 8 {
			return nil
		}
		detach = true
	case 8:
		if old == 4 {
			return nil
		}
		detach = true
	case 2:
		if old == 1 {
			return nil
		}
	default:
		return nil
	}
	if detach {
		if c.fowAttached {
			root, err := c.model.borrowRoot()
			if err != nil {
				return c.fail(err)
			}
			c.fowAttached = false
			tree := c.model.tree
			if tree == nil {
				return c.fail(errors.New("City FoW detach lost its CURRENT root"))
			}
			found, err := tree.FindEffectReferenceByName(root, "FOWEffect")
			if err != nil {
				return c.fail(err)
			}
			if found != (nap.CurrentEffectReference{}) {
				if err := tree.DetachEffectReference(root, found); err != nil {
					return c.fail(err)
				}
			}
			if err := tree.ClearCurrentShaderTexture(root, 1); err != nil {
				return c.fail(err)
			}
			if err := tree.RefreshLightScopes(root); err != nil {
				return c.fail(err)
			}
		}
		if err := h.refreshCityPhysicalEffects(p, c); err != nil {
			return c.fail(err)
		}
		c.binding.unitFields.Flags |= 4
		return nil
	}
	if !c.fowAttached {
		root, err := c.model.borrowRoot()
		if err != nil {
			return c.fail(err)
		}
		c.fowAttached = true
		tree := c.model.tree
		if tree == nil {
			return c.fail(errors.New("City FoW attach lost its CURRENT root"))
		}
		found, err := tree.FindEffectReferenceByName(root, "FOWEffect")
		if err != nil {
			return c.fail(err)
		}
		if found == (nap.CurrentEffectReference{}) {
			ref, err := fog.EffectReference()
			if err != nil {
				return c.fail(err)
			}
			if err := tree.AttachEffectReference(root, ref); err != nil {
				return c.fail(err)
			}
			ref, err = fog.EffectReference()
			if err != nil {
				return c.fail(err)
			}
			sourceTree, object, err := ref.Resolve()
			if err != nil {
				return c.fail(err)
			}
			av, err := sourceTree.AVReference(object)
			if err != nil {
				return c.fail(err)
			}
			if err := av.Update(0, true); err != nil {
				return c.fail(err)
			}
			if root >= 0 {
				if err := tree.PrepareUnitProperties(root); err != nil {
					return c.fail(err)
				}
				if err := tree.RefreshLightScopes(root); err != nil {
					return c.fail(err)
				}
				av, err := tree.AVReference(root)
				if err != nil {
					return c.fail(err)
				}
				if err := av.Update(0, true); err != nil {
					return c.fail(err)
				}
			}
		}
	}
	c.binding.unitFields.Flags |= 4
	if err := h.refreshCityPhysicalEffects(p, c); err != nil {
		return c.fail(err)
	}
	return nil
}

func (h *services) refreshCityPhysicalEffects(p gamecore.Provider, c *cityEntityRuntime) error {
	mode, err := h.currentDetailMode()
	if err != nil {
		return err
	}
	if mode == 8 {
		return c.effects.ClearCurrentEffects(func() (nap.CurrentAVReference, error) { return c.group84.Borrow(), nil })
	}
	mode, err = h.currentDetailMode()
	if err != nil {
		return err
	}
	if mode == 4 {
		return c.effects.ClearCurrentEffects(func() (nap.CurrentAVReference, error) { return c.group84.Borrow(), nil })
	}
	if err := c.effects.BeginCurrentEffects(); err != nil {
		return err
	}
	if !h.entities.hideCityFX {
		disabled, err := ClientOption(p, true, 6)
		if err != nil {
			return err
		}
		if !disabled {
			mode, err := h.currentDetailMode()
			if err != nil {
				return err
			}
			return h.useCityVisibleEffects(p, c, mode)
		}
	}
	return c.effects.StopUnseenCurrentEffects()
}
