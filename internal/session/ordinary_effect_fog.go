// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func attachOrdinaryEffectFog(model *ordinaryEffectModel, borrow func() (nap.CurrentEffectReference, error)) error {
	if model == nil || model.tree == nil {
		return errors.New("effect: fog update has no model")
	}
	return attachEntityModelFog(model.tree, model.root, borrow)
}

func attachEntityModelFog(tree *nap.CurrentTree, root int, borrow func() (nap.CurrentEffectReference, error)) error {
	if tree == nil {
		return errors.New("effect: fog update has no scene")
	}
	found, err := tree.FindEffectReferenceByName(root, "FOWEffect")
	if err != nil || found != (nap.CurrentEffectReference{}) {
		return err
	}
	if borrow == nil {
		return &nap.UnsupportedCurrent{Operation: "effect: terrain fog is unavailable"}
	}
	ref, err := borrow()
	if err != nil {
		return err
	}
	if err := tree.AttachEffectReference(root, ref); err != nil {
		return err
	}
	ref, err = borrow()
	if err != nil {
		return err
	}
	effectTree, object, err := ref.Resolve()
	if err != nil {
		return err
	}
	if err := effectTree.Update(object, nap.CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
		return err
	}
	if root < 0 {
		return nil
	}
	if err := tree.PrepareUnitProperties(root); err != nil {
		return err
	}
	if err := tree.RefreshLightScopes(root); err != nil {
		return err
	}
	return tree.Update(root, nap.CurrentUpdate{VisitHidden: true, Controllers: true})
}
