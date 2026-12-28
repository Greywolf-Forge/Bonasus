// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/presentation"
)

type unitParentOverlaySlot uint32

const (
	unitParentOverlay8C unitParentOverlaySlot = 0x8c
	unitParentOverlay90 unitParentOverlaySlot = 0x90
)

func updateUnitParentCommonModel(tree *nap.CurrentTree, root int, fields *presentation.UnitEntityFields, world func(int, nap.CurrentUpdate) error) error {
	if root < 0 {
		return nil
	}
	if tree == nil || fields == nil {
		return errors.New("Parent model prefix lacks its physical CURRENT/fields")
	}
	local, err := tree.Local(root)
	if err != nil {
		return err
	}
	changed, scaleErr := fields.ModelScale(&local, 1)
	if changed {

		scaleErr = errors.Join(scaleErr, tree.SetLocal(root, local))
	}
	if scaleErr != nil {
		return scaleErr
	}
	if fields.Flags&6 != 0 {

		if world == nil {
			return &nap.UnsupportedCurrent{Operation: "unit model lost the health child"}
		}
		return world(root, nap.CurrentUpdate{Time: fields.PoseTime, VisitHidden: true, Controllers: true})
	}
	return nil
}

func updateUnitParentPose(tree *nap.CurrentTree, root int, fields *presentation.UnitEntityFields, world func(int, nap.CurrentUpdate) error, overlay func(unitParentOverlaySlot) error) error {
	if err := updateUnitParentCommonModel(tree, root, fields, world); err != nil {
		return err
	}
	if overlay == nil {
		return &nap.UnsupportedCurrent{Operation: "unit overlay handler is unavailable"}
	}
	if err := overlay(unitParentOverlay8C); err != nil {
		return err
	}
	return overlay(unitParentOverlay90)
}

type unitParentDrawPrefix struct {
	position [3]float32
	scale    float32
}

func readUnitParentDrawPrefix(tree *nap.CurrentTree, root int, scale func() (float32, error)) (out unitParentDrawPrefix, err error) {
	if root < 0 {

		return out, &nap.UnsupportedCurrent{Operation: "unit position handler is unavailable"}
	}
	if tree == nil {
		return out, errors.New("unit model has no active scene")
	}
	local, err := tree.Local(root)
	if err != nil {
		return out, err
	}
	out.position = local.Translation
	if scale == nil {
		return out, &nap.UnsupportedCurrent{Operation: "health billboard scale interpolation is unavailable"}
	}
	out.scale, err = scale()
	return out, err
}
