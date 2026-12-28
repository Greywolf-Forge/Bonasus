//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

func (h *services) removeUnitSpatial(owner *presentation.EntitySpatialOwner, entry *presentation.EntitySpatialEntry, fields *presentation.UnitEntityFields) error {
	if owner == nil {
		owner = h.render.spatial
	}
	if owner == nil || owner != h.render.spatial || h.render.spatialEpoch != h.render.epoch {
		return errors.New("Unit unregister lost its retained WORLD owner")
	}
	if entry == nil || entry.Descriptor() != fields.Descriptor {
		return errors.New("Unit unregister lost its physical descriptor entry")
	}
	if err := owner.Remove(entry); err != nil {
		return err
	}
	return h.removeEntityModelAux(entry)
}

func detachUnitSpatialRoot(tree *nap.CurrentTree, root int) error {
	if root < 0 {
		return nil
	}
	if tree == nil {
		return errors.New("Unit unregister root lost its CURRENT tree")
	}
	parent, err := tree.Parent(root)
	if err != nil || parent < 0 {
		return err
	}
	return tree.Detach(root)
}

func (sub *unitSubRuntime) unregisterSpatial() error {
	h := sub.owner.host
	err := unitRetireSelection(&sub.fields, h.enginePresent, h.done, func() error {
		h.entities.time.removeFirst(sub)
		sub.timeOrdinal = 0
		return h.removeUnitSpatial(sub.spatialOwner, sub.spatial, &sub.fields)
	}, func() error {
		return h.withdrawSelectedEntity(sub)
	}, func() error {
		return detachUnitSpatialRoot(sub.owner.tree, sub.root)
	})
	if err == nil && sub.fields.Descriptor == nil {
		sub.spatial, sub.spatialOwner = nil, nil
	}
	return err
}

func (sub *unitSubRuntime) releaseBodyRoot() error {
	if sub.rootOwner.Borrow().IsNull() && sub.root >= 0 {
		return errors.New("Unit Sub root projection has no actual +0C owner")
	}
	if err := sub.rootOwner.Clear(); err != nil {
		return err
	}

	sub.root, sub.selected, sub.wrapper = -1, -1, -1
	sub.origin, sub.frozen = nil, nil
	sub.sourceReference = nap.AssetRef{}
	sub.modelLight = nap.CurrentEffectProvenance{}
	return nil
}

func unitModelCallerCleanupPending(err error) bool {
	if err == nil {
		return false
	}
	switch cleanup := err.(type) {
	case *nap.CurrentAssetCleanupError:
		return !cleanup.PointerCleanupComplete() || unitModelCallerCleanupPending(cleanup.Unwrap())
	case *nap.CurrentSourceCleanupError:
		return !cleanup.PointerCleanupComplete() || unitModelCallerCleanupPending(cleanup.Unwrap())
	}
	if shadow, ok := err.(*nap.CurrentUnitShadowMaterialCleanupError); ok {
		return shadow == nil || !shadow.CleanupComplete()
	}
	if _, ok := err.(interface{ FinishCleanup() error }); ok {
		return true
	}

	if provider, ok := err.(interface{ As(any) bool }); ok {
		var pending interface{ FinishCleanup() error }
		if provider.As(&pending) {
			return true
		}
	}
	switch cause := err.(type) {
	case interface{ Unwrap() []error }:
		for _, child := range cause.Unwrap() {
			if unitModelCallerCleanupPending(child) {
				return true
			}
		}
	case interface{ Unwrap() error }:
		return unitModelCallerCleanupPending(cause.Unwrap())
	}
	return false
}

func (sub *unitSubRuntime) retireRuntime() error {
	if sub.kfmOutput != nil || sub.actorOutput != nil || sub.modelOutput != nil || !sub.modelArgument.Borrow().IsNull() ||
		!sub.switchLocal.Borrow().IsNull() || unitModelCallerCleanupPending(sub.failed) {
		if traceUnitModelCall {
			sub.traceModelCallerFailure("retire-refusal", sub.failed)
		}
		return errors.Join(sub.failed, &nap.UnsupportedCurrent{Operation: "Unit constructor has unfinished model caller slots; exception unwind is not qualified"})
	}

	if err := sub.releaseUnitTextureOutputs(); err != nil {
		return err
	}

	if err := sub.retireTrail(); err != nil {
		return err
	}
	if err := sub.retireMotionBlur(); err != nil {
		return err
	}
	if err := sub.retireSourceQueueOwner(); err != nil {
		return err
	}
	if err := sub.unregisterSpatial(); err != nil {
		return err
	}
	if sub.shadowOwner.Borrow().IsNull() && sub.shadow >= 0 {
		return errors.New("Unit shadow projection has no actual +C0 owner")
	}
	if err := sub.shadowOwner.Clear(); err != nil {
		return err
	}
	sub.shadow, sub.shadowOrigin = -1, nil
	sub.shadowReference = nap.AssetRef{}
	if err := sub.eraseAnimationAssociation(); err != nil {
		return err
	}
	if err := sub.releaseBodyRoot(); err != nil {
		return err
	}

	if !sub.owner.host.done {
		if err := sub.owner.host.clearHoveredEntityIf(interfaceEntityIdentity{sub: sub}); err != nil {
			return err
		}
	}

	if sub.vm != nil {
		if err := sub.vm.Destroy(); err != nil {
			return err
		}
		sub.vm = nil
	}
	sub.metadata.RetireBuffers()
	return sub.retireAudio()
}
