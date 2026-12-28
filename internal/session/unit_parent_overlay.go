// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type unitParentOverlay struct {
	origin *nap.CurrentImport
	root   int
	source string
	owner  nap.CurrentAVSlot
}

type unitParentOverlayCall struct {
	output  *nap.CurrentAsset
	failure error
}

func (call *unitParentOverlayCall) pending() bool {
	var cleanup interface{ FinishCleanup() error }
	return call.output != nil || errors.As(call.failure, &cleanup)
}

func createUnitParentOverlay(tree *nap.CurrentTree, slot **unitParentOverlay, call *unitParentOverlayCall, acquire func() (*nap.CurrentAsset, error), light func(int) error) (err error) {
	if tree == nil || slot == nil {
		return errors.New("Parent overlay lacks its physical owner")
	}
	if *slot != nil {
		return nil
	}
	if call == nil || acquire == nil {
		return errors.New("Parent overlay lacks its reached acquisition")
	}
	if call.pending() {
		return errors.New("Parent overlay constructor has an unfinished acquired output")
	}
	call.failure = nil
	defer func() {
		if err != nil {
			call.failure = err
		}
	}()
	asset, err := acquire()
	call.output = asset
	if err != nil {
		return err
	}
	if asset == nil || asset.Origin == nil {
		return errors.New("Parent overlay acquisition returned no physical root")
	}
	origin := asset.Origin
	if err = origin.Tree().SetControllerCycle(origin.Root(), 0); err != nil {
		return err
	}
	origin, err = tree.AdoptCurrent(origin)
	if err != nil {
		return err
	}
	overlay := &unitParentOverlay{origin: origin, root: tree.NewNode(""), source: asset.Path}
	ref, err := tree.AVReference(overlay.root)
	if err != nil {
		return err
	}

	err = overlay.owner.Set(ref)
	if overlay.owner.Borrow() == ref {
		*slot = overlay
	}
	if err != nil {
		return err
	}
	if err = tree.Attach(overlay.root, origin.Root(), false); err != nil {
		return err
	}
	if light == nil {
		return &nap.UnsupportedCurrent{Operation: "unit overlay has no light source"}
	}
	if err = light(overlay.root); err != nil {
		return err
	}
	if err = tree.RefreshLightScopes(overlay.root); err != nil {
		return err
	}
	if err = tree.PrepareUnitProperties(overlay.root); err != nil {
		return err
	}
	if err = tree.RefreshLightScopes(overlay.root); err != nil {
		return err
	}
	if err = tree.Update(overlay.root, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true}); err != nil {
		return err
	}

	if err = asset.ReleaseRoot(); err != nil {
		return err
	}
	call.output = nil
	return nil
}

func poseUnitParentOverlay(tree *nap.CurrentTree, parent int, overlay *unitParentOverlay, at float32) error {
	if overlay == nil {
		return nil
	}
	if tree == nil || overlay.origin == nil || overlay.origin.Tree() != tree {
		return errors.New("Parent overlay belongs to another CURRENT tree")
	}
	source, err := tree.Local(parent)
	if err != nil {
		return err
	}
	local, err := tree.Local(overlay.root)
	if err != nil {
		return err
	}
	local.Translation = source.Translation
	if err = tree.SetLocal(overlay.root, local); err != nil {
		return err
	}
	return tree.Update(overlay.root, nap.CurrentUpdate{Time: at, VisitHidden: true, Controllers: true})
}

func retireUnitParentOverlay(slot **unitParentOverlay) error {
	if slot == nil {
		return errors.New("Parent overlay retirement lacks its slot")
	}
	owner := *slot
	if owner == nil {
		return nil
	}
	if owner.owner.Borrow().IsNull() {
		return errors.New("Parent overlay has no physical owning slot")
	}
	if err := owner.owner.Clear(); err != nil {
		return err
	}
	*slot = nil
	return nil
}
