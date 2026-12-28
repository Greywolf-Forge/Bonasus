// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

func setEntityImmediateScale(fields *presentation.UnitEntityFields, value float32,
	base func() (float64, error), current func() (*nap.CurrentTree, int, error),
	alternate *lsystem.DefinitionTransform,
) error {
	if fields == nil {
		return errors.New("immediate entity scale lacks common fields")
	}
	fields.TargetScale, fields.CurrentScale = value, value
	if base == nil {
		return errors.New("immediate entity scale reached unavailable v5C")
	}
	scalar, err := base()
	if err != nil {
		return err
	}
	wide := pc24.Mul(scalar, float64(value))
	if current == nil {
		return errors.New("immediate entity scale reached unavailable model pointer")
	}
	tree, root, err := current()
	if err != nil {
		return err
	}
	if root >= 0 {
		if tree == nil {
			return errors.New("immediate entity scale lost its CURRENT namespace")
		}
		ref, err := tree.AVReference(root)
		if err != nil {
			return err
		}

		if err := ref.StoreMeshUpdateLocalScale(float32(math.Abs(wide))); err != nil {
			return err
		}
	} else if alternate != nil {

		alternate.Scale = float32(wide)
	}
	fields.Flags |= 2
	return nil
}
