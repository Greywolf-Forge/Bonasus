// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
)

type particleRotationCurrent struct {
	speed, speedVariation       float32
	angle, angleVariation       float32
	axis                        nap.NIFVec3
	randomAxis, randomSpeedSign byte
}

func newParticleRotationCurrent(axis nap.NIFVec3) particleRotationCurrent {
	return particleRotationCurrent{axis: axis, randomAxis: 1}
}

func (r *particleRotationCurrent) load(source *nap.NIFParticleRotation) {
	r.speed, r.speedVariation = source.InitialSpeed, source.SpeedVariation
	r.angle, r.angleVariation = source.InitialAngle, source.AngleVariation
	r.axis = source.Axis
	r.randomAxis, r.randomSpeedSign = 0, 0
	if source.RandomAxis {
		r.randomAxis = 1
	}
	if source.RandomSpeedSign {
		r.randomSpeedSign = 1
	}
}

func (e *ParticleInstance) requireCurrentRotation(record int32, field string) error {
	if _, ok := e.modifierLinks.inputs[record]; !ok {
		return fmt.Errorf("NiPSysRotationModifier %s lacks its current physical fields", field)
	}
	return nil
}

func (e *ParticleInstance) initializeCurrentRotation(record int32, reference nap.CurrentParticleDataReference, slot uint16, activeProcess *ParticleProcess) error {
	return e.initializeRotationOperand(record, particleDataOperand{physical: reference}, slot, particleInitialization{ParticleProcess: activeProcess})
}

type particleInitialization struct {
	*ParticleProcess
	draws *int
}

func (p particleInitialization) draw(random *graphicscrt.Stream) (uint16, error) {
	v, err := spawnDraw(random)
	if err == nil && p.draws != nil {
		(*p.draws)++
	}
	return v, err
}

func (e *ParticleInstance) initializeRotationOperand(record int32, operand particleDataOperand, slot uint16, activeProcess particleInitialization) error {
	data, err := operand.borrow()
	if err != nil {
		return fmt.Errorf("rotation modifier: axis data: %w", err)
	}
	axes := data.Axes
	if axes != nil {
		if err := e.requireCurrentRotation(record, "rotation modifier: random axis setting"); err != nil {
			return err
		}
		if e.modifierLinks.inputs[record].rotation.randomAxis != 0 {
			if err := initializeRandomRotationAxis(axes, slot, activeProcess); err != nil {
				return err
			}
		} else {
			if int(slot) >= len(axes) {
				return errors.New("rotation modifier: fixed axis has no storage")
			}
			axes[slot].X = e.modifierLinks.inputs[record].rotation.axis.X
			axes[slot].Y = e.modifierLinks.inputs[record].rotation.axis.Y
			axes[slot].Z = e.modifierLinks.inputs[record].rotation.axis.Z
		}
	}
	angles := data.Angles
	if angles == nil {
		return nil
	}
	random := activeProcess.Random()
	if random == nil {
		return &particleSpawnRandomFailure{cause: errors.New("rotation modifier: angle draw needs the graphics random stream")}
	}
	draw, err := activeProcess.draw(random)
	if err != nil {
		return fmt.Errorf("rotation modifier: angle draw: %w", err)
	}
	two := float64(math.Float32frombits(0x38800100))
	angle := pc24.Sub(pc24.Mul(float64(draw), two), 1)
	if err := e.requireCurrentRotation(record, "rotation modifier: angle variation setting"); err != nil {
		return err
	}
	variation := e.modifierLinks.inputs[record].rotation.angleVariation
	if !finiteBirth(variation) {
		return errors.New("rotation modifier: angle variation must be finite")
	}
	angle = pc24.Mul(angle, float64(variation))
	initial := e.modifierLinks.inputs[record].rotation.angle
	if !finiteBirth(initial) {
		return errors.New("rotation modifier: initial angle must be finite")
	}
	angle = pc24.Add(angle, float64(initial))
	storedAngle, err := spawnFiniteSpill(angle, "rotation modifier: compute angle")
	if err != nil {
		return err
	}
	if int(slot) >= len(angles) {
		return errors.New("rotation modifier: angle storage is missing")
	}
	angles[slot] = storedAngle

	draw, err = activeProcess.draw(random)
	if err != nil {
		return fmt.Errorf("rotation modifier: speed draw: %w", err)
	}
	if err := e.requireCurrentRotation(record, "rotation modifier: random sign setting"); err != nil {
		return err
	}
	randomSign := e.modifierLinks.inputs[record].rotation.randomSpeedSign
	speed := pc24.Sub(pc24.Mul(float64(draw), two), 1)
	variation = e.modifierLinks.inputs[record].rotation.speedVariation
	if !finiteBirth(variation) {
		return errors.New("rotation modifier: speed variation must be finite")
	}
	speed = pc24.Mul(speed, float64(variation))
	initial = e.modifierLinks.inputs[record].rotation.speed
	if !finiteBirth(initial) {
		return errors.New("rotation modifier: initial speed must be finite")
	}
	speed = pc24.Add(speed, float64(initial))
	storedSpeed, err := spawnFiniteSpill(speed, "rotation modifier: compute speed")
	if err != nil {
		return err
	}

	if randomSign != 0 {
		draw, err = activeProcess.draw(random)
		if err != nil {
			return fmt.Errorf("rotation modifier: sign draw: %w", err)
		}
		normalized := pc24.Mul(float64(draw), float64(math.Float32frombits(0x38000100)))
		speed = float64(storedSpeed)
		if normalized <= .5 {
			speed = -speed
		}
	}
	speeds := data.RotationSpeeds
	if int(slot) >= len(speeds) {
		return errors.New("rotation modifier: speed storage is missing")
	}
	speeds[slot] = float32(speed)
	return nil
}

func initializeRandomRotationAxis(axes []nap.NIFVec3, slot uint16, activeProcess particleInitialization) error {
	random := activeProcess.Random()
	if random == nil {
		return &particleSpawnRandomFailure{cause: errors.New("rotation modifier: axis draw needs the graphics random stream")}
	}
	draw, err := activeProcess.draw(random)
	if err != nil {
		return fmt.Errorf("rotation modifier: polar draw: %w", err)
	}
	globals, ok := activeProcess.Globals()
	if !ok || !finiteBirth(globals.Pi) {
		return errors.New("rotation modifier: polar angle requires finite pi")
	}
	q := float64(math.Float32frombits(0x38000100))
	polar := pc24.Mul(pc24.Mul(float64(draw), float64(globals.Pi)), q)
	if math.IsNaN(polar) || math.IsInf(polar, 0) || math.Abs(polar) >= 0x1p63 {
		return errors.New("rotation modifier: polar angle exceeds x87 range")
	}
	z, radius := particlemath.RotationPolar(polar)
	if !finiteBirth(z) || !finiteBirth(radius) {
		return errors.New("rotation modifier: x87 polar calculation unavailable")
	}

	draw, err = activeProcess.draw(random)
	if err != nil {
		return fmt.Errorf("rotation modifier: azimuth draw: %w", err)
	}
	globals, ok = activeProcess.Globals()
	if !ok || !finiteBirth(globals.TwoPi) {
		return errors.New("rotation modifier: azimuth requires finite two pi")
	}
	azimuth := pc24.Mul(float64(draw), float64(globals.TwoPi))
	if int(slot) >= len(axes) {
		return errors.New("rotation modifier: random axis storage is missing")
	}
	axes[slot].Z = z
	azimuth = pc24.Mul(azimuth, q)
	if math.IsNaN(azimuth) || math.IsInf(azimuth, 0) || math.Abs(azimuth) >= 0x1p63 {
		return errors.New("rotation modifier: azimuth exceeds x87 range")
	}
	x := particlemath.RotationAzimuthCos(azimuth, radius)
	if !finiteBirth(x) {
		return errors.New("rotation modifier: x87 cosine unavailable")
	}
	axes[slot].X = x
	y := particlemath.RotationAzimuthSin(azimuth, radius)
	if !finiteBirth(y) {
		return errors.New("rotation modifier: x87 sine unavailable")
	}
	axes[slot].Y = y
	return nil
}
