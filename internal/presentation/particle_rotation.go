// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/pc24"
)

func (s *particleEmitter) rotation(at float32) error {
	var process *ParticleProcess
	if s.parent != nil {
		process = s.parent.process
	}
	return updateParticleRotation(s.data, at, process)
}

func updateParticleRotation(data *ParticleData, at float32, process *ParticleProcess) error {
	if data == nil {
		return errors.New("particle rotation: missing data")
	}
	angles := data.Angles
	if angles == nil {
		return nil
	}
	speeds := data.RotationSpeeds
	if data.Active == 0 {
		return nil
	}
	if process == nil {
		return errors.New("particle rotation: process cache is unavailable")
	}
	process.rotationMu.Lock()
	defer process.rotationMu.Unlock()
	flags := process.rotationFlags
	const wrapLimit uint32 = 1 << 20
	var completedWraps uint32
	for cursor := uint32(0); ; {
		if !finiteBirth(at) {
			return errors.New("particle rotation: time must be finite")
		}
		index := uint16(cursor)
		initialize := flags&1 == 0
		descriptions := data.Descriptions
		if int(index) >= len(descriptions) {
			return fmt.Errorf("particle rotation: last update %d has no description", index)
		}
		last := descriptions[index].LastUpdate
		if !finiteBirth(last) {
			return errors.New("particle rotation: last update must be finite")
		}
		delta := pc24.Sub(float64(at), float64(last))
		if int(index) >= len(speeds) {
			return fmt.Errorf("particle rotation: speed %d has no storage", index)
		}
		speed := speeds[index]
		if !finiteBirth(speed) {
			return errors.New("particle rotation: speed must be finite")
		}
		product := pc24.Mul(delta, float64(speed))
		if int(index) >= len(angles) {
			return fmt.Errorf("particle rotation: angle %d has no storage", index)
		}
		beforeAngle := angles[index]
		if !finiteBirth(beforeAngle) {
			return errors.New("particle rotation: angle must be finite")
		}
		wide := pc24.Add(product, float64(beforeAngle))
		angles[index] = float32(wide)
		if initialize {
			globals, ok := process.Globals()
			if !ok || !finiteBirth(globals.Pi) {
				return errors.New("particle rotation: pi must be finite")
			}
			flags |= 1
			process.rotationThreshold = float32(pc24.Mul(float64(globals.Pi), 10))
		}
		if wide > float64(process.rotationThreshold) {
			angles[index] = 0
		} else {
			globals, ok := process.Globals()
			if !ok || !finiteBirth(globals.TwoPi) {
				return errors.New("particle rotation: initial period must be finite")
			}
			if wide > float64(globals.TwoPi) {
				for {

					if completedWraps == wrapLimit {
						return errors.New("particle rotation: wrap iteration limit exceeded")
					}
					before := angles[index]
					globals, ok = process.Globals()
					if !ok || !finiteBirth(globals.TwoPi) {
						return errors.New("particle rotation: upper wrap period must be finite")
					}
					angles[index] = float32(pc24.Sub(float64(before), float64(globals.TwoPi)))
					completedWraps++
					after := angles[index]
					globals, ok = process.Globals()
					if !ok || !finiteBirth(globals.TwoPi) {
						return errors.New("particle rotation: lower wrap period must be finite")
					}
					if !(after > globals.TwoPi) {
						break
					}

					if !finiteBirth(before) || !finiteBirth(after) {
						return errors.New("particle rotation: angle wrap is non-finite")
					}
					if !(after < before) {
						return errors.New("particle rotation: angle wrapping stalled")
					}
				}
			}
		}
		cursor++
		if uint16(cursor) >= data.Active {
			break
		}
	}
	process.rotationFlags = flags
	return nil
}
