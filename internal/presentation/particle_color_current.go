// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type particleColorFrame struct {
	capturedData                                      nap.CurrentParticleDataReference
	operand                                           particleDataOperand
	colorData                                         nap.CurrentKeyDataReference
	record                                            int32
	phase, operation                                  string
	active                                            uint16
	colorCursor, descriptionCursor, remaining         uint32
	mode, count, lastKey, nextKey                     uint32
	stride                                            uint8
	strideKnown                                       bool
	ratio, oldTime, nextTime, factor, inverse         float32
	numerator, denominator, factorWide, operatorWide  float64
	left, right, sum, callback, sample, operatorLocal [4]float32
}

type particleColorPrefixError struct {
	cause error
	frame *particleColorFrame
}

func (e *particleColorPrefixError) Error() string {
	return fmt.Sprintf("NiPSysColorModifier%d %s color%d: %v", e.frame.record, e.frame.phase, e.frame.colorCursor, e.cause)
}
func (e *particleColorPrefixError) Unwrap() error { return e.cause }

func (e *ParticleInstance) currentColorForUpdate(record int32) (*particleModifierPayload, error) {
	if e == nil {
		return nil, errors.New("color modifier has no active instance")
	}
	input, exists := e.modifierLinks.inputs[record]
	physical := e.modifierLinks.physical[record]
	payload := e.modifierLinks.payloads[record]
	if !exists || input.kind != "NiPSysColorModifier" || physical.IsNull() ||
		physical.Type() != input.kind || payload == nil || payload.instance != e ||
		payload.record != record || payload.nameFreed {
		return nil, errors.New("color modifier has no live runtime state")
	}
	return payload, nil
}

func (e *ParticleInstance) updateCurrentColor(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleColor(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleColor(record int32, operand particleDataOperand, _ float32) (returned error) {
	frame := &particleColorFrame{capturedData: operand.physical, operand: operand, record: record, phase: "color data"}
	defer func() {
		if returned != nil {
			returned = &particleColorPrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := operand.borrow()
	if err != nil {
		return err
	}
	colors := data.Colors
	frame.phase = "color descriptions"
	descriptions := data.Descriptions
	frame.phase = "color channels"
	if colors == nil {
		return nil
	}

	frame.phase = "color active count"
	frame.active = data.Active
	frame.phase = "color modifier"
	payload, err := operand.colorForUpdate(e, record)
	if err != nil {
		return err
	}
	frame.colorData = payload.colorData
	frame.phase = "color first key"
	frame.lastKey = 0
	frame.phase = "color track"
	if payload.trackIssue != nil {
		return payload.trackIssue
	}
	track, err := frame.colorData.Track()
	if err != nil {
		return err
	}
	if track == nil {
		return errors.New("ColorData mode reaches a NULL physical Data")
	}
	frame.mode = track.Mode
	frame.phase = "color key count"
	frame.count = uint32(len(track.Keys))
	frame.phase = "color stride"
	if payload.strideIssue != nil {
		return payload.strideIssue
	}
	frame.stride, frame.strideKnown, err = frame.colorData.Stride()
	if err != nil {
		return err
	}
	if !frame.strideKnown {
		return errors.New("ColorData stride byte is not represented at its reached +14 read")
	}
	frame.phase = "color keys"
	keys := track.Keys
	frame.phase = "color check active"
	if frame.active == 0 {
		return nil
	}
	frame.phase = "color start loop"
	frame.remaining = uint32(frame.active)

	for frame.remaining != 0 {
		frame.operation = ""
		frame.phase = "color age"
		if uint64(frame.descriptionCursor) >= uint64(len(descriptions)) {
			return errors.New("Age lacks reached Description storage")
		}
		age := descriptions[frame.descriptionCursor].Age
		if !finiteBirth(age) {
			return errors.New("Age exceeds the finite PC24 operand contract")
		}
		frame.phase = "color lifespan"
		lifespan := descriptions[frame.descriptionCursor].Lifespan
		if !finiteBirth(lifespan) {
			return errors.New("Lifespan exceeds the finite PC24 operand contract")
		}
		if lifespan == 0 {
			return errors.New("Color ratio reaches a zero Lifespan divisor")
		}
		ratioWide := pc24.Div(float64(age), float64(lifespan))
		frame.phase = "color ratio"
		frame.ratio = float32(ratioWide)

		frame.phase = "color lower bound"
		lower := *payload.colorBegin
		if !finiteBirth(lower) {
			return errors.New("Color lower bound exceeds the finite PC24 operand contract")
		}
		if !(frame.ratio > lower) {
			frame.phase = "color clamp low"
			frame.ratio = lower
		}
		frame.phase = "color upper bound"
		upper := *payload.colorEnd
		if !finiteBirth(upper) {
			return errors.New("Color upper bound exceeds the finite PC24 operand contract")
		}
		if !(frame.ratio < upper) {
			frame.phase = "color clamp high"
			frame.ratio = upper
		}
		frame.phase = "color reset key"
		frame.lastKey = 0
		frame.phase = "color sample"
		if err := frame.sampleCurrentColorKeys(keys); err != nil {
			return err
		}

		frame.phase = "color write red"
		if uint64(frame.colorCursor) >= uint64(len(colors)) {
			return errors.New("Color X lacks reached destination storage")
		}
		destination := &colors[frame.colorCursor]
		destination.X = frame.sample[0]
		frame.phase = "color write green"
		destination.Y = frame.sample[1]
		frame.phase = "color write blue"
		destination.Z = frame.sample[2]
		frame.phase = "color advance color"
		frame.colorCursor++
		frame.phase = "color advance description"
		frame.descriptionCursor++
		frame.phase = "color decrement count"
		frame.remaining--
		frame.phase = "color write alpha"
		destination.W = frame.sample[3]
	}
	return nil
}
