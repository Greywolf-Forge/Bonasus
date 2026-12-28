// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

func (e *ParticleInstance) gravityCurrentSphericalTurbulence(frame *particleGravityFrame, gravity *particleGravityCurrent, data *ParticleData, origin [3]float32, at float32) error {
	frame.phase = "radial noise scale"
	scale := gravity.turbulenceScale
	if !finiteBirth(scale) {
		return errors.New("Gravity TurbulenceScale exceeds its finite external profile")
	}
	frame.phase = "radial noise turbulence"
	turbulence := gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	amplitudeWide, err := gravityCurrentFP('*', float64(scale), float64(turbulence))
	if err != nil {
		return err
	}
	frame.phase = "radial noise descriptions"
	descriptions := data.Descriptions
	frame.phase = "radial noise positions"
	positions := data.Positions
	amplitudeWide, err = frame.fp("radial noise amplitude", '*', amplitudeWide, float64(math.Float32frombits(0x43fa0000)))
	if err != nil {
		return err
	}
	frame.phase = "radial noise round amplitude"
	amplitude := float32(amplitudeWide)
	frame.phase = "radial noise count"
	if frame.remaining == 0 {
		return nil
	}
	frame.phase = "radial noise stream"
	random := e.process.Random()
	for frame.remaining != 0 {
		frame.index = uint16(frame.descriptionCursor)
		if err := frame.gravityCurrentSphericalTurbulenceDelta(positions, origin); err != nil {
			return err
		}

		if err := frame.normalize("radial noise normalize"); err != nil {
			return err
		}
		var noise [3]float64
		call := [3]string{"radial noise random x", "radial noise random y", "radial noise random z"}
		scalePhase := [3]string{"radial noise scale noise x", "radial noise scale noise y", "radial noise scale noise z"}
		biasPhase := [3]string{"radial noise bias noise x", "radial noise bias noise y", "radial noise bias noise z"}
		amplitudePhase := [3]string{"radial noise apply noise x", "radial noise apply noise y", "radial noise apply noise z"}
		for axis := range 3 {
			frame.phase = call[axis]
			if random == nil {
				return &particleSpawnRandomFailure{cause: errors.New("Gravity rand lacks its executing process CRT stream")}
			}
			draw, err := spawnDraw(random)
			if err != nil {
				return err
			}
			if axis == 2 {
				frame.phase = "radial noise advance description"
				frame.descriptionCursor++
				frame.phase = "radial noise advance position"
				frame.positionCursor++
				frame.phase = "radial noise decrement count"
				frame.remaining--
			}
			value, err := frame.fp(scalePhase[axis], '*', float64(draw), float64(math.Float32frombits(0x38800100)))
			if err != nil {
				return err
			}
			value, err = frame.fp(biasPhase[axis], '-', value, float64(math.Float32frombits(0x3f800000)))
			if err != nil {
				return err
			}
			noise[axis], err = frame.fp(amplitudePhase[axis], '*', value, float64(amplitude))
			if err != nil {
				return err
			}
			if axis < 2 {
				frame.phase = [2]string{"radial noise round noise x", "radial noise round noise y"}[axis]
				noise[axis] = float64(float32(noise[axis]))
			}
		}
		xBase, err := frame.fp("radial noise base x", '*', float64(frame.radial[0]), float64(frame.K))
		if err != nil {
			return err
		}
		yBase, err := frame.fp("radial noise base y", '*', float64(frame.radial[1]), float64(frame.K))
		if err != nil {
			return err
		}
		zWide, err := frame.fp("radial noise base z", '*', float64(frame.radial[2]), float64(frame.K))
		if err != nil {
			return err
		}
		frame.phase = "radial noise round base z"
		zBase := float32(zWide)
		xWide, err := frame.fp("radial noise sum x", '+', xBase, noise[0])
		if err != nil {
			return err
		}
		frame.phase = "radial noise round x"
		xSum := float32(xWide)
		ySum, err := frame.fp("radial noise sum y", '+', yBase, noise[1])
		if err != nil {
			return err
		}
		zWide, err = frame.fp("radial noise sum z", '+', float64(zBase), noise[2])
		if err != nil {
			return err
		}
		frame.phase = "radial noise round z"
		zSum := float32(zWide)
		frame.phase = "radial noise time"
		if !finiteBirth(at) {
			return errors.New("Gravity Time exceeds its finite external profile")
		}
		frame.phase = "radial noise last update"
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
		frame.phase = "radial noise elapsed"
		elapsed := float32(elapsedWide)
		xWide, err = frame.fp("radial noise integrate x", '*', float64(xSum), float64(elapsed))
		if err != nil {
			return err
		}
		frame.phase = "radial noise round increment x"
		xIncrement := float32(xWide)
		yIncrement, err := frame.fp("radial noise integrate y", '*', ySum, float64(elapsed))
		if err != nil {
			return err
		}
		zIncrement, err := frame.fp("radial noise integrate z", '*', float64(zSum), float64(elapsed))
		if err != nil {
			return err
		}
		increment := [3]float64{float64(xIncrement), yIncrement, zIncrement}
		load := [3]string{"radial noise read velocity x", "radial noise read velocity y", "radial noise read velocity z"}
		store := [3]string{"radial noise write velocity x", "radial noise write velocity y", "radial noise write velocity z"}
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
	}
	return nil
}

func (frame *particleGravityFrame) gravityCurrentSphericalTurbulenceDelta(positions []nap.NIFVec3, origin [3]float32) error {
	load := [3]string{"radial noise position x", "radial noise position y", "radial noise position z"}
	sub := [3]string{"radial noise offset x", "radial noise offset y", "radial noise offset z"}
	spill := [3]string{"radial noise round offset x", "radial noise round offset y", "radial noise round offset z"}
	for axis := range 3 {
		frame.phase = load[axis]
		local := float64(origin[axis])
		if math.IsNaN(local) {
			return errors.New("Gravity consumes NaN in its local G")
		}
		frame.phase = sub[axis]
		if uint64(frame.positionCursor) >= uint64(len(positions)) {
			return errors.New("Gravity Position lacks reached storage")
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
			return errors.New("Gravity Position exceeds its finite external profile")
		}
		delta, err := gravityCurrentFP('-', local, float64(value))
		if err != nil {
			return err
		}
		frame.phase = spill[axis]
		frame.radial[axis] = float32(delta)
	}
	return nil
}
