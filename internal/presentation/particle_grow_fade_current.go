// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleGrowFadeFrame struct {
	capturedData nap.CurrentParticleDataReference
	operand      particleDataOperand
	record       int32
	index        uint16
	cursor       uint32
	generation   uint16
	phase        string

	growFactor    float32
	remainingLife float32
	fadeFactor    float64
	size          float64
}

type particleGrowFadePrefixError struct {
	cause error
	frame *particleGrowFadeFrame
}

func (e *particleGrowFadePrefixError) Error() string {
	return fmt.Sprintf("NiPSysGrowFadeModifier%d %s particle%d: %v", e.frame.record, e.frame.phase, e.frame.index, e.cause)
}
func (e *particleGrowFadePrefixError) Unwrap() error { return e.cause }

func (e *ParticleInstance) updateCurrentGrowFade(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleGrowFade(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleGrowFade(record int32, operand particleDataOperand, _ float32) (returned error) {
	frame := &particleGrowFadeFrame{capturedData: operand.physical, operand: operand, record: record, phase: "size read data"}
	defer func() {
		if returned != nil {
			returned = &particleGrowFadePrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := operand.borrow()
	if err != nil {
		return err
	}
	frame.phase = "size active count"

	for uint16(frame.cursor) < data.Active {
		frame.phase = "size get descriptions"
		descriptions := data.Descriptions
		frame.phase = "size select particle"
		frame.index = uint16(frame.cursor)
		frame.phase = "size check index"
		if int(frame.index) >= len(descriptions) {
			return errors.New("Generation lacks reached Description storage")
		}
		frame.generation = descriptions[frame.index].Generation

		frame.phase = "size growth generation"
		input, err := operand.growFade(e, record)
		if err != nil {
			return err
		}
		growMatches := frame.generation == input.growGeneration
		frame.phase = "size growth default"
		frame.growFactor = 1
		if growMatches {
			frame.phase = "size growth age"
			age := descriptions[frame.index].Age
			if !finiteBirth(age) {
				return errors.New("Age exceeds the finite PC24 operand contract")
			}
			frame.phase = "size growth duration"
			input, err = operand.growFade(e, record)
			if err != nil {
				return err
			}
			growTime := input.growTime
			if !finiteBirth(growTime) {
				return errors.New("GrowTime exceeds the finite PC24 operand contract")
			}
			if age < growTime {
				frame.phase = "size check growth divisor"
				input, err = operand.growFade(e, record)
				if err != nil {
					return err
				}
				growTime = input.growTime
				if !finiteBirth(growTime) {
					return errors.New("GrowTime exceeds the finite PC24 operand contract")
				}
				if growTime != 0 {
					frame.phase = "size reread growth age"
					age = descriptions[frame.index].Age
					if !finiteBirth(age) {
						return errors.New("Age exceeds the finite PC24 operand contract")
					}
					frame.phase = "size divide by growth time"
					input, err = operand.growFade(e, record)
					if err != nil {
						return err
					}
					growTime = input.growTime
					if !finiteBirth(growTime) {
						return errors.New("GrowTime exceeds the finite PC24 operand contract")
					}
					quotient := pc24.Div(float64(age), float64(growTime))
					frame.phase = "size growth factor"
					frame.growFactor = float32(quotient)
				}
			}
		}

		frame.phase = "size fade generation"
		input, err = operand.growFade(e, record)
		if err != nil {
			return err
		}
		fadeMatches := frame.generation == input.fadeGeneration
		frame.phase = "size fade default"
		frame.fadeFactor = 1

		frame.phase = "size lifespan"
		lifespan := descriptions[frame.index].Lifespan
		if !finiteBirth(lifespan) {
			return errors.New("Lifespan exceeds the finite PC24 operand contract")
		}
		frame.phase = "size fade age"
		age := descriptions[frame.index].Age
		if !finiteBirth(age) {
			return errors.New("Age exceeds the finite PC24 operand contract")
		}
		remaining := pc24.Sub(float64(lifespan), float64(age))
		frame.phase = "size remaining life"
		frame.remainingLife = float32(remaining)
		if fadeMatches {
			frame.phase = "size fade duration"
			input, err = operand.growFade(e, record)
			if err != nil {
				return err
			}
			fadeTime := input.fadeTime
			if !finiteBirth(fadeTime) {
				return errors.New("FadeTime exceeds the finite PC24 operand contract")
			}
			if frame.remainingLife < fadeTime {
				frame.phase = "size check fade divisor"
				input, err = operand.growFade(e, record)
				if err != nil {
					return err
				}
				fadeTime = input.fadeTime
				if !finiteBirth(fadeTime) {
					return errors.New("FadeTime exceeds the finite PC24 operand contract")
				}
				if fadeTime != 0 {
					frame.phase = "size fade ratio"
					input, err = operand.growFade(e, record)
					if err != nil {
						return err
					}
					fadeTime = input.fadeTime
					if !finiteBirth(fadeTime) {
						return errors.New("FadeTime exceeds the finite PC24 operand contract")
					}
					frame.fadeFactor = pc24.Div(float64(frame.remainingLife), float64(fadeTime))
				}
			}
		}
		frame.phase = "size combine factors"
		frame.size = frame.fadeFactor
		if frame.size > float64(frame.growFactor) {
			frame.size = float64(frame.growFactor)
		}
		frame.phase = "size clamp minimum"
		minimum := float64(math.Float32frombits(0x38d1b717))
		if frame.size < minimum {
			frame.size = minimum
		}

		frame.phase = "size read sizes"
		sizes := data.Sizes
		frame.phase = "size advance"
		frame.cursor++
		frame.phase = "size write size"
		if int(frame.index) >= len(sizes) {
			return errors.New("Size lacks reached Sizes storage")
		}
		sizes[frame.index] = float32(frame.size)
		frame.phase = "size refresh active count"
	}
	return nil
}
