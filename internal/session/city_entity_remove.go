//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func (h *services) removeCityEntity(c *cityEntityRuntime) error {
	if c != nil && c.terminalEntered {

		return errors.New("City SDK Remove reached an entered Destroy terminal")
	}
	return h.removeCityCommon(c)
}

func (h *services) removeCityCommon(c *cityEntityRuntime) (err error) {
	if h == nil || c == nil || c.binding == nil || c.binding.Kind != CityEntity ||
		c.binding.cityCurrent != c || !c.constructed || c.retired {
		return errors.New("City Remove lacks its live physical owner")
	}
	if c.removeFailure != nil {
		return c.removeFailure
	}
	defer func() {
		if err != nil {
			c.removeFailure = err
			c.fail(err)
		}
	}()
	b := c.binding
	err = unitRetireSelection(&b.unitFields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(b)
		b.unitTimeOrdinal = 0
		return h.removeCitySpatial(b)
	}, func() error {
		key := unitSelectionKey{holder: h.entities.bySDK[b.sdk], serial: b.Serial}
		read := func(k unitSelectionKey) (bool, error) {
			current, e := h.citySelectionBinding(k, c)
			if e != nil {
				return false, e
			}
			return current.unitFields.Flags&0x80 != 0, nil
		}
		set := func(k unitSelectionKey, value bool) error {
			current, e := h.citySelectionBinding(k, c)
			if e != nil {
				return e
			}
			unitSelectedLeaf(&current.unitFields, value)
			current.Selected = current.unitFields.Flags&0x80 != 0
			return nil
		}

		_, e := h.engineSelection.remove(key, read, set)
		return e
	}, func() error {

		root, e := c.model.borrowRoot()
		if e != nil {
			return e
		}
		return detachUnitSpatialRoot(c.model.tree, root)
	})
	if err == nil && b.unitFields.Descriptor == nil {
		b.unitSpatial, b.unitSpatialOwner = nil, nil
	}
	return err
}

func (h *services) citySelectionBinding(key unitSelectionKey, c *cityEntityRuntime) (*entityBinding, error) {
	b := h.entities.byHolder[key.holder]
	if b == nil || b != c.binding || b.Kind != CityEntity || b.cityCurrent != c ||
		b.Serial != key.serial || c.identity != uintptr(key.holder) ||
		h.entities.bySDK[b.sdk] != key.holder {
		return nil, errors.New("City selection withdrawal lost its physical Entity allocation")
	}
	return b, nil
}

func (h *services) removeCitySpatial(b *entityBinding) error {
	owner := b.unitSpatialOwner
	if owner == nil {
		owner = h.render.spatial
	}
	if owner == nil || owner != h.render.spatial || h.render.spatialEpoch != h.render.epoch ||
		b.unitSpatialHost != h {
		return errors.New("City unregister lost its retained WORLD owner")
	}
	entry := b.unitSpatial
	if entry == nil || entry.Descriptor() != b.unitFields.Descriptor || entry.Model() != b {
		return errors.New("City unregister lost its physical descriptor entry")
	}
	if err := owner.Remove(entry); err != nil {
		return err
	}
	if aux := h.render.modelAux; aux != nil {
		model, ok := entry.Model().(entityAuxModel)
		if !ok {
			return &nap.UnsupportedCurrent{Operation: "City spatial model lacks its actual common+2C receiver"}
		}
		_, err := aux.remove(model)
		return err
	}
	return nil
}
