// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
)

func (c *cityLSystemRuntime) placeGroundDecoration(frame *cityGroundCall, in cityGroundInputs, art lsystem.ArtRefDefinition) error {
	if err := c.acquireGroundModel(frame, in, art.Target); err != nil {
		return err
	}
	precision := c.library.definition.Geometry.Precision
	anchor, err := lsystem.CityModelAnchor(frame.instance.Transform.Translation, in.world, art.Transform.Translation, precision)
	if err != nil {
		return err
	}

	rotation := frame.instance.Transform.Rotation
	if in.groundScale == nil {
		return errors.New("City Ground lacks its fresh scale caller")
	}
	groundScale, err := in.groundScale()
	if err != nil {
		return err
	}
	group := c.graph.groups[cityLSystemGround].Borrow()
	scale, err := lsystem.CityDecorationScale(art.Transform.Scale, groundScale, precision)
	if err != nil {
		return err
	}
	if in.plotPoint == nil {
		return errors.New("City Ground lacks its fresh SDK plot caller")
	}
	plotPoint, err := in.plotPoint()
	if err != nil {
		return err
	}
	ref := frame.model.Borrow()
	tree, object, err := ref.Resolve()
	if err != nil {
		return err
	}
	local, err := tree.Local(object)
	if err != nil {
		return err
	}
	placed, err := lsystem.ComposeCityModelTransform(local, lsystem.CityModelPlacementInput{
		OwnerRotation: in.world.Rotation, ArtRefRotation: rotation,
		Anchor: anchor, PlotPoint: plotPoint, EffectiveScale: scale,
	}, precision)
	if err != nil {
		return err
	}

	for axis := 0; axis < 3; axis++ {
		if err := ref.StoreMeshUpdateLocalTranslation(axis, placed.Translation[axis]); err != nil {
			return err
		}
	}
	if err := ref.StoreMeshUpdateLocalRotation(placed.Rotation); err != nil {
		return err
	}
	if err := ref.StoreMeshUpdateLocalScale(placed.Scale); err != nil {
		return err
	}

	if _, err := c.graph.tree.AdoptCurrentOwned(frame.clone); err != nil {
		return err
	}
	modelTree, model, err := frame.model.Borrow().Resolve()
	if err != nil {
		return err
	}
	groupTree, parent, err := group.Resolve()
	if err != nil {
		return err
	}
	if groupTree != c.graph.tree || modelTree != groupTree {
		return errors.New("City Ground attachment mixed physical namespaces")
	}
	if err := groupTree.Attach(parent, model, false); err != nil {
		return err
	}

	_, exists, err := modelTree.LocalPropertyReference(model, "NiZBufferProperty")
	if err != nil {
		return err
	}
	if !exists {
		if in.effects == nil {
			return errors.New("City Ground lacks its actual property process")
		}
		frame.property, err = in.effects.NewCurrentProperty("NiZBufferProperty")
		if err != nil {
			return err
		}
		if err := modelTree.AttachPropertyReference(model, frame.property); err != nil {
			return err
		}
		frame.property = nap.CurrentPropertyReference{}
	}

	first, exists, err := modelTree.LocalPropertyReference(model, "NiZBufferProperty")
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("City Ground lost property0B before first write")
	}
	if err := first.MaskFlags(0xffff, 1); err != nil {
		return err
	}
	second, exists, err := modelTree.LocalPropertyReference(model, "NiZBufferProperty")
	if err != nil {
		return err
	}
	if !exists {
		return errors.New("City Ground lost property0B before second write")
	}
	if err := second.MaskFlags(0xfffd, 0); err != nil {
		return err
	}
	if err := frame.model.Clear(); err != nil {
		return err
	}
	frame.clone = nil
	return nil
}
