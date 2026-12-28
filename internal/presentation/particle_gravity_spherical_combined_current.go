// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

func (e *ParticleInstance) gravityCurrentSphericalDecayTurbulence(frame *particleGravityFrame, gravity *particleGravityCurrent, data *ParticleData, origin [3]float32, at float32) error {
	frame.phase = "radial field test decay"
	decay := gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	frame.phase = "radial field check decay"
	if decay == 0 {
		return nil
	}
	frame.phase = "radial field test noise"
	turbulence := gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	frame.phase = "radial field check noise"
	if turbulence == 0 {
		return nil
	}
	frame.phase = "radial field scale"
	scale := gravity.turbulenceScale
	if !finiteBirth(scale) {
		return errors.New("Gravity TurbulenceScale exceeds its finite external profile")
	}
	wide, err := frame.fp("radial field noise level", '*', float64(scale), float64(turbulence))
	if err != nil {
		return err
	}
	frame.phase = "radial field descriptions"
	descriptions := data.Descriptions
	frame.phase = "radial field positions"
	positions := data.Positions
	wide, err = frame.fp("radial field amplitude", '*', wide, 500)
	if err != nil {
		return err
	}
	frame.phase = "radial field round amplitude"
	amplitude := float32(wide)
	frame.phase = "radial field count"
	if frame.remaining == 0 {
		return nil
	}
	var base [3]float32
	multiply := [3]string{"radial field base x", "radial field base y", "radial field base z"}
	spill := [3]string{"radial field round base x", "radial field round base y", "radial field round base z"}
	for axis := range 3 {
		value, err := frame.fp(multiply[axis], '*', float64(frame.direction[axis]), float64(frame.K))
		if err != nil {
			return err
		}
		frame.phase = spill[axis]
		base[axis] = float32(value)
	}
	for frame.remaining != 0 {
		frame.index = uint16(frame.descriptionCursor)
		if err := e.gravityCurrentSphericalCombinedNoise(frame, amplitude); err != nil {
			return err
		}
		length, err := frame.gravityCurrentSphericalCombinedDistance(positions, origin)
		if err != nil {
			return err
		}
		frame.phase = "radial field decay"
		decay := gravity.decay
		if !finiteBirth(decay) {
			return errors.New("Gravity Decay exceeds its finite external profile")
		}
		argument, err := gravityCurrentFP('*', length, float64(decay))
		if err != nil {
			return err
		}
		frame.phase = "radial field advance description"
		frame.descriptionCursor++
		frame.phase = "radial field advance position"
		frame.positionCursor++
		frame.phase = "radial field decrement count"
		frame.remaining--
		frame.phase = "radial field negate"
		argument = -argument
		frame.phase = "radial field factor"
		factor, err := gravityDecayFactor(float64(argument))
		if err != nil {
			return err
		}
		if err := frame.gravityCurrentSphericalCombinedVelocity(descriptions, base, factor, at); err != nil {
			return err
		}
	}
	return nil
}

func (e *ParticleInstance) gravityCurrentSphericalCombinedNoise(frame *particleGravityFrame, amplitude float32) error {
	call := [3]string{"radial field random x", "radial field random y", "radial field random z"}
	multiply := [3]string{"radial field noise x", "radial field noise y", "radial field noise z"}
	spill := [3]string{"radial field round noise x", "radial field round noise y", "radial field round noise z"}
	for axis := range 3 {
		frame.phase = call[axis]
		random := e.process.Random()
		if random == nil {
			return &particleSpawnRandomFailure{cause: errors.New("Gravity rand lacks its executing process CRT stream")}
		}
		draw, err := spawnDraw(random)
		if err != nil {
			return err
		}
		value, err := frame.fp("noise scale", '*', float64(draw), float64(math.Float32frombits(0x38800100)))
		if err != nil {
			return err
		}
		value, err = frame.fp("noise bias", '-', value, 1)
		if err != nil {
			return err
		}
		wide, err := frame.fp(multiply[axis], '*', value, float64(amplitude))
		if err != nil {
			return err
		}
		frame.phase = spill[axis]
		frame.direction[axis] = float32(wide)
	}
	return nil
}

func (frame *particleGravityFrame) gravityCurrentSphericalCombinedDistance(positions []nap.NIFVec3, origin [3]float32) (float64, error) {
	load := [3]string{"radial field position x", "radial field position y", "radial field position z"}
	sub := [3]string{"radial field offset x", "radial field offset y", "radial field offset z"}
	spill := [3]string{"radial field round offset x", "radial field round offset y", "radial field round offset z"}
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
		frame.radial[axis] = float32(delta)
	}
	frame.phase = "radial field normalize"
	if !gravityCurrentFiniteVector(frame.radial) {
		return 0, errors.New("Gravity reaches Normalize outside its finite helper domain")
	}
	var length float64
	frame.radial, length = meshNormalizeExactWithLength(frame.radial)
	return length, nil
}

func (frame *particleGravityFrame) gravityCurrentSphericalCombinedVelocity(descriptions []nap.NIFParticleDescription, base [3]float32, factor particlemath.GravityRegister, at float32) error {
	var force [3]particlemath.GravityRegister
	multiply := [3]string{"radial field scale x", "radial field scale y", "radial field scale z"}
	spill := [3]string{"", "radial field round y", "radial field round z"}
	for axis := range 3 {
		value, err := frame.reg(multiply[axis], '*', factor, float64(base[axis]))
		if err != nil {
			return err
		}
		if axis != 0 {
			frame.phase = spill[axis]
			value = value.Spill()
		}
		force[axis] = value
	}
	var sum [3]particlemath.GravityRegister
	add := [3]string{"radial field sum x", "radial field sum y", "radial field sum z"}
	for axis := range 3 {
		value, err := frame.reg(add[axis], '+', force[axis], float64(frame.direction[axis]))
		if err != nil {
			return err
		}
		if axis == 2 {
			frame.phase = "radial field round sum"
			value = value.Spill()
		}
		sum[axis] = value
	}
	frame.phase = "radial field time"
	if !finiteBirth(at) {
		return errors.New("Gravity Time exceeds its finite external profile")
	}
	frame.phase = "radial field last update"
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
	frame.phase = "radial field elapsed"
	delta := float32(elapsed)
	var increment [3]particlemath.GravityRegister
	multiply = [3]string{"radial field integrate x", "radial field integrate y", "radial field integrate z"}
	for axis := range 3 {
		value, err := frame.reg(multiply[axis], '*', sum[axis], float64(delta))
		if err != nil {
			return err
		}
		if axis == 0 {
			frame.phase = "radial field round increment"
			value = value.Spill()
		}
		increment[axis] = value
	}
	load := [3]string{"radial field read velocity x", "radial field read velocity y", "radial field read velocity z"}
	store := [3]string{"radial field write velocity x", "radial field write velocity y", "radial field write velocity z"}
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
	return nil
}
