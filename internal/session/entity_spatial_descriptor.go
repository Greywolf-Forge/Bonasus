//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/presentation"
)

func (sub *unitSubRuntime) registerSpatial(call unitSubCall) error {
	var err error
	sub.spatial, err = newEntitySpatialDescriptor(sub, &sub.fields)
	if err != nil {
		return err
	}
	if err = initializeEntitySpatialDescriptor(sub.owner.tree, sub.root, &sub.local, &sub.fields, func() (float32, error) {
		return detailFloat(call.queries.provider, "EFFECT_DEFAULT_SIZE")
	}); err != nil {
		return err
	}
	sub.timeOrdinal, sub.spatialOwner, err = call.queries.host.registerEngineEntity(sub.spatial, 3)
	return err
}

func (sub *unitSubRuntime) describe(call unitSubCall) error {
	if err := updateEntitySpatialDescriptor(sub.owner.tree, sub.root, &sub.local, &sub.fields, func() (float32, error) {
		return detailFloat(call.queries.provider, "EFFECT_DEFAULT_SIZE")
	}); err != nil {
		return err
	}
	owner, err := currentUnitSpatialOwner(call.queries.host, sub.spatialOwner)
	if err != nil {
		return err
	}
	if sub.spatial == nil || sub.spatial.Descriptor() != sub.fields.Descriptor {
		return errors.New("Unit spatial refresh lost its physical entry/header identity")
	}
	return owner.RegisterSpatial(sub.spatial)
}

func relocateEntitySpatial(h *services, owner *presentation.EntitySpatialOwner, entry *presentation.EntitySpatialEntry, fields *presentation.UnitEntityFields, point [3]float32) error {
	if fields.Descriptor == nil {
		return nil
	}
	center := [3]float32{point[0], point[1], unitSubAdd(point[2], fields.HeightOffset)}
	current, err := currentUnitSpatialOwner(h, owner)
	if err != nil {
		return err
	}
	if entry == nil || entry.Descriptor() != fields.Descriptor {
		return errors.New("Unit position lost its physical spatial entry/header identity")
	}
	return current.Relocate(entry, center)
}
