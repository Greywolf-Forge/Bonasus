// SPDX-License-Identifier: MIT
package session

import (
	"errors"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
	"bonasusx5/internal/presentation"
)

type signCameraCalls struct {
	fallback func() *lsystem.DefinitionTransform
	mode     func() (uint32, error)
	point    func() ([3]float32, error)
	normal   func([3]float32) ([3]float32, error)
	at       func(string, float32) (float64, error)
	divisor  func([3]float32) (float64, error)
	draw     func(presentation.WorldFrame) error
}

func updateSignCamera(model *signModelRoot, camera presentation.WorldFrame, c signCameraCalls) error {
	if model == nil {
		return errors.New("Sign camera callback lacks its physical model owner")
	}
	position := func() ([3]float32, error) {
		root, err := model.borrowRoot()
		if err != nil {
			return [3]float32{}, err
		}
		var cold *lsystem.DefinitionTransform
		if root < 0 && c.fallback != nil {
			cold = c.fallback()
		}
		local, err := entitySpatialLocal(model.tree, root, cold)
		return local.Translation, err
	}
	point, err := position()
	if err != nil {
		return err
	}
	var direction [3]float32
	for i := range direction {
		direction[i] = float32(pc24.Sub(float64(float32(camera.Eye[i])), float64(point[i])))
	}
	direction, _ = presentation.NormalizeEntityDirectionPC24(direction)
	normal := [3]float32{0, 0, 1}
	if c.mode == nil {
		return errors.New("Sign camera callback lost its reached DetailManager")
	}
	mode, err := c.mode()
	if err != nil {
		return err
	}
	globe := mode == 4
	if !globe {
		mode, err = c.mode()
		if err != nil {
			return err
		}
		globe = mode == 8
	}
	if globe {
		if c.point == nil {
			return errors.New("Sign mode4/8 reached absent SDK plot point")
		}
		plot, err := c.point()
		if err != nil {
			return err
		}
		if c.normal == nil {
			return errors.New("Sign mode4/8 reached absent physical Globe normal")
		}
		normal, err = c.normal(plot)
		if err != nil {
			return err
		}
	}
	angle := float32(pc24.Add(pc24.Add(pc24.Mul(float64(normal[2]), float64(direction[2])),
		pc24.Mul(float64(normal[1]), float64(direction[1]))), pc24.Mul(float64(normal[0]), float64(direction[0]))))
	if c.at == nil {
		return errors.New("Sign camera callback reached absent direct fader receiver")
	}
	value, err := c.at("CITYBILLBOARD_ANGLE_SCALE", angle)
	if err != nil {
		return err
	}
	sampled := float32(value)
	point, err = position()
	if err != nil {
		return err
	}
	if c.divisor == nil {
		return errors.New("Sign camera callback reached absent ordered camera range")
	}
	divisor, err := c.divisor(point)
	if err != nil {
		return err
	}
	factor := pc24.Div(1, divisor)
	if factor < .5 {
		factor = .5
	}
	scale := pc24.Mul(factor, float64(sampled))
	root, err := model.borrowRoot()
	if err != nil {
		return err
	}
	if root >= 0 {
		local, err := model.tree.Local(root)
		if err != nil {
			return err
		}
		local.Scale = float32(math.Abs(scale))
		if err := model.tree.SetLocal(root, local); err != nil {
			return err
		}
	} else if c.fallback != nil {
		if cold := c.fallback(); cold != nil {
			cold.Scale = float32(scale)
		}
	}

	if err := model.owner.Borrow().Update(0, true); err != nil {
		return err
	}
	if c.draw == nil {
		return errors.New("map sign: camera callback has no drawing handler")
	}
	return c.draw(camera)
}
