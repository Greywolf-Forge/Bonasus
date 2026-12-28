// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
)

func (e *ParticleInstance) gravityCurrentPlanarDecayTurbulence(frame *particleGravityFrame, gravity *particleGravityCurrent, data *ParticleData, origin [3]float32, at float32) error {
	frame.phase = "plane field test decay"
	decay := gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	if decay == 0 {
		frame.phase = "plane field test noise"
		turbulence := gravity.turbulence
		if !finiteBirth(turbulence) {
			return errors.New("Gravity Turbulence exceeds its finite external profile")
		}
		if turbulence != 0 {
			return e.gravityCurrentPlanarTurbulence(frame, gravity, data, at)
		}
	}
	frame.phase = "plane field reload decay"
	decay = gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	if decay != 0 {
		frame.phase = "plane field check turbulence"
		turbulence := gravity.turbulence
		if !finiteBirth(turbulence) {
			return errors.New("Gravity Turbulence exceeds its finite external profile")
		}
		if turbulence == 0 {
			frame.phase = "plane field select decay"
			return frame.gravityCurrentPlanarDecayOnly(gravity, data, origin, at)
		}
	}
	frame.phase = "plane field decay input"
	decay = gravity.decay
	if !finiteBirth(decay) {
		return errors.New("Gravity Decay exceeds its finite external profile")
	}
	if decay == 0 {
		return nil
	}
	frame.phase = "plane field noise input"
	turbulence := gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	if turbulence == 0 {
		return nil
	}

	frame.phase = "plane field scale"
	scale := gravity.turbulenceScale
	if !finiteBirth(scale) {
		return errors.New("Gravity TurbulenceScale exceeds its finite external profile")
	}
	frame.phase = "plane field turbulence"
	turbulence = gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	amplitudeWide, err := gravityCurrentFP('*', float64(scale), float64(turbulence))
	if err != nil {
		return err
	}
	frame.phase = "plane field descriptions"
	descriptions := data.Descriptions
	frame.phase = "plane field positions"
	positions := data.Positions
	amplitudeWide, err = frame.fp("plane field amplitude", '*', amplitudeWide, float64(math.Float32frombits(0x43fa0000)))
	if err != nil {
		return err
	}
	frame.phase = "plane field round amplitude"
	amplitude := float32(amplitudeWide)
	frame.phase = "plane field count"
	if frame.remaining == 0 {
		return nil
	}

	var base [3]float32
	multiply := [3]string{"plane field base x", "plane field base y", "plane field base z"}
	spill := [3]string{"plane field round base x", "plane field round base y", "plane field round base z"}
	for axis := range 3 {
		wide, err := frame.fp(multiply[axis], '*', float64(frame.direction[axis]), float64(frame.K))
		if err != nil {
			return err
		}
		frame.phase = spill[axis]
		base[axis] = float32(wide)
	}
	for frame.remaining != 0 {
		frame.index = uint16(frame.descriptionCursor)
		noise, err := e.gravityCurrentNoise(frame, amplitude)
		if err != nil {
			return err
		}
		argument, err := frame.gravityCurrentDecayArgument(gravity, positions, origin)
		if err != nil {
			return err
		}
		frame.phase = "plane field factor"
		factor, err := gravityDecayFactor(float64(argument))
		if err != nil {
			return err
		}
		if err := frame.gravityCurrentDecayNoiseVelocity(descriptions, base, noise, factor, at); err != nil {
			return err
		}
	}
	return nil
}

func (e *ParticleInstance) gravityCurrentNoise(frame *particleGravityFrame, amplitude float32) ([3]float32, error) {
	var noise [3]float32
	call := [3]string{"plane field random x", "plane field random y", "plane field random z"}
	multiply := [3]string{"plane field noise x", "plane field noise y", "plane field noise z"}
	spill := [3]string{"plane field round noise x", "plane field round noise y", "plane field round noise z"}
	for axis := range 3 {
		frame.phase = call[axis]
		random := e.process.Random()
		if random == nil {
			return noise, &particleSpawnRandomFailure{cause: errors.New("Gravity rand lacks its executing process CRT stream")}
		}
		draw, err := spawnDraw(random)
		if err != nil {
			return noise, err
		}
		value, err := frame.fp("noise scale", '*', float64(draw), float64(math.Float32frombits(0x38800100)))
		if err != nil {
			return noise, err
		}
		value, err = frame.fp("noise bias", '-', value, float64(math.Float32frombits(0x3f800000)))
		if err != nil {
			return noise, err
		}
		wide, err := frame.fp(multiply[axis], '*', value, float64(amplitude))
		if err != nil {
			return noise, err
		}
		frame.phase = spill[axis]
		noise[axis] = float32(wide)
	}
	return noise, nil
}

func (frame *particleGravityFrame) gravityCurrentDecayArgument(gravity *particleGravityCurrent, positions []nap.NIFVec3, origin [3]float32) (float32, error) {
	var displacement [3]float64
	load := [3]string{"plane field position x", "plane field position y", "plane field position z"}
	subtract := [3]string{"plane field offset x", "plane field offset y", "plane field offset z"}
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
	x, err := frame.fp("plane field project x", '*', displacement[0], float64(frame.direction[0]))
	if err != nil {
		return 0, err
	}
	y, err := frame.fp("plane field project y", '*', displacement[1], float64(frame.direction[1]))
	if err != nil {
		return 0, err
	}
	dot, err := frame.fp("plane field sum xy", '+', x, y)
	if err != nil {
		return 0, err
	}
	z, err := frame.fp("plane field project z", '*', displacement[2], float64(frame.direction[2]))
	if err != nil {
		return 0, err
	}
	dot, err = frame.fp("plane field sum xyz", '+', dot, z)
	if err != nil {
		return 0, err
	}
	frame.phase = "plane field sign"
	negativeDistance := dot < 0
	frame.phase = "plane field decay"
	decay := gravity.decay
	if !finiteBirth(decay) {
		return 0, errors.New("Gravity Decay exceeds its finite external profile")
	}
	argument, err := gravityCurrentFP('*', dot, float64(decay))
	if err != nil {
		return 0, err
	}
	if !negativeDistance {
		frame.phase = "plane field negate"
		argument = -argument
	}
	frame.phase = "plane field argument"
	return float32(argument), nil
}

func (frame *particleGravityFrame) gravityCurrentDecayNoiseVelocity(descriptions []nap.NIFParticleDescription, base, noise [3]float32, factor particlemath.GravityRegister, at float32) error {
	x, err := frame.reg("plane field scale x", '*', factor, float64(base[0]))
	if err != nil {
		return err
	}
	frame.phase = "plane field advance description"
	frame.descriptionCursor++
	frame.phase = "plane field advance position"
	frame.positionCursor++
	frame.phase = "plane field decrement count"
	frame.remaining--
	yWide, err := frame.reg("plane field scale y", '*', factor, float64(base[1]))
	if err != nil {
		return err
	}
	frame.phase = "plane field round y"
	y := yWide.Float32()
	zWide, err := frame.reg("plane field scale z", '*', factor, float64(base[2]))
	if err != nil {
		return err
	}
	frame.phase = "plane field round z"
	z := zWide.Float32()
	x, err = frame.reg("plane field add noise x", '+', x, float64(noise[0]))
	if err != nil {
		return err
	}
	ySum, err := frame.fp("plane field add noise y", '+', float64(y), float64(noise[1]))
	if err != nil {
		return err
	}
	zSum, err := frame.fp("plane field add noise z", '+', float64(z), float64(noise[2]))
	if err != nil {
		return err
	}
	frame.phase = "plane field round sum z"
	zStored := float32(zSum)
	frame.phase = "plane field time"
	if !finiteBirth(at) {
		return errors.New("Gravity Time exceeds its finite external profile")
	}
	frame.phase = "plane field last update"
	if int(frame.index) >= len(descriptions) {
		return errors.New("Gravity LastUpdate lacks reached Description storage")
	}
	description := &descriptions[frame.index]
	last := description.LastUpdate
	if !finiteBirth(last) {
		return errors.New("Gravity LastUpdate exceeds its finite external profile")
	}
	elapsedWide, err := gravityCurrentFP('-', float64(at), float64(last))
	if err != nil {
		return err
	}
	frame.phase = "plane field elapsed"
	elapsed := float32(elapsedWide)
	xWide, err := frame.reg("plane field integrate x", '*', x, float64(elapsed))
	if err != nil {
		return err
	}
	frame.phase = "plane field round increment x"
	xStored := xWide.Float32()
	yIncrement, err := frame.fp("plane field integrate y", '*', ySum, float64(elapsed))
	if err != nil {
		return err
	}
	zIncrement, err := frame.fp("plane field integrate z", '*', float64(zStored), float64(elapsed))
	if err != nil {
		return err
	}
	increment := [3]float64{float64(xStored), yIncrement, zIncrement}
	load := [3]string{"plane field read velocity x", "plane field read velocity y", "plane field read velocity z"}
	store := [3]string{"plane field write velocity x", "plane field write velocity y", "plane field write velocity z"}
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
		value, err := gravityCurrentFP('+', increment[axis], float64(previous))
		if err != nil {
			return err
		}
		frame.phase = store[axis]
		switch axis {
		case 0:
			description.Velocity.X = float32(value)
		case 1:
			description.Velocity.Y = float32(value)
		case 2:
			description.Velocity.Z = float32(value)
		}
	}
	return nil
}
