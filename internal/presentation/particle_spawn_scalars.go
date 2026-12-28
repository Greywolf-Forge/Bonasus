// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleSpawnScalarBoundary struct {
	deltaTime, norm, speed, theta float32
	phi                           float64
	cause                         error
}

func (e *particleSpawnScalarBoundary) Error() string {
	return fmt.Sprintf("Spawn retains its scalar prefix before unfinished child suffix: %v", e.cause)
}

func (e *particleSpawnScalarBoundary) Unwrap() error { return e.cause }

func spawnNormalSpill(value float64, field string) (float32, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) || value != 0 && (math.Abs(value) < 0x1p-126 || math.Abs(value) > math.MaxFloat32) {
		return 0, fmt.Errorf("Spawn %s spill exceeds its qualified normal-or-zero domain", field)
	}
	return float32(value), nil
}

func (p particleColliderModifierPointer) spawnChildScalars(now, contactTime float32, velocity [3]float32, activeProcess *ParticleProcess, activeImport *nap.CurrentImport, child *particleSpawnChildStorage) error {

	if !finiteBirth(now) || !finiteBirth(contactTime) {
		return errors.New("Spawn child time difference exceeds its qualified finite domain")
	}
	delta, err := spawnNormalSpill(pc24.Sub(float64(now), float64(contactTime)), "time difference")
	if err != nil {
		return err
	}

	if !particleSpawnFiniteVector(velocity) {
		return errors.New("Spawn child velocity norm exceeds its qualified finite domain")
	}
	x, y, z := float64(velocity[0]), float64(velocity[1]), float64(velocity[2])
	sum := pc24.Add(pc24.Mul(z, z), pc24.Mul(y, y))
	sum = pc24.Add(sum, pc24.Mul(x, x))
	norm, err := spawnNormalSpill(pc24.Sqrt(sum), "velocity norm")
	if err != nil {
		return err
	}
	q := float64(math.Float32frombits(0x38000100))
	random := activeProcess.Random()
	draw, err := spawnDraw(random)
	if err != nil {
		return err
	}
	variation := p.owner.modifierLinks.inputs[p.record].spawn.speedVariation
	if !finiteBirth(variation) {
		return errors.New("Spawn SpeedVariation exceeds its qualified finite domain after child rand1")
	}
	speed := pc24.Mul(float64(draw), float64(variation))
	speed = pc24.Mul(speed, q)
	speed = pc24.Add(speed, 1)
	speed = pc24.Mul(speed, float64(norm))
	storedSpeed, err := spawnNormalSpill(speed, "varied speed")
	if err != nil {
		return err
	}
	draw, err = spawnDraw(random)
	if err != nil {
		return err
	}
	direction := p.owner.modifierLinks.inputs[p.record].spawn.directionVariation
	if !finiteBirth(direction) {
		return errors.New("Spawn DirectionVariation exceeds its qualified finite domain after child rand2")
	}
	theta := pc24.Mul(float64(draw), float64(direction))
	globals, ok := activeProcess.Globals()
	if !ok {
		return errors.New("Spawn theta requires the active process current Pi")
	}
	if !finiteBirth(globals.Pi) {
		return errors.New("Spawn current Pi exceeds its qualified finite domain after child rand2")
	}
	theta = pc24.Mul(theta, float64(globals.Pi))
	theta = pc24.Mul(theta, q)
	storedTheta, err := spawnNormalSpill(theta, "theta")
	if err != nil {
		return err
	}
	draw, err = spawnDraw(random)
	if err != nil {
		return err
	}
	globals, ok = activeProcess.Globals()
	if !ok {
		return errors.New("Spawn phi requires the active process current TwoPi")
	}
	if !finiteBirth(globals.TwoPi) {
		return errors.New("Spawn current TwoPi exceeds its qualified finite domain after child rand3")
	}
	phi := pc24.Mul(float64(draw), float64(globals.TwoPi))
	phi = pc24.Mul(phi, q)
	state := &particleSpawnScalarBoundary{deltaTime: delta, norm: norm, speed: storedSpeed, theta: storedTheta, phi: phi}
	state.cause = p.spawnChildVelocity(now, state, velocity, activeProcess, activeImport, child)
	if state.cause == nil {
		return nil
	}
	return state
}
