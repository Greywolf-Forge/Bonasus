//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (h *services) checkBillboardOwner(b *cityBillboardRuntime) error {
	if h == nil || b == nil || !b.constructed || b.retired || b.sdkCity == 0 {
		return errors.New("Billboard common terminal lost its actual child owner")
	}
	parent := h.entities.byHolder[h.entities.bySDK[b.sdkCity]]
	if parent == nil || parent.Kind != CityEntity || parent.sdk != b.sdkCity ||
		parent.cityCurrent == nil || parent.cityCurrent.binding != parent ||
		parent.cityCurrent.billboard != b {
		return errors.New("Billboard common terminal lost its actual City+78 ownership")
	}
	return nil
}

func (h *services) retireBillboardCommon(b *cityBillboardRuntime) error {
	if err := h.checkBillboardOwner(b); err != nil {
		return err
	}
	if b.terminalPhase < 15 {
		return errors.New("Billboard base terminal preceded its derived terminal")
	}
	if b.removeFailure != nil {
		return b.removeFailure
	}
	return h.retireEntityCommon(entityCommonTerminalCall{
		cursor: &b.terminalPhase, base: 15,
		model: &b.model, alpha: &b.commonAlpha,
		wrapper: &b.commonWrapper, metadata: &b.metadata,
		unregister: func() error { return h.removeBillboardCommon(b) },
		identity:   interfaceEntityIdentity{billboard: b},
	})
}

func (h *services) removeBillboardCommon(b *cityBillboardRuntime) (err error) {
	if err = h.checkBillboardOwner(b); err != nil {
		return err
	}
	if b.removeFailure != nil {
		return b.removeFailure
	}
	defer func() {
		if err != nil {
			b.removeFailure = err
			b.fail(err)
		}
	}()
	err = unitRetireSelection(&b.fields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(b)
		owner := b.spatialOwner
		if owner == nil {
			owner = h.render.spatial
		}
		if owner == nil || owner != h.render.spatial || h.render.spatialEpoch != h.render.epoch {
			return errors.New("Billboard unregister lost its retained WORLD owner")
		}
		entry := b.spatial
		if entry == nil || entry.Descriptor() != b.fields.Descriptor || entry.Model() != b {
			return errors.New("Billboard unregister lost its own physical descriptor/model")
		}
		if err := owner.Remove(entry); err != nil {
			return err
		}
		if aux := h.render.modelAux; aux != nil {
			_, err := aux.remove(b)
			return err
		}
		return nil
	}, func() error {
		return h.withdrawSelectedEntity(b)
	}, func() error {
		root, err := b.model.borrowRoot()
		if err != nil {
			return err
		}
		return detachUnitSpatialRoot(b.model.tree, root)
	})
	if err == nil && b.fields.Descriptor == nil {
		b.spatial, b.spatialOwner = nil, nil
	}
	return err
}

func (b *cityBillboardRuntime) engineSelectionFields() *presentation.UnitEntityFields {
	if b == nil {
		return nil
	}
	return &b.fields
}

func (b *cityBillboardRuntime) SpatialFlags() uint32 { return b.fields.Flags }
func (b *cityBillboardRuntime) SpatialRootPresent() bool {
	return !b.model.owner.Borrow().IsNull()
}

var _ presentation.EntitySpatialModel = (*cityBillboardRuntime)(nil)
var _ entityAuxModel = (*cityBillboardRuntime)(nil)
