// SPDX-License-Identifier: MIT
package session

import (
	"errors"

	"bonasusx5/internal/nap"
)

type cityCameraModel interface {
	cameraOrigin() ([3]float32, error)
}

type cityCameraCalls struct {
	Model    func() (cityCameraModel, error)
	Building func(int32) ([3]float32, bool, error)
	Look     func([3]float32) error
	EffectID func() (int, error)
	Effect   func(int, [3]float32) error
}

func (model *cityModelRoot) cameraOrigin() ([3]float32, error) {
	if model.failure != nil {
		return [3]float32{}, model.failure
	}
	root, err := model.borrowRoot()
	if err != nil {
		return [3]float32{}, err
	}
	if root < 0 {
		return [3]float32{}, &nap.UnsupportedCurrent{Operation: "city model and fallback position are both missing"}
	}
	local, err := model.tree.Local(root)
	return local.Translation, err
}

func focusCityCamera(building int32, c cityCameraCalls) error {
	if c.Model == nil {
		return errors.New("city camera lookup requires an SDK session")
	}
	model, err := c.Model()
	if err != nil || model == nil {
		return err
	}
	point, err := model.cameraOrigin()
	if err != nil {
		return err
	}
	if building >= 0 {
		if c.Building == nil {
			return &nap.UnsupportedCurrent{Operation: "city camera has no building selector"}
		}
		selected, found, err := c.Building(building)
		if err != nil {
			return err
		}
		if found {
			point = selected
		}
	}
	if c.Look == nil {
		return errors.New("city focus requires an interface camera")
	}
	if err := c.Look(point); err != nil {
		return err
	}

	if c.EffectID == nil {
		return errors.New("city focus has no effect name lookup")
	}
	id, err := c.EffectID()
	if err != nil || id == -1 {
		return err
	}
	if c.Effect == nil {
		return errors.New("city focus requires an effect factory")
	}
	return c.Effect(id, point)
}
