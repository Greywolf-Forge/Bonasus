//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

/*
#include "entity_spatial_world.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/presentation"
)

func (h *services) startEntitySpatial(p gamecore.Provider) error {
	if !h.render.live {
		return errors.New("spatial WORLD construction requires its actual renderer owner")
	}
	if h.render.spatial != nil {
		if h.render.spatialEpoch != h.render.epoch {
			return errors.New("previous spatial WORLD was not retired")
		}
		return nil
	}
	var inputs C.x5_entity_spatial_map
	var failure C.x5_failure
	if C.x5_entity_spatial_map_v1(p.Handle, p.Base, &inputs, &failure) == 0 {
		return errors.New(C.GoString(&failure.text[0]))
	}
	if err := Check(p); err != nil {
		return err
	}
	if err := h.installEntitySpatial(uint32(inputs.width), uint32(inputs.height), float32(inputs.plot_size)); err != nil {
		return err
	}
	return nil
}

func (h *services) installEntitySpatial(width, height uint32, plotSize float32) error {
	if !h.render.live || h.render.spatial != nil {
		return errors.New("spatial WORLD construction lost its empty live owner")
	}
	config, err := presentation.EntitySpatialMapConfig(width, height, plotSize)
	if err != nil {
		return err
	}
	owner, err := presentation.NewEntitySpatialOwner(config)
	if err != nil {
		return err
	}
	h.render.spatial, h.render.spatialEpoch = owner, h.render.epoch
	return nil
}

func (h *services) currentEntitySpatial() (*presentation.EntitySpatialOwner, error) {
	if h == nil || h.done {
		return nil, errors.New("spatial receiver is outside its constructed WORLD lifetime")
	}
	return h.borrowEntitySpatialForObservation()
}

func (h *services) borrowEntitySpatialForObservation() (*presentation.EntitySpatialOwner, error) {
	if h == nil || h.shuttingDown || !h.render.live || h.render.spatial == nil || h.render.spatialEpoch != h.render.epoch {
		return nil, errors.New("spatial receiver is outside its constructed WORLD lifetime")
	}
	return h.render.spatial, nil
}

func (h *services) finishEntitySpatial() error {
	if err := h.render.modelAux.retire(); err != nil {
		return err
	}
	h.render.modelAux = nil
	h.render.spatial, h.render.spatialEpoch = nil, 0
	return nil
}

func (h *services) registerEngineEntity(entry *presentation.EntitySpatialEntry, mask uint32) (timeOrdinal uint64, owner *presentation.EntitySpatialOwner, err error) {
	if h == nil || entry == nil {
		return 0, nil, errors.New("Engine registration lacks its physical owner/entry")
	}
	if mask&1 != 0 {
		timeOrdinal, err = h.entities.registerEntityTime(entry.Model())
		if err != nil {
			return timeOrdinal, owner, err
		}
	}
	if mask&2 != 0 {
		owner, err = h.currentEntitySpatial()
		if err != nil {
			return timeOrdinal, owner, err
		}
		if err = owner.RegisterSpatial(entry); err != nil {
			return timeOrdinal, owner, err
		}
	}
	if h.render.modelAux != nil {
		err = h.registerEntityModelAux(entry)
	}
	return timeOrdinal, owner, err
}

func (h *services) registerEntitySpatial(entry *presentation.EntitySpatialEntry) (*presentation.EntitySpatialOwner, error) {
	_, owner, err := h.registerEngineEntity(entry, 2)
	return owner, err
}
