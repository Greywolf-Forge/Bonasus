//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (b *cityBillboardRuntime) newTextProperty(assets *nap.CurrentAssets, kind string, flags uint16) error {
	if assets == nil {
		return errors.New("City text property lacks its existing process")
	}
	process, err := assets.SourceTexturePolicyOwner()
	if err != nil {
		return err
	}
	if err = b.model.tree.RequireProcess(process); err != nil {
		return err
	}
	b.textCall.property, err = process.NewCurrentProperty(kind)
	if err != nil {
		return err
	}
	if err = b.textCall.property.MaskFlags(0, flags); err != nil {
		return err
	}
	if kind == "NiAlphaProperty" {
		alpha, err := b.textCall.property.Alpha()
		if err != nil {
			return err
		}
		alpha.Threshold = 0
	}
	return nil
}

func (b *cityBillboardRuntime) attachTextProperty(target nap.CurrentAVReference) error {
	tree, object, err := target.Resolve()
	if err != nil {
		return err
	}
	if tree != b.model.tree {
		return errors.New("City text property target left its physical namespace")
	}
	return tree.AttachPropertyReference(object, b.textCall.property)
}

func (b *cityBillboardRuntime) attachTextAV(parent, child nap.CurrentAVReference, firstFree bool) error {
	tree, object, err := parent.Resolve()
	if err != nil {
		return err
	}
	childTree, childObject, err := child.Resolve()
	if err != nil {
		return err
	}
	if tree != b.model.tree || childTree != tree {
		return errors.New("City text attachment mixed physical namespaces")
	}
	return tree.Attach(object, childObject, firstFree)
}

func (b *cityBillboardRuntime) attachBitmapText(text *gfc.FFontText) error {
	root, err := text.Root()
	if err != nil {
		return err
	}
	return b.attachTextAV(b.artwork.Borrow(), root, false)
}

func (b *cityBillboardRuntime) finishTextGraph(assets *nap.CurrentAssets) error {
	progress := b.markers[presentation.CityProgressRoot]
	for axis := 0; axis < 3; axis++ {
		if err := progress.StoreMeshUpdateLocalTranslation(axis, 0); err != nil {
			return err
		}
	}
	if err := b.newTextProperty(assets, "NiAlphaProperty", 0x00ec); err != nil {
		return err
	}
	if err := b.attachTextProperty(b.billboard.Borrow()); err != nil {
		return err
	}
	if err := b.newTextProperty(assets, "NiZBufferProperty", 0x000f); err != nil {
		return err
	}
	if err := b.attachTextProperty(b.billboard.Borrow()); err != nil {
		return err
	}
	if err := b.attachTextAV(b.billboard.Borrow(), b.artwork.Borrow(), false); err != nil {
		return err
	}

	if err := b.attachBitmapText(b.nameText); err != nil {
		return err
	}
	if err := b.attachBitmapText(b.populationText); err != nil {
		return err
	}
	if err := b.attachBitmapText(b.productionText); err != nil {
		return err
	}
	if err := b.attachBitmapText(b.iconsText); err != nil {
		return err
	}
	production, err := b.model.tree.AVReference(b.production.physical.Container())
	if err != nil {
		return err
	}
	if err = b.attachTextAV(progress, production, true); err != nil {
		return err
	}
	food, err := b.model.tree.AVReference(b.food.physical.Container())
	if err != nil {
		return err
	}
	if err = b.attachTextAV(progress, food, true); err != nil {
		return err
	}
	tree, glow, err := b.glow.Borrow().Resolve()
	if err != nil {
		return err
	}
	if err = tree.Hide(glow, true); err != nil {
		return err
	}
	return nil
}
