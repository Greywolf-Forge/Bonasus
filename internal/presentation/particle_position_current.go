// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particlePositionFrame struct {
	capturedData       nap.CurrentParticleDataReference
	operand            particleDataOperand
	index              uint16
	cursor             uint32
	phase              string
	delta              float64
	xProduct           float64
	yProduct, zProduct float32
}

type particlePositionPrefixError struct {
	cause error
	frame *particlePositionFrame
}

func (e *particlePositionPrefixError) Error() string {
	return fmt.Sprintf("NiPSysPositionModifier %s particle%d: %v", e.frame.phase, e.frame.index, e.cause)
}
func (e *particlePositionPrefixError) Unwrap() error { return e.cause }

func updateCurrentParticlePosition(capturedData nap.CurrentParticleDataReference, at float32) error {
	return updateParticlePosition(particleDataOperand{physical: capturedData}, at)
}

func updateParticlePosition(operand particleDataOperand, at float32) (returned error) {
	frame := &particlePositionFrame{capturedData: operand.physical, operand: operand, phase: "motion get data"}
	defer func() {
		if returned != nil {
			returned = &particlePositionPrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := operand.borrow()
	if err != nil {
		return err
	}
	frame.phase = "motion publish"
	if err := data.Publish(); err != nil {
		return err
	}
	frame.phase = "motion refresh data"
	data, err = operand.borrow()
	if err != nil {
		return err
	}
	descriptions := data.Descriptions
	frame.phase = "motion active count"

	for uint16(frame.cursor) < data.Active {
		frame.phase = "motion load time"
		if !finiteBirth(at) {
			return errors.New("time exceeds the finite PC24 operand contract")
		}
		frame.phase = "motion get positions"
		positions := data.Positions
		frame.index = uint16(frame.cursor)
		frame.phase = "motion last update"
		if int(frame.index) >= len(descriptions) {
			return errors.New("LastUpdate lacks reached Description storage")
		}
		last := descriptions[frame.index].LastUpdate
		if !finiteBirth(last) {
			return errors.New("LastUpdate exceeds the finite PC24 operand contract")
		}
		frame.delta = pc24.Sub(float64(at), float64(last))
		frame.phase = "motion advance"
		frame.cursor++

		frame.phase = "motion velocity x"
		velocityX := descriptions[frame.index].Velocity.X
		if !finiteBirth(velocityX) {
			return errors.New("Velocity.X exceeds the finite PC24 operand contract")
		}
		frame.xProduct = pc24.Mul(frame.delta, float64(velocityX))
		frame.phase = "motion velocity y"
		velocityY := descriptions[frame.index].Velocity.Y
		if !finiteBirth(velocityY) {
			return errors.New("Velocity.Y exceeds the finite PC24 operand contract")
		}
		yProduct := pc24.Mul(frame.delta, float64(velocityY))
		frame.phase = "motion delta y"
		frame.yProduct = float32(yProduct)
		frame.phase = "motion velocity z"
		velocityZ := descriptions[frame.index].Velocity.Z
		if !finiteBirth(velocityZ) {
			return errors.New("Velocity.Z exceeds the finite PC24 operand contract")
		}
		zProduct := pc24.Mul(frame.delta, float64(velocityZ))
		frame.phase = "motion delta z"
		frame.zProduct = float32(zProduct)

		frame.phase = "motion read x"
		if int(frame.index) >= len(positions) {
			return errors.New("Position.X lacks reached Positions storage")
		}
		oldX := positions[frame.index].X
		if !finiteBirth(oldX) {
			return errors.New("Position.X exceeds the finite PC24 operand contract")
		}
		x := pc24.Add(frame.xProduct, float64(oldX))
		frame.phase = "motion write x"
		positions[frame.index].X = float32(x)
		frame.phase = "motion read y"
		oldY := positions[frame.index].Y
		if !finiteBirth(oldY) {
			return errors.New("Position.Y exceeds the finite PC24 operand contract")
		}
		y := pc24.Add(float64(frame.yProduct), float64(oldY))
		frame.phase = "motion write y"
		positions[frame.index].Y = float32(y)
		frame.phase = "motion read z"
		oldZ := positions[frame.index].Z
		if !finiteBirth(oldZ) {
			return errors.New("Position.Z exceeds the finite PC24 operand contract")
		}
		z := pc24.Add(float64(frame.zProduct), float64(oldZ))
		frame.phase = "motion write z"
		positions[frame.index].Z = float32(z)
		frame.phase = "motion store time"
		descriptions[frame.index].LastUpdate = at
		frame.phase = "motion finish"
	}
	return nil
}
