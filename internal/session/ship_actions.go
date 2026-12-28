//go:build bts319 && linux && amd64 && cgo

package session

/*
#include "ship_actions.h"
*/
import "C"

import (
	"errors"

	"bonasusx5/internal/gamecore"
	"bonasusx5/internal/gfc"
)

type SpaceShipSource struct{ Provider gamecore.Provider }

func (s SpaceShipSource) call(op C.int, id, index, value int32) (int32, error) {
	p := s.Provider
	if _, e := postMenuOwner(p); e != nil {
		return 0, e
	}
	var v C.int32_t
	var fail C.x5_failure
	if C.x5_ship_action_v1(p.Handle, p.Base, op, C.int32_t(id), C.int32_t(index), C.int32_t(value), &v, &fail) == 0 {
		return 0, errors.New(C.GoString(&fail.text[0]))
	}
	return int32(v), Check(p)
}

func (s SpaceShipSource) rows() (*services, error) {
	h, e := postMenuOwner(s.Provider)
	if e != nil {
		return nil, e
	}
	n, e := s.call(C.X5_SHIP_CATALOG, 0, 0, 0)
	if e != nil {
		return nil, e
	}
	if e = h.loadShipRows(s.Provider, C.int(n)); e != nil {
		return nil, e
	}
	return h, nil
}
func (h *services) shipEvent(kind, project, part, art int32) int32 {
	return h.shipRows[h.shipRowIndex(spaceShipKey{kind, project, part, art})].event
}

func (s SpaceShipSource) Open(handle uint64, project int32) (gfc.SpaceShip, error) {
	ship := gfc.SpaceShip{Project: project, Zoom: -1, PreviewEvent: -1}
	h, e := s.rows()
	if e != nil {
		return ship, e
	}
	if project != -1 {
		ship.Part, e = s.call(C.X5_SHIP_FINISHED_PART, project, 0, 0)
		if e != nil {
			return ship, e
		}
	}
	row := h.shipRows[h.shipRowIndex(spaceShipKey{1, -1, -1, -1})]
	if row.file == "" {
		return ship, errors.New("active ship has no scene file")
	}
	ship.File, ship.Root, ship.CameraEvent = row.file, row.node, row.event
	launched, e := s.call(C.X5_SHIP_LAUNCHED, 0, 0, 0)
	if e != nil {
		return ship, e
	}
	ship.Launched = launched != 0
	if ship.Launched {
		ship.CameraEvent = h.shipEvent(4, -1, -1, -1)
	}
	ship.Speed = 1
	if e = s.preview(&ship, h); e != nil {
		return ship, e
	}
	if h.render.live {
		player, e := s.call(C.X5_SHIP_ACTIVE_PLAYER, 0, 0, 0)
		if e != nil {
			return ship, e
		}
		if e = h.openShip(handle, s.Provider, player, &ship); e != nil {
			return ship, e
		}
	}
	return ship, nil
}

func (s SpaceShipSource) preview(ship *gfc.SpaceShip, h *services) error {
	if ship.Project == -1 {
		ship.PreviewEvent = -1
		return nil
	}
	art, e := s.call(C.X5_SHIP_DEFAULT, ship.Project, 0, 0)
	if e != nil {
		return e
	}
	ship.PreviewEvent = h.shipEvent(8, ship.Project, ship.Part, art)
	return nil
}

func (h *services) shipVariants(project int32) int32 {
	var n int32
	for _, row := range h.shipRows {
		k := row.key
		if k.kind == 10 && k.project == project && k.part == 0 {
			n++
		}
	}
	return n
}
func (s SpaceShipSource) CanChange(project int32) (bool, error) {
	h, e := s.rows()
	if e != nil || h.shipVariants(project) <= 1 {
		return false, e
	}
	maxed, e := s.call(C.X5_SHIP_MAXED, project, 0, 0)
	return e == nil && maxed == 0, e
}
func (s SpaceShipSource) Change(ship *gfc.SpaceShip, project int32) error {
	h, e := s.rows()
	if e != nil {
		return e
	}
	n := h.shipVariants(project)
	if n == 0 {
		return errors.New("spaceship project has no art choices")
	}
	art, e := s.call(C.X5_SHIP_DEFAULT, project, 0, 0)
	if e != nil {
		return e
	}
	if _, e = s.call(C.X5_SHIP_SET_DEFAULT, project, 0, (art+1)%n); e != nil {
		return e
	}
	return s.preview(ship, h)
}

func (s SpaceShipSource) Zoom(ship *gfc.SpaceShip, project int32) error {
	h, e := s.rows()
	if e != nil {
		return e
	}
	if project == -1 || project == ship.Zoom {
		ship.Zoom, ship.Speed, ship.CameraEvent = -1, 1, h.shipEvent(1, -1, -1, -1)
		return nil
	}
	part, e := s.call(C.X5_SHIP_NEXT_PART, project, 0, 0)
	if e != nil {
		return e
	}
	kind := int32(6)
	ship.Speed = 1
	if ship.Zoom == -1 {
		kind = 5
		ship.Speed = 3
	}

	key := spaceShipKey{kind, project, part, -1}
	target := h.shipRows[h.shipRowIndex(key)]
	if target.key != key {
		target = h.shipRows[h.shipRowIndex(spaceShipKey{kind, project, -1, -1})]
	}
	ship.Zoom, ship.CameraEvent = project, target.event
	return nil
}

func (s SpaceShipSource) Finalize(ship *gfc.SpaceShip) error {
	if ship.Project == -1 {
		return nil
	}
	ship.Delay = 0
	if ship.Zoom != ship.Project {
		if e := s.Zoom(ship, ship.Project); e != nil {
			return e
		}
		ship.Delay = 1.9
	}
	art, e := s.call(C.X5_SHIP_DEFAULT, ship.Project, 0, 0)
	if e != nil {
		return e
	}
	if _, e = s.call(C.X5_SHIP_SET_ART, ship.Project, ship.Part, art); e != nil {
		return e
	}
	ship.Phase = gfc.ShipAssembling
	return nil
}

func (s SpaceShipSource) Launch(handle uint64, ship *gfc.SpaceShip) error {
	h, e := s.rows()
	if e != nil {
		return e
	}
	player, e := s.call(C.X5_SHIP_ACTIVE_PLAYER, 0, 0, 0)
	if e != nil {
		return e
	}
	victory, e := s.call(C.X5_SHIP_VICTORY, 0, 0, 0)
	if e != nil {
		return e
	}
	team, e := s.call(C.X5_SHIP_TEAM, 0, 0, 0)
	if e != nil {
		return e
	}
	last, e := s.call(C.X5_SHIP_MAX_CIV_PLAYERS, 0, 0, 0)
	if e != nil {
		return e
	}
	if player < 0 || victory < 0 {
		return errors.New("no active player or space victory")
	}
	if _, e = s.call(C.X5_SHIP_FINALIZE_ART, 0, 0, 0); e != nil {
		return e
	}
	for id := int32(0); id <= last; id++ {
		member, e := s.call(C.X5_SHIP_PLAYER_TEAM, id, 0, 0)
		if e != nil {
			return e
		}
		if member == team {
			if _, e = s.call(C.X5_SHIP_CLEAR, id, 0, 0); e != nil {
				return e
			}
		}
	}
	if scene := h.shipActors[handle]; scene != nil {
		if e = scene.bindTeam(h, s.Provider, player, ship.Launched); e != nil {
			return e
		}
	} else if ship.Pose != nil {
		return errors.New("launch lost its spaceship scene")
	}
	if _, e = s.call(C.X5_SHIP_SEND, player, victory, 0); e != nil {
		return e
	}
	ship.PreviewEvent = -1
	ship.Zoom, ship.Project, ship.CameraEvent = -1, -1, h.shipEvent(3, -1, -1, -1)
	ship.Speed, ship.Delay, ship.Phase, ship.Launched = 3, 7, gfc.ShipLaunching, true
	return nil
}

func (s SpaceShipSource) Advance(handle uint64, ship *gfc.SpaceShip, delta float32) error {
	h, err := postMenuOwner(s.Provider)
	if err != nil {
		return err
	}
	scene := h.shipActors[handle]
	if (ship.Pose != nil) != (scene != nil) {
		return errors.New("lost spaceship scene during update")
	}
	if ship.Phase == gfc.ShipAssembling && ship.Delay <= 0 {
		art, err := s.call(C.X5_SHIP_ART, ship.Project, ship.Part, 0)
		if err != nil {
			return err
		}
		if scene != nil {
			if err = scene.actor.Preview(-1, ship.Part); err != nil {
				return err
			}
			if err = scene.actor.Activate(h.shipEvent(9, ship.Project, ship.Part, art), ship.Part+2); err != nil {
				return err
			}
		}
		ship.Project, ship.PreviewEvent, ship.Phase = -1, -1, 0
	}
	if scene == nil {
		return nil
	}
	if err = scene.update(ship, delta); err != nil {
		return err
	}
	ship.Pose, err = scene.actor.Snapshot()
	return err
}
