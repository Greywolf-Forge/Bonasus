// SPDX-License-Identifier: MIT
package gfc

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
)

type minimapShapeRectangle interface {
	Read32LE(byteOffset int) (uint32, error)
}

type minimapShapeUpdateCall struct {
	wrapper *minimapIndicator
	input   minimapShapeRectangle

	entered, finished bool
	err               error
}

func (w *minimapIndicator) newShapeUpdate(input minimapShapeRectangle) *minimapShapeUpdateCall {
	return &minimapShapeUpdateCall{wrapper: w, input: input}
}

func (c *minimapShapeUpdateCall) run() error {
	if c == nil {
		return errors.New("minimap Shape update call is absent")
	}
	if c.entered {
		if !c.finished {
			return errors.New("minimap Shape update call is already executing")
		}
		return c.err
	}
	c.entered = true
	c.err = c.invoke()
	c.finished = true
	return c.err
}

func (c *minimapShapeUpdateCall) invoke() error {
	if c.input == nil {
		return errors.New("minimap Shape update reached absent rectangle")
	}

	right, err := c.input.Read32LE(4)
	if err != nil {
		return err
	}
	w := c.wrapper
	if w == nil || !w.geometryKnown {
		return errors.New("minimap Shape update has no reached geometry17C")
	}
	geometry := w.geometry17C
	left, err := c.input.Read32LE(0)
	if err != nil {
		return err
	}
	sumX := ffontAdd(float64(math.Float32frombits(right)), float64(math.Float32frombits(left)))
	data, err := geometry.PhysicalGeometryData()
	if err != nil {
		return err
	}
	if data == nil {
		return errors.New("minimap Shape update reached NULL GeometryData")
	}
	var centerX, centerY float32
	err = data.WriteGeneratedTriShapePositions(func(positions []nap.NIFVec3) error {
		rawLeft, err := c.input.Read32LE(0)
		if err != nil {
			return err
		}
		rawDown, err := c.input.Read32LE(12)
		if err != nil {
			return err
		}

		centerX = float32(ffontMul(sumX, 0.5))
		down, err := c.input.Read32LE(12)
		if err != nil {
			return err
		}
		up, err := c.input.Read32LE(8)
		if err != nil {
			return err
		}
		sumY := ffontAdd(float64(math.Float32frombits(down)), float64(math.Float32frombits(up)))
		storeCorner := func(index int, x, z uint32) error {
			if index >= len(positions) {
				return fmt.Errorf("minimap Shape update reached absent vertex %d", index)
			}
			positions[index].X = math.Float32frombits(x)
			positions[index].Y = 0
			positions[index].Z = math.Float32frombits(z)
			return nil
		}
		if err := storeCorner(0, rawLeft, rawDown); err != nil {
			return err
		}

		rawRight, err := c.input.Read32LE(4)
		if err != nil {
			return err
		}
		rawDown, err = c.input.Read32LE(12)
		if err != nil {
			return err
		}
		if err := storeCorner(1, rawRight, rawDown); err != nil {
			return err
		}
		rawRight, err = c.input.Read32LE(4)
		if err != nil {
			return err
		}
		rawUp, err := c.input.Read32LE(8)
		if err != nil {
			return err
		}
		if err := storeCorner(2, rawRight, rawUp); err != nil {
			return err
		}
		rawLeft, err = c.input.Read32LE(0)
		if err != nil {
			return err
		}
		rawUp, err = c.input.Read32LE(8)
		if err != nil {
			return err
		}
		if err := storeCorner(3, rawLeft, rawUp); err != nil {
			return err
		}

		firstY := positions[0].Y
		centerY = float32(ffontMul(sumY, 0.5))
		for i := 0; i < 4; i++ {
			x := float32(ffontSub(float64(positions[i].X), float64(centerX)))
			y := positions[i].Y
			if i == 0 {
				y = firstY
			}
			z := float64(positions[i].Z)
			positions[i].X = x
			z = ffontSub(z, float64(centerY))
			positions[i].Y = y
			positions[i].Z = float32(z)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("minimap shape positions: %w", err)
	}

	dirtyData, err := w.geometry17C.PhysicalGeometryData()
	if err != nil {
		return err
	}
	if dirtyData == nil {
		return errors.New("minimap Shape update reached NULL dirty GeometryData")
	}
	if err := dirtyData.MaskConsistency(0xffff, 1); err != nil {
		return err
	}
	if err := w.geometry17C.Update(0, true); err != nil {
		return fmt.Errorf("minimap shape geometry update: %w", err)
	}
	if err := storeFFontCompanionPosition(w.base.av, [3]float32{
		centerX, centerY, math.Float32frombits(0xbf8ccccd),
	}); err != nil {
		return err
	}
	if err := w.base.av.Update(0, true); err != nil {
		return fmt.Errorf("minimap shape node update: %w", err)
	}
	return nil
}
