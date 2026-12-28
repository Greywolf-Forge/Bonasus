//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/lsystem"
)

func (sub *unitSubRuntime) applyModelScale(local *lsystem.DefinitionTransform, base float64) error {

	d := sub.fields.Descriptor
	moved := d != nil && (d.Center[0] != local.Translation[0] || d.Center[1] != local.Translation[1])
	changed, scaleErr := sub.fields.ModelScale(local, base)
	if changed {
		scaleErr = errors.Join(scaleErr, sub.owner.tree.SetLocal(sub.root, *local))
	}
	if changed && moved && scaleErr == nil && sub.spatial != nil {
		owner, err := currentUnitSpatialOwner(sub.owner.host, sub.spatialOwner)
		if err != nil {
			return err
		}
		return owner.RegisterSpatial(sub.spatial)
	}
	return scaleErr
}
