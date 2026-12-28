// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

func bindEntityModel(tree *nap.CurrentTree, owner, argument *nap.CurrentAVSlot,
	ref nap.CurrentAVReference, prepare bool, metadata *entityModelMetadata,
	call nap.CurrentModelMetadataCall) error {
	if tree == nil || owner == nil || argument == nil || metadata == nil || !argument.Borrow().IsNull() {
		return errors.New("entity model setter lacks its physical slots, namespace or metadata")
	}
	if !ref.IsNull() {
		refTree, _, err := ref.Resolve()
		if err != nil {
			return err
		}
		if refTree != tree {
			return errors.New("entity model argument belongs to another CURRENT namespace")
		}
	}
	if err := argument.Set(ref); err != nil {
		return err
	}
	if err := owner.Set(argument.Borrow()); err != nil {
		return err
	}
	if current := owner.Borrow(); !current.IsNull() {
		root, err := borrowEntityModelRoot(tree, owner)
		if err != nil {
			return err
		}
		if prepare {
			if err := tree.PrepareUnitProperties(root); err != nil {
				return err
			}
			if err := tree.RefreshLightScopes(root); err != nil {
				return err
			}
			if err := tree.UpdateAndParents(root, nap.CurrentUpdate{VisitHidden: true, Controllers: true}); err != nil {
				return err
			}
		}

		walkRoot, err := borrowEntityModelRoot(tree, owner)
		if err != nil {
			return err
		}
		call.Tree, call.WalkRoot = tree, walkRoot
		var lateRootError error
		call.CurrentRoot = func() int {
			root, err := borrowEntityModelRoot(tree, owner)
			if err != nil && lateRootError == nil {
				lateRootError = err
			}
			return root
		}
		err = metadata.completeModelMetadata(call)
		if lateRootError != nil {
			return lateRootError
		}
		if err != nil {
			return err
		}
	}
	if err := argument.Clear(); err != nil {
		return err
	}
	return nil
}

func borrowEntityModelRoot(tree *nap.CurrentTree, owner *nap.CurrentAVSlot) (int, error) {
	if owner == nil {
		return -1, errors.New("entity model lacks its owning slot")
	}
	ref := owner.Borrow()
	if ref.IsNull() {
		return -1, nil
	}
	refTree, root, err := ref.Resolve()
	if err != nil {
		return -1, err
	}
	if refTree != tree {
		return -1, errors.New("entity model owner moved outside its CURRENT namespace")
	}
	return root, nil
}
