// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

func (frame *particleGravityFrame) gravityCurrentPlanarDecayOnly(gravity *particleGravityCurrent, data *ParticleData, origin [3]float32, at float32) error {
	frame.phase = "plane decay descriptions"
	descriptions := data.Descriptions
	frame.phase = "plane decay positions"
	positions := data.Positions
	frame.phase = "plane decay count"
	if frame.remaining == 0 {
		return nil
	}
	for frame.remaining != 0 {
		frame.index = uint16(frame.descriptionCursor)
		argument, err := frame.gravityCurrentDecayOnlyArgument(gravity, positions, origin)
		if err != nil {
			return err
		}
		frame.phase = "plane decay factor"
		factor, err := gravityDecayFactor(float64(argument))
		if err != nil {
			return err
		}
		frame.phase = "plane decay time"
		if !finiteBirth(at) {
			return errors.New("Gravity Time exceeds its finite external profile")
		}
		frame.phase = "plane decay last update"
		if int(frame.index) >= len(descriptions) {
			return errors.New("Gravity LastUpdate lacks reached Description storage")
		}
		description := &descriptions[frame.index]
		last := description.LastUpdate
		if !finiteBirth(last) {
			return errors.New("Gravity LastUpdate exceeds its finite external profile")
		}
		elapsed, err := gravityCurrentFP('-', float64(at), float64(last))
		if err != nil {
			return err
		}
		frame.phase = "plane decay advance description"
		frame.descriptionCursor++
		frame.phase = "plane decay advance position"
		frame.positionCursor++
		frame.phase = "plane decay decrement count"
		frame.remaining--
		scalar, err := frame.reg("plane decay time factor", '*', factor, elapsed)
		if err != nil {
			return err
		}
		scalar, err = frame.reg("plane decay force", '*', scalar, float64(frame.K))
		if err != nil {
			return err
		}
		x, err := frame.reg("plane decay scale x", '*', scalar, float64(frame.direction[0]))
		if err != nil {
			return err
		}
		yWide, err := frame.reg("plane decay scale y", '*', scalar, float64(frame.direction[1]))
		if err != nil {
			return err
		}
		frame.phase = "plane decay round y"
		y := yWide.Spill()
		zWide, err := frame.reg("plane decay scale z", '*', scalar, float64(frame.direction[2]))
		if err != nil {
			return err
		}
		frame.phase = "plane decay round z"
		z := zWide.Spill()
		increment := [3]particlemath.GravityRegister{x, y, z}
		load := [3]string{"plane decay read velocity x", "plane decay read velocity y", "plane decay read velocity z"}
		store := [3]string{"plane decay write velocity x", "plane decay write velocity y", "plane decay write velocity z"}
		for axis := range 3 {
			frame.phase = load[axis]
			var previous float32
			switch axis {
			case 0:
				previous = description.Velocity.X
			case 1:
				previous = description.Velocity.Y
			case 2:
				previous = description.Velocity.Z
			}
			if !finiteBirth(previous) {
				return errors.New("Gravity Velocity exceeds its finite external profile")
			}
			value, err := frame.reg(frame.phase, '+', increment[axis], float64(previous))
			if err != nil {
				return err
			}
			frame.phase = store[axis]
			switch axis {
			case 0:
				description.Velocity.X = value.Float32()
			case 1:
				description.Velocity.Y = value.Float32()
			case 2:
				description.Velocity.Z = value.Float32()
			}
		}
	}
	return nil
}

func (frame *particleGravityFrame) gravityCurrentDecayOnlyArgument(gravity *particleGravityCurrent, positions []nap.NIFVec3, origin [3]float32) (float32, error) {
	var displacement [3]float64
	load := [3]string{"plane decay position x", "plane decay position y", "plane decay position z"}
	subtract := [3]string{"plane decay offset x", "plane decay offset y", "plane decay offset z"}
	for axis := range 3 {
		frame.phase = load[axis]
		local := float64(origin[axis])
		if math.IsNaN(local) {
			return 0, errors.New("Gravity consumes NaN in its local G")
		}
		frame.phase = subtract[axis]
		if uint64(frame.positionCursor) >= uint64(len(positions)) {
			return 0, errors.New("Gravity Position lacks reached storage")
		}
		var value float32
		switch axis {
		case 0:
			value = positions[frame.positionCursor].X
		case 1:
			value = positions[frame.positionCursor].Y
		case 2:
			value = positions[frame.positionCursor].Z
		}
		if !finiteBirth(value) {
			return 0, errors.New("Gravity Position exceeds its finite external profile")
		}
		var err error
		displacement[axis], err = gravityCurrentFP('-', local, float64(value))
		if err != nil {
			return 0, err
		}
	}
	x, err := frame.fp("plane decay project x", '*', displacement[0], float64(frame.direction[0]))
	if err != nil {
		return 0, err
	}
	y, err := frame.fp("plane decay project y", '*', displacement[1], float64(frame.direction[1]))
	if err != nil {
		return 0, err
	}
	dot, err := frame.fp("plane decay sum xy", '+', x, y)
	if err != nil {
		return 0, err
	}
	z, err := frame.fp("plane decay project z", '*', displacement[2], float64(frame.direction[2]))
	if err != nil {
		return 0, err
	}
	dot, err = frame.fp("plane decay sum xyz", '+', dot, z)
	if err != nil {
		return 0, err
	}
	frame.phase = "plane decay sign"
	negativeDistance := dot < 0
	frame.phase = "plane decay decay"
	decay := gravity.decay
	if !finiteBirth(decay) {
		return 0, errors.New("Gravity Decay exceeds its finite external profile")
	}
	argument, err := gravityCurrentFP('*', dot, float64(decay))
	if err != nil {
		return 0, err
	}
	if !negativeDistance {
		frame.phase = "plane decay negate"
		argument = -argument
	}
	frame.phase = "plane decay argument"
	return float32(argument), nil
}
