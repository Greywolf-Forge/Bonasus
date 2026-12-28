//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (h *services) finishCityBillboardSetup(p gamecore.Provider, b *cityBillboardRuntime) error {
	if h == nil || b == nil || !b.setupEntered || b.textCall == nil || b.model.tree == nil {
		return errors.New("City Billboard Setup suffix lacks its reached caller")
	}
	if err := b.refreshTextures(true,
		func() (bool, error) { return h.cityBillboardStarCity(p, b.sdkCity) },
		func(tag string) (string, error) { return h.currentInterfaceArtPath(p, tag) },
		h.graphicsAssets); err != nil {
		return err
	}
	if err := b.attachTextAV(b.model.owner.Borrow(), b.transform.Borrow(), false); err != nil {
		return err
	}
	if err := b.attachTextAV(b.transform.Borrow(), b.billboard.Borrow(), false); err != nil {
		return err
	}
	root, err := b.model.borrowRoot()
	if err != nil {
		return err
	}
	if err = b.model.tree.RefreshLightScopes(root); err != nil {
		return err
	}
	root, err = b.model.borrowRoot()
	if err != nil {
		return err
	}
	if err = b.model.tree.PrepareUnitProperties(root); err != nil {
		return err
	}
	if err = b.model.owner.Borrow().Update(0, true); err != nil {
		return err
	}
	if err = h.registerCityBillboard(p, b); err != nil {
		return err
	}
	if err = maskCityBillboardProperties(b.billboard.Borrow()); err != nil {
		return err
	}

	if b.meterColors == nil {
		return errors.New("City Billboard Setup lost its temporary color vector")
	}
	b.meterColors.close()
	b.meterColors = nil
	return b.model.releaseConstructorLocal()
}

func billboardSpatialRadius(plotSize func() (float32, error)) (float32, error) {
	if plotSize == nil {
		return 0, errors.New("Billboard vA8 lacks PLOT_SIZE")
	}
	size, err := plotSize()
	if err != nil {
		return 0, err
	}
	return float32(pc24.Mul(float64(size), 1.25)), nil
}

func (b *cityBillboardRuntime) spatialLocal() (lsystem.DefinitionTransform, error) {
	root, err := b.model.borrowRoot()
	if err != nil {
		return lsystem.DefinitionTransform{}, err
	}

	return entitySpatialLocal(b.model.tree, root, nil)
}

func (b *cityBillboardRuntime) spatialCenter() ([3]float32, error) {
	local, err := b.spatialLocal()
	if err != nil {
		return [3]float32{}, err
	}
	z := pc24.Add(float64(local.Translation[2]), 1)
	y := pc24.Add(float64(local.Translation[1]), 1)
	x := pc24.Add(float64(local.Translation[0]), 1)
	return [3]float32{float32(x), float32(y), float32(z)}, nil
}

func (h *services) registerCityBillboard(p gamecore.Provider, b *cityBillboardRuntime) error {
	if h == nil || b == nil || !b.constructed || b.retired || b.model.tree == nil {
		return errors.New("Billboard registration lacks its physical child")
	}
	if b.failure != nil {
		return b.failure
	}
	entry, err := newEntitySpatialDescriptor(b, &b.fields)
	if err != nil {
		return err
	}
	b.spatial = entry
	root, err := b.model.borrowRoot()
	if err != nil {
		return err
	}
	if err = initializeEntitySpatialDescriptorWithLocal(b.model.tree, root, &b.fields,
		func() (float32, error) { return detailFloat(p, "EFFECT_DEFAULT_SIZE") },
		func() (float32, error) {
			return billboardSpatialRadius(func() (float32, error) { return h.cityPlotSizeNow(p) })
		}, b.spatialCenter, b.spatialLocal); err != nil {
		return err
	}
	_, b.spatialOwner, err = h.registerEngineEntity(entry, 2)
	return err
}

func maskCityBillboardProperties(ref nap.CurrentAVReference) error {
	for _, row := range []struct {
		kind      uint32
		keep, set uint16
	}{{11, 0xfffc, 0}, {0, 0xffff, 0x2000}} {
		first, err := ref.LocalPropertyTypeReference(row.kind)
		if err != nil {
			return err
		}
		if !first.IsNull() {

			actual, err := ref.LocalPropertyTypeReference(row.kind)
			if err != nil {
				return err
			}
			if err = actual.MaskFlags(row.keep, row.set); err != nil {
				return err
			}
		}
	}
	tree, object, err := ref.Resolve()
	if err != nil {
		return err
	}
	if !tree.IsNode(object) {
		return nil
	}
	for slot := 0; ; slot++ {
		tree, object, err = ref.Resolve()
		if err != nil {
			return err
		}
		count, err := tree.ChildSlotCount(object)
		if err != nil {
			return err
		}
		if slot >= count {
			return nil
		}
		child, err := tree.Child(object, slot)
		if err != nil {
			return err
		}
		if child < 0 {
			continue
		}
		borrow, err := tree.AVReference(child)
		if err != nil {
			return err
		}
		if err = maskCityBillboardProperties(borrow); err != nil {
			return err
		}
	}
}
