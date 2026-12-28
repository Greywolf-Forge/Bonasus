// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/nap"
	"bonasusx5/internal/particlemath"
	"bonasusx5/internal/pc24"
)

type particleSpawnVelocityBoundary struct {
	direction, velocity [3]float32
	matrix, orientation [9]float32
	selector            float64
	cause               error
}

func (e *particleSpawnVelocityBoundary) Error() string {
	return fmt.Sprintf("Spawn retains computed child velocity before unfinished suffix: %v", e.cause)
}

func (e *particleSpawnVelocityBoundary) Unwrap() error { return e.cause }

func spawnFiniteMatrix(matrix [9]float32) bool {
	for _, v := range matrix {
		if !finiteBirth(v) {
			return false
		}
	}
	return true
}

func spawnFiniteSpill(value float64, field string) (float32, error) {
	stored := float32(value)
	if !finiteBirth(stored) {
		return 0, fmt.Errorf("Spawn %s store exceeds its qualified finite domain", field)
	}
	return stored, nil
}

func spawnScaleMatrix(matrix [9]float32, scale float32, field string) ([9]float32, error) {
	if !spawnFiniteMatrix(matrix) || !finiteBirth(scale) {
		return [9]float32{}, fmt.Errorf("Spawn %s operands exceed their qualified finite domain", field)
	}
	out := pc24.ScaledRotation(matrix, scale)
	if !spawnFiniteMatrix(out) {
		return [9]float32{}, fmt.Errorf("Spawn %s stores exceed their qualified finite domain", field)
	}
	return out, nil
}

func spawnAddMatrix(left, right [9]float32, subtract bool) (out [9]float32, err error) {
	for i := range out {
		if !finiteBirth(left[i]) || !finiteBirth(right[i]) {
			return out, errors.New("Spawn reached matrix Add/Sub operand exceeds its qualified finite domain")
		}
		var value float64
		if subtract {
			value = pc24.Sub(float64(left[i]), float64(right[i]))
		} else {
			value = pc24.Add(float64(left[i]), float64(right[i]))
		}
		out[i], err = spawnFiniteSpill(value, "matrix Add/Sub")
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func (p particleColliderModifierPointer) spawnChildVelocity(now float32, scalars *particleSpawnScalarBoundary, velocity [3]float32, activeProcess *ParticleProcess, activeImport *nap.CurrentImport, child *particleSpawnChildStorage) error {
	if !finiteBirth(scalars.theta) || math.IsNaN(scalars.phi) || math.IsInf(scalars.phi, 0) || math.Abs(float64(scalars.theta)) >= 0x1p63 || math.Abs(scalars.phi) >= 0x1p63 {
		return errors.New("particle spawn: direction angles exceed x87 range")
	}
	x, y, z := particlemath.SpawnDirection(scalars.theta, scalars.phi)
	direction := [3]float32{x, y, z}
	if !particleSpawnFiniteVector(direction) {
		return errors.New("particle spawn: x87 direction calculation unavailable")
	}

	vx, vy, vz := float64(velocity[0]), float64(velocity[1]), float64(velocity[2])
	k := [9]float32{0, 0, -velocity[0], 0, 0, -velocity[1], velocity[0], velocity[1], 0}
	dx, dy, dz := float64(x), float64(y), float64(z)
	firstProduct := pc24.Mul(dy, vz)

	if activeImport == nil {
		return errors.New("particle spawn: import lacks a rotation basis")
	}
	matrix, err := activeImport.Tree().ReadCurrentProcessTextureMatrix()
	if err != nil {
		return err
	}
	cx := pc24.Sub(firstProduct, pc24.Mul(dz, vy))
	cy := pc24.Sub(pc24.Mul(dz, vx), pc24.Mul(dx, vz))
	cz := pc24.Sub(pc24.Mul(dx, vy), pc24.Mul(dy, vx))
	h := pc24.Add(pc24.Add(pc24.Mul(-vx, cy), pc24.Mul(cx, vy)), pc24.Mul(cz, 0))
	epsilon := float64(math.Float32frombits(0x38d1b717))
	orientation := matrix
	if h > epsilon || h < -epsilon {

		r, err := spawnFiniteSpill(pc24.Div(1, float64(scalars.norm)), "inverse norm")
		if err != nil {
			return err
		}
		numerator := pc24.Sub(float64(scalars.norm), vz)
		denominator := pc24.Add(pc24.Mul(vy, vy), pc24.Mul(vx, vx))
		a, err := spawnFiniteSpill(pc24.Div(numerator, denominator), "orientation coefficient")
		if err != nil {
			return err
		}
		subtract := h < -epsilon
		aK, err := spawnScaleMatrix(k, a, "coefficient matrix")
		if err != nil {
			return err
		}
		inner, err := spawnAddMatrix(matrix, aK, subtract)
		if err != nil {
			return err
		}
		product := lsystem.MultiplyInstanceRotations(k, inner, lsystem.DefinitionPrecision24)
		if !spawnFiniteMatrix(product) {
			return errors.New("Spawn reached matrix product stores exceed their qualified finite domain")
		}
		scaled, err := spawnScaleMatrix(product, r, "inverse norm matrix")
		if err != nil {
			return err
		}
		orientation, err = spawnAddMatrix(matrix, scaled, subtract)
		if err != nil {
			return err
		}
	} else if velocity[2] < 0 {

		orientation = [9]float32{-1, 0, 0, 0, -1, 0, 0, 0, -1}
	}

	scaled, err := spawnScaleMatrix(orientation, scalars.speed, "speed matrix")
	if err != nil {
		return err
	}
	childVelocity := lsystem.RotateInstanceVector(scaled, direction, lsystem.DefinitionPrecision24)
	if !particleSpawnFiniteVector(childVelocity) {
		return errors.New("Spawn reached child velocity stores exceed their qualified finite domain")
	}
	state := &particleSpawnVelocityBoundary{direction: direction, velocity: childVelocity, matrix: matrix, orientation: orientation, selector: h}
	state.cause = p.spawnChildStores(now, scalars.deltaTime, childVelocity, activeProcess, child)
	if state.cause == nil {
		return nil
	}
	return state
}
