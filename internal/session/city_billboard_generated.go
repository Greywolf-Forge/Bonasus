//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

type cityBillboardGeneratedCall struct {
	billboard, transform int
	complete             bool
}

func (b *cityBillboardRuntime) buildGeneratedDisplay(modelScale float32) error {
	if b == nil || !b.setupEntered || b.model.tree == nil {
		return errors.New("Billboard generated display lacks its reached common owner")
	}
	if b.failure != nil {
		return b.failure
	}
	if b.generatedCall != nil {
		return errors.New("Billboard generated display constructor already entered")
	}
	b.generatedCall = &cityBillboardGeneratedCall{billboard: -1, transform: -1}
	tree := b.model.tree
	object, err := tree.NewBillboardNode("")
	b.generatedCall.billboard = object
	if err != nil {
		return b.fail(err)
	}
	ref, err := tree.AVReference(object)
	if err != nil {
		return b.fail(err)
	}

	if err = b.billboard.Set(ref); err != nil {
		return b.fail(err)
	}
	owner, object, err := b.billboard.Borrow().Resolve()
	if err != nil {
		return b.fail(err)
	}
	if err = owner.MaskBillboardMode(object, 0xfffa, 2); err != nil {
		return b.fail(err)
	}

	owner, object, err = b.billboard.Borrow().Resolve()
	if err != nil {
		return b.fail(err)
	}
	if err = owner.PrepareUnitProperties(object); err != nil {
		return b.fail(err)
	}

	object = tree.NewNode("")
	b.generatedCall.transform = object
	ref, err = tree.AVReference(object)
	if err != nil {
		return b.fail(err)
	}
	if err = b.transform.Set(ref); err != nil {
		return b.fail(err)
	}

	if err = b.transform.Borrow().StoreMeshUpdateLocalRotation([9]float32{1, 0, 0, 0, 0, -1, 0, 1, 0}); err != nil {
		return b.fail(err)
	}

	if err = b.artwork.Borrow().StoreMeshUpdateLocalScale(modelScale); err != nil {
		return b.fail(err)
	}

	billboard := b.billboard.Borrow()
	for axis, value := range [3]float32{0, 0, presentation.CityBarOffset} {
		if err = billboard.StoreMeshUpdateLocalTranslation(axis, value); err != nil {
			return b.fail(err)
		}
	}
	b.generatedCall.complete = true
	return nil
}
