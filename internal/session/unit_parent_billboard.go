// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type unitParentBillboardCalls struct {
	current                func(string) (float64, error)
	mode                   func() (uint32, error)
	cameraWords            func() (presentation.WorldCameraCurrent, error)
	maximumYaw, minimumYaw func() (float32, error)
	eye                    func() ([3]float32, error)
	at                     func(string, float32) (float64, error)
	divisor                func([3]float32) (float64, error)
}

func updateUnitParentBillboard(tree *nap.CurrentTree, parent int, health func() *nap.CurrentHealthModel, c unitParentBillboardCalls) error {
	prefix, err := readUnitParentDrawPrefix(tree, parent, func() (float32, error) {
		if c.current == nil {
			return 0, errors.New("health billboard has no reached current fader")
		}
		value, err := c.current("UNIT_HEALTH_BILLBOARD_SCALE")
		return float32(value), err
	})
	if err != nil {
		return err
	}
	radiusWide, err := c.current("UNIT_HEALTH_BILLBOARD_RADIUS")
	if err != nil {
		return err
	}
	radius := float32(radiusWide)
	if c.mode == nil {
		return errors.New("health billboard lost its Detail mode owner")
	}
	mode, err := c.mode()
	if err != nil {
		return err
	}
	angle := float32(0)
	ordinary := mode != 8
	if ordinary {
		mode, err = c.mode()
		if err != nil {
			return err
		}
		ordinary = mode != 4
	}
	if ordinary {
		if c.cameraWords == nil {
			return errors.New("health billboard lacks its applied camera control reader")
		}
		current, err := c.cameraWords()
		if err != nil {
			return err
		}
		if !current.Present {
			return &nap.UnsupportedCurrent{Operation: "billboard lacks the applied camera dimensions"}
		}
		if c.maximumYaw == nil || c.minimumYaw == nil {
			return errors.New("health billboard lacks reached SDK yaw bounds")
		}
		maximum, err := c.maximumYaw()
		if err != nil {
			return err
		}
		minimum, err := c.minimumYaw()
		if err != nil {
			return err
		}
		angle, err = presentation.HealthBillboardAngle(current, maximum, minimum)
		if err != nil {
			return err
		}
	}
	if c.eye == nil {
		return errors.New("health billboard lacks the actual Engine+8 eye")
	}
	eye, err := c.eye()
	if err != nil {
		return err
	}
	if c.at == nil {
		return errors.New("health billboard lacks its reached direct fader lookup")
	}
	angleZ, err := c.at("UNIT_HEALTH_BILLBOARD_Z_VS_TURN", angle)
	if err != nil {
		return err
	}
	angleZ = float64(float32(angleZ))
	z, err := c.current("UNIT_HEALTH_BILLBOARD_Z")
	if err != nil {
		return err
	}
	height := float32(pc24.Add(z, angleZ))
	offset := presentation.HealthBillboardOffset(angle, radius, height, eye)
	if c.divisor == nil {
		return errors.New("health billboard lacks its ordered camera range")
	}
	divisor, err := c.divisor(prefix.position)
	if err != nil {
		return err
	}

	if health == nil {
		return errors.New("health billboard lacks its reached +78 getter")
	}
	model := health()
	if model == nil {
		return &nap.UnsupportedCurrent{Operation: "health billboard is missing"}
	}
	root := model.Root()
	local, err := tree.Local(root)
	if err != nil {
		return err
	}
	local.Translation = offset
	if err = tree.SetLocal(root, local); err != nil {
		return err
	}
	child, err := tree.Child(root, 0)
	if err != nil {
		return err
	}
	if child < 0 {
		return errors.New("health billboard first physical child is NULL")
	}
	local, err = tree.Local(child)
	if err != nil {
		return err
	}
	local.Scale = float32(math.Abs(pc24.Div(float64(prefix.scale), divisor)))
	if err = tree.SetLocal(child, local); err != nil {
		return err
	}
	return tree.Update(root, nap.CurrentUpdate{Time: 0, VisitHidden: true, Controllers: true})
}
