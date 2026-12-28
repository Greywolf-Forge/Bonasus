// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

func (e *ParticleInstance) gravityCurrentSpherical(frame *particleGravityFrame, gravity *particleGravityCurrent, data *ParticleData, origin [3]float32, at float32) error {
	frame.phase = "radial decay test decay"
	decay := gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	if decay == 0 {
		frame.phase = "radial decay test noise"
		turbulence := gravity.turbulence
		if !finiteBirth(turbulence) {
			return errors.New("Gravity Turbulence exceeds its finite external profile")
		}
		frame.phase = "radial decay check noise"
		if turbulence != 0 {
			return e.gravityCurrentSphericalTurbulence(frame, gravity, data, origin, at)
		}
	}
	frame.phase = "radial decay reload decay"
	decay = gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	frame.phase = "radial decay check decay"
	if decay == 0 {
		return e.gravityCurrentSphericalDecayTurbulence(frame, gravity, data, origin, at)
	}
	frame.phase = "radial decay reload noise"
	turbulence := gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	frame.phase = "radial decay select noise"
	if turbulence != 0 {
		return e.gravityCurrentSphericalDecayTurbulence(frame, gravity, data, origin, at)
	}
	frame.phase = "radial decay descriptions"
	descriptions := data.Descriptions
	frame.phase = "radial decay positions"
	positions := data.Positions
	frame.phase = "radial decay count"
	if frame.remaining == 0 {
		return nil
	}
	for frame.remaining != 0 {
		frame.index = uint16(frame.descriptionCursor)
		length, err := frame.gravityCurrentSphericalDecayDirection(positions, origin)
		if err != nil {
			return err
		}
		frame.phase = "radial decay decay"
		decay := gravity.decay
		if !finiteBirth(decay) {
			return errors.New("Gravity Decay exceeds its finite external profile")
		}
		argument, err := gravityCurrentFP('*', length, float64(decay))
		if err != nil {
			return err
		}
		frame.phase = "radial decay advance description"
		frame.descriptionCursor++
		frame.phase = "radial decay advance position"
		frame.positionCursor++
		frame.phase = "radial decay decrement count"
		frame.remaining--
		frame.phase = "radial decay negate"
		argument = -argument
		frame.phase = "radial decay factor"
		factor, err := gravityDecayFactor(float64(argument))
		if err != nil {
			return err
		}
		frame.phase = "radial decay time"
		if !finiteBirth(at) {
			return errors.New("Gravity Time exceeds its finite external profile")
		}
		frame.phase = "radial decay last update"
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
		scalar, err := frame.reg("radial decay time factor", '*', factor, elapsed)
		if err != nil {
			return err
		}
		scalar, err = frame.reg("radial decay force", '*', scalar, float64(frame.K))
		if err != nil {
			return err
		}
		x, err := frame.reg("radial decay scale x", '*', scalar, float64(frame.direction[0]))
		if err != nil {
			return err
		}
		yWide, err := frame.reg("radial decay scale y", '*', scalar, float64(frame.direction[1]))
		if err != nil {
			return err
		}
		frame.phase = "radial decay round y"
		y := yWide.Spill()
		zWide, err := frame.reg("radial decay scale z", '*', scalar, float64(frame.direction[2]))
		if err != nil {
			return err
		}
		frame.phase = "radial decay round z"
		z := zWide.Spill()
		increment := [3]particlemath.GravityRegister{x, y, z}
		load := [3]string{"radial decay read velocity x", "radial decay read velocity y", "radial decay read velocity z"}
		store := [3]string{"radial decay write velocity x", "radial decay write velocity y", "radial decay write velocity z"}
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

func (frame *particleGravityFrame) gravityCurrentSphericalDecayDirection(positions []nap.NIFVec3, origin [3]float32) (float64, error) {
	load := [3]string{"radial decay position x", "radial decay position y", "radial decay position z"}
	sub := [3]string{"radial decay offset x", "radial decay offset y", "radial decay offset z"}
	spill := [3]string{"radial decay round offset x", "radial decay round offset y", "radial decay round offset z"}
	for axis := range 3 {
		frame.phase = load[axis]
		local := float64(origin[axis])
		if math.IsNaN(local) {
			return 0, errors.New("Gravity consumes NaN in its local G")
		}
		frame.phase = sub[axis]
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
		delta, err := gravityCurrentFP('-', local, float64(value))
		if err != nil {
			return 0, err
		}
		frame.phase = spill[axis]
		frame.direction[axis] = float32(delta)
	}
	frame.phase = "radial decay normalize"
	if !gravityCurrentFiniteVector(frame.direction) {
		return 0, errors.New("Gravity reaches Normalize outside its finite helper domain")
	}
	var length float64
	frame.direction, length = meshNormalizeExactWithLength(frame.direction)
	return length, nil
}
