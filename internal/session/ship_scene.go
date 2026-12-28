//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
)

type shipScene struct {
	actor   *presentation.ShipActor
	camera  int32
	elapsed float32
}

func (h *services) openShip(handle uint64, p gamecore.Provider, player int32, ship *gfc.SpaceShip) error {
	if h.shipActors == nil {
		h.shipActors = make(map[uint64]*shipScene)
	}
	if h.shipActors[handle] != nil {
		return errors.New("duplicate spaceship screen owner")
	}
	actor, err := presentation.NewShipActor(h.graphicsAssets, ship.File, ship.Root)
	scene := &shipScene{actor: actor, camera: ship.CameraEvent}
	if actor != nil {
		h.shipActors[handle] = scene
	}
	if err != nil {
		return err
	}
	if err = actor.Camera(scene.camera); err != nil {
		return err
	}
	if err = actor.Advance(0, 0, 1); err != nil {
		return err
	}
	if err = scene.bindTeam(h, p, player, ship.Launched); err != nil {
		return err
	}

	for range 10 {
		if err = scene.update(ship, .1); err != nil {
			return err
		}
	}
	ship.Pose, err = actor.Snapshot()
	return err
}

func (s *shipScene) bindTeam(h *services, p gamecore.Provider, player int32, launched bool) error {
	smoke := int32(12)
	if launched {
		smoke = 13
	}
	_, tracks, err := h.launchInventory(p, player, smoke, 101)
	if err != nil {
		return err
	}
	for _, tr := range tracks {
		if err = s.actor.Activate(tr.Event, tr.Priority); err != nil {
			return err
		}
	}
	return nil
}

func (s *shipScene) update(ship *gfc.SpaceShip, delta float32) error {
	if s.camera != ship.CameraEvent {
		if err := s.actor.Camera(ship.CameraEvent); err != nil {
			return err
		}
		s.camera = ship.CameraEvent
	}
	if err := s.actor.Preview(ship.PreviewEvent, ship.Part); err != nil {
		return err
	}
	s.elapsed += delta
	return s.actor.Advance(s.elapsed, delta, ship.Speed)
}

func (s SpaceShipSource) Retire(handle uint64) error {
	h, err := postMenuOwner(s.Provider)
	if err != nil {
		return err
	}
	return h.closeShip(handle)
}

func (h *services) closeShip(handle uint64) error {
	if scene := h.shipActors[handle]; scene != nil {
		if err := scene.actor.Close(); err != nil {
			return err
		}
		delete(h.shipActors, handle)
	}
	return nil
}

func (h *services) closeShipActors() error {
	for handle := range h.shipActors {
		if err := h.closeShip(handle); err != nil {
			return err
		}
	}
	return nil
}
