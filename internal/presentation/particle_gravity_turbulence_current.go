// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"
)

func (e *ParticleInstance) gravityCurrentPlanarTurbulence(frame *particleGravityFrame, gravity *particleGravityCurrent, data *ParticleData, at float32) error {
	frame.phase = "plane noise scale"
	scale := gravity.turbulenceScale
	if !finiteBirth(scale) {
		return errors.New("Gravity TurbulenceScale exceeds its finite external profile")
	}
	frame.phase = "plane noise turbulence"
	turbulence := gravity.turbulence
	if !finiteBirth(turbulence) {
		return errors.New("Gravity Turbulence exceeds its finite external profile")
	}
	amplitudeWide, err := gravityCurrentFP('*', float64(scale), float64(turbulence))
	if err != nil {
		return err
	}
	frame.phase = "plane noise descriptions"
	descriptions := data.Descriptions
	amplitudeWide, err = frame.fp("plane noise amplitude", '*', amplitudeWide, float64(math.Float32frombits(0x43fa0000)))
	if err != nil {
		return err
	}
	frame.phase = "plane noise round amplitude"
	amplitude := float32(amplitudeWide)
	frame.phase = "plane noise count"
	if frame.remaining == 0 {
		return nil
	}
	frame.phase = "plane noise stream"
	random := e.process.Random()
	var base [3]float32
	multiply := [3]string{"plane noise base x", "plane noise base y", "plane noise base z"}
	spill := [3]string{"plane noise round base x", "plane noise round base y", "plane noise round base z"}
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
		var noise [3]float64
		call := [3]string{"plane noise random x", "plane noise random y", "plane noise random z"}
		scalePhase := [3]string{"plane noise scale noise x", "plane noise scale noise y", "plane noise scale noise z"}
		biasPhase := [3]string{"plane noise bias noise x", "plane noise bias noise y", "plane noise bias noise z"}
		amplitudePhase := [3]string{"plane noise apply noise x", "plane noise apply noise y", "plane noise apply noise z"}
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
				frame.phase = "plane noise advance description"
				frame.descriptionCursor++
				frame.phase = "plane noise decrement count"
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
				frame.phase = [2]string{"plane noise round noise x", "plane noise round noise y"}[axis]
				noise[axis] = float64(float32(noise[axis]))
			}
		}
		xSum, err := frame.fp("plane noise sum x", '+', float64(base[0]), noise[0])
		if err != nil {
			return err
		}
		yWide, err := frame.fp("plane noise sum y", '+', float64(base[1]), noise[1])
		if err != nil {
			return err
		}
		frame.phase = "plane noise round y"
		ySum := float32(yWide)
		zWide, err := frame.fp("plane noise sum z", '+', float64(base[2]), noise[2])
		if err != nil {
			return err
		}
		frame.phase = "plane noise round z"
		zSum := float32(zWide)
		frame.phase = "plane noise time"
		if !finiteBirth(at) {
			return errors.New("Gravity Time exceeds its finite external profile")
		}
		frame.phase = "plane noise last update"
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
		frame.phase = "plane noise elapsed"
		elapsed := float32(elapsedWide)
		xIncrement, err := frame.fp("plane noise integrate x", '*', xSum, float64(elapsed))
		if err != nil {
			return err
		}
		yIncrement, err := frame.fp("plane noise integrate y", '*', float64(ySum), float64(elapsed))
		if err != nil {
			return err
		}
		zIncrement, err := frame.fp("plane noise integrate z", '*', float64(zSum), float64(elapsed))
		if err != nil {
			return err
		}
		frame.phase = "plane noise round increment z"
		zStored := float32(zIncrement)
		increment := [3]float64{xIncrement, yIncrement, float64(zStored)}
		load := [3]string{"plane noise read velocity x", "plane noise read velocity y", "plane noise read velocity z"}
		store := [3]string{"plane noise write velocity x", "plane noise write velocity y", "plane noise write velocity z"}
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
