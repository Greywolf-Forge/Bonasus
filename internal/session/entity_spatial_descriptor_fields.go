// SPDX-License-Identifier: MIT
package session

import (
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
	"errors"
)

func newEntitySpatialDescriptor(model presentation.EntitySpatialModel, fields *presentation.UnitEntityFields) (*presentation.EntitySpatialEntry, error) {
	if fields.Descriptor != nil {
		return nil, errors.New("Unit constructor would replace a retained spatial descriptor")
	}

	fields.Descriptor = &presentation.UnitSpatialDescriptor{}
	return presentation.NewEntitySpatialEntry(model, fields.Descriptor)
}

func entitySpatialLocal(tree *nap.CurrentTree, root int, cold *lsystem.DefinitionTransform) (lsystem.DefinitionTransform, error) {
	if root >= 0 {
		return tree.Local(root)
	}
	if cold == nil {
		return lsystem.DefinitionTransform{}, errors.New("Unit spatial descriptor has neither root Local nor physical +70")
	}
	return *cold, nil
}

func updateEntitySpatialDescriptor(tree *nap.CurrentTree, root int, cold *lsystem.DefinitionTransform, fields *presentation.UnitEntityFields, defaultSize func() (float32, error)) error {
	return updateEntitySpatialDescriptorWith(tree, root, cold, fields, defaultSize, func() (float32, error) {
		if root < 0 {
			return 0, nil
		}
		bound, err := tree.Bound(root)
		return bound.Radius, err
	}, func() ([3]float32, error) {
		if root < 0 {
			return [3]float32{}, nil
		}
		bound, err := tree.Bound(root)
		return bound.Center, err
	})
}

func updateEntitySpatialDescriptorWith(tree *nap.CurrentTree, root int, cold *lsystem.DefinitionTransform, fields *presentation.UnitEntityFields, defaultSize func() (float32, error), readRadius func() (float32, error), readCenter func() ([3]float32, error)) error {
	return updateEntitySpatialDescriptorWithLocal(fields, defaultSize, readRadius, readCenter, func() (lsystem.DefinitionTransform, error) {
		return entitySpatialLocal(tree, root, cold)
	})
}

func updateEntitySpatialDescriptorWithLocal(fields *presentation.UnitEntityFields, defaultSize func() (float32, error), readRadius func() (float32, error), readCenter func() ([3]float32, error), readLocal func() (lsystem.DefinitionTransform, error)) error {
	if readRadius == nil {
		return errors.New("spatial descriptor lacks its actual vA8 receiver")
	}
	radius, err := readRadius()
	if err != nil {
		return err
	}
	if readCenter == nil {
		return errors.New("spatial descriptor lacks its actual vAC receiver")
	}
	center, err := readCenter()
	if err != nil {
		return err
	}
	if readLocal == nil {
		return errors.New("spatial descriptor lacks its reached Local receiver")
	}
	local, err := readLocal()
	if err != nil {
		return err
	}
	fields.HeightOffset = float32(pc24.Sub(float64(center[2]), float64(local.Translation[2])))
	if radius < 1 {
		if defaultSize == nil {
			return errors.New("spatial descriptor reached missing actual default-size getter")
		}
		radius, err = defaultSize()
		if err != nil {
			return err
		}
		local, err = readLocal()
		if err != nil {
			return err
		}
		center = local.Translation
	}
	descriptor := fields.Descriptor
	if descriptor == nil {
		return errors.New("Unit spatial refresh reached missing physical descriptor")
	}
	descriptor.Center[0], descriptor.Center[1] = center[0], center[1]
	descriptor.Radius = radius
	descriptor.Center[2] = center[2]
	if !effectFinite(radius) || !effectFinite(center[0]) || !effectFinite(center[1]) || !effectFinite(center[2]) {
		return errors.New("Unit spatial descriptor stores left the finite source domain")
	}
	return nil
}

func initializeEntitySpatialDescriptor(tree *nap.CurrentTree, root int, cold *lsystem.DefinitionTransform, fields *presentation.UnitEntityFields, defaultSize func() (float32, error)) error {
	if root >= 0 {
		if err := tree.Update(root, nap.CurrentUpdate{Controllers: true, VisitHidden: true}); err != nil {
			return err
		}
	}
	fields.FinishUpdate()
	return updateEntitySpatialDescriptor(tree, root, cold, fields, defaultSize)
}

func initializeEntitySpatialDescriptorWith(tree *nap.CurrentTree, root int, cold *lsystem.DefinitionTransform, fields *presentation.UnitEntityFields, defaultSize func() (float32, error), radius func() (float32, error), center func() ([3]float32, error)) error {
	return initializeEntitySpatialDescriptorWithLocal(tree, root, fields, defaultSize, radius, center, func() (lsystem.DefinitionTransform, error) {
		return entitySpatialLocal(tree, root, cold)
	})
}

func initializeEntitySpatialDescriptorWithLocal(tree *nap.CurrentTree, root int, fields *presentation.UnitEntityFields, defaultSize func() (float32, error), radius func() (float32, error), center func() ([3]float32, error), readLocal func() (lsystem.DefinitionTransform, error)) error {
	if root >= 0 {
		if err := tree.Update(root, nap.CurrentUpdate{Controllers: true, VisitHidden: true}); err != nil {
			return err
		}
	}
	fields.FinishUpdate()
	return updateEntitySpatialDescriptorWithLocal(fields, defaultSize, radius, center, readLocal)
}
