// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"

	"bonasusx5/internal/nap"
)

const (
	ShipAssembling = 1
	ShipLaunching  = 3
)

type SpaceShip struct {
	Project, Part, Zoom       int32
	File, Root                string
	CameraEvent, PreviewEvent int32
	Speed, Delay              float32
	Phase                     int32
	Launched                  bool
	Pose                      *nap.SpaceShipPose
}

type SpaceShipSource interface {
	Open(handle uint64, project int32) (SpaceShip, error)
	Advance(handle uint64, ship *SpaceShip, delta float32) error
	Retire(handle uint64) error
	CanChange(project int32) (bool, error)
	Change(ship *SpaceShip, project int32) error
	Zoom(ship *SpaceShip, project int32) error
	Finalize(ship *SpaceShip) error
	Launch(handle uint64, ship *SpaceShip) error
}

func (o *Owner) BindSpaceShip(source SpaceShipSource) { o.spaceShip = source }

func (o *Owner) advanceShip(handle, activation uint64, seconds float32) error {
	s, staged := o.findScreen(handle)
	if s == nil || !s.Active || s.activation != activation || s.closeRequested ||
		s.Ship == nil || (s.Ship.Pose == nil && s.Ship.Phase == 0) {
		return nil
	}
	s = o.writableScreen(handle, s, staged)
	delta := min(seconds, float32(.1))
	if s.Ship.Phase != 0 {
		s.Ship.Delay -= delta
	}
	if o.spaceShip != nil {
		if err := o.spaceShip.Advance(handle, s.Ship, delta); err != nil {
			return err
		}
	}
	o.modelDirty = true
	if s.Ship.Phase != ShipLaunching || s.Ship.Delay > 0 {
		return nil
	}

	_, err := o.ScreenCall(handle, "setDying", []any{true})
	return err
}

func (o *Owner) SpaceShipScreenUp() bool {
	for _, handle := range o.screenOrder {
		if screen, _ := o.findScreen(handle); screen != nil && screen.Ship != nil {
			return true
		}
	}
	return false
}

func (o *Owner) shipCall(s *Screen, staged bool, method string, project int32) (int64, error) {

	if method == "setSpaceShip" && s.Ship != nil || method != "setSpaceShip" && s.Ship == nil {
		return 0, nil
	}
	if o.spaceShip == nil {
		return 0, errors.New("missing SDK spaceship service")
	}
	if method == "spaceShipCanChangeType" {
		can, err := o.spaceShip.CanChange(project)
		if err != nil || !can {
			return 0, err
		}
		return 1, nil
	}
	var scene SpaceShip
	if s.Ship != nil {
		scene = *s.Ship
	}
	var err error
	switch method {
	case "setSpaceShip":
		scene, err = o.spaceShip.Open(s.handle, project)
	case "spaceShipZoom":
		err = o.spaceShip.Zoom(&scene, project)
	case "spaceShipChangeType":
		err = o.spaceShip.Change(&scene, project)
	case "spaceShipFinalize":
		err = o.spaceShip.Finalize(&scene)
	case "spaceShipLaunch":
		err = o.spaceShip.Launch(s.handle, &scene)
	default:
		return 0, errors.New("unsupported spaceship operation")
	}
	if err != nil {
		return 0, err
	}

	if s.Ship == nil {
		o.hierarchyDirty = true
	} else if *s.Ship != scene {
		o.modelDirty = true
	} else {
		return 0, nil
	}
	s = o.writableScreen(s.handle, s, staged)
	s.Ship = &scene
	s.spaceShipKnownNull = false
	return 0, nil
}

func (f *Frame) SpaceShipPose(handle, activation uint64) *nap.SpaceShipPose {
	if f == nil {
		return nil
	}
	s := f.screens[handle]
	if s == nil || !s.Active || s.activation != activation || s.Ship == nil {
		return nil
	}
	return s.Ship.Pose
}

func (o *Owner) retireShip(s *Screen) error {
	if s.Ship == nil || o.spaceShip == nil {
		return nil
	}
	return o.spaceShip.Retire(s.handle)
}
