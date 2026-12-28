// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

func (frame *particleColorFrame) currentColorKeyTime(keys []nap.KFKey, index uint32, phase string) (float32, error) {
	frame.phase = phase
	if uint64(index) >= uint64(len(keys)) {
		return 0, fmt.Errorf("Color key%d time lacks reached storage", index)
	}
	value := keys[index].Time
	if !finiteBirth(value) {
		return 0, errors.New("Color key time exceeds the finite PC24 operand contract")
	}
	return value, nil
}

func (frame *particleColorFrame) loadCurrentColorNext(keys []nap.KFKey, index uint32, phase string) error {
	value, err := frame.currentColorKeyTime(keys, index, phase)
	if err != nil {
		return err
	}
	frame.nextTime = value
	return nil
}

func (frame *particleColorFrame) sampleCurrentColorKeys(keys []nap.KFKey) error {
	frame.phase = "color keys count"
	if frame.count == 1 {
		frame.operation = "count1"
		frame.phase = "color keys single value"
		if len(keys) == 0 {
			return errors.New("Color single key lacks reached payload storage")
		}
		frame.phase = "color keys single r"
		frame.sample[0] = keys[0].Value[0]
		frame.phase = "color keys single g"
		frame.sample[1] = keys[0].Value[1]
		frame.phase = "color keys single b"
		frame.sample[2] = keys[0].Value[2]
		frame.phase = "color keys single a"
		frame.sample[3] = keys[0].Value[3]
		return nil
	}
	frame.phase = "color keys stride"
	if frame.stride != 20 {
		return errors.New("Color key addressing requires the represented stride20 domain")
	}
	last := frame.count - 1
	value, err := frame.currentColorKeyTime(keys, frame.lastKey, "color keys last time")
	if err != nil {
		return err
	}
	frame.phase = "color keys save time"
	frame.oldTime = value
	if frame.ratio < frame.oldTime {
		frame.phase = "color keys reset index"
		frame.lastKey = 0
		frame.phase = "color keys rewind"
		if len(keys) == 0 {
			return errors.New("Color first time reload lacks reached storage")
		}
		frame.phase = "color keys rewind time"
		frame.oldTime = keys[0].Time
	}
	frame.phase = "color keys next index"
	frame.nextKey = frame.lastKey + 1
	if int32(frame.count-frame.nextKey) >= 4 {
		for {
			if err := frame.loadCurrentColorNext(keys, frame.nextKey, "color keys scan first"); err != nil {
				return err
			}
			if !(frame.ratio > frame.nextTime) {
				return frame.interpolateCurrentColorKeys(keys)
			}
			frame.phase = "color keys advance first"
			frame.lastKey++
			frame.phase = "color keys save first time"
			frame.oldTime = frame.nextTime

			if err := frame.loadCurrentColorNext(keys, frame.nextKey+1, "color keys scan second"); err != nil {
				return err
			}
			if !(frame.ratio > frame.nextTime) {
				frame.phase = "color keys step one"
				frame.nextKey++
				return frame.interpolateCurrentColorKeys(keys)
			}
			frame.phase = "color keys save second time"
			frame.oldTime = frame.nextTime
			frame.phase = "color keys advance second"
			frame.lastKey++

			if err := frame.loadCurrentColorNext(keys, frame.nextKey+2, "color keys scan third"); err != nil {
				return err
			}
			if !(frame.ratio > frame.nextTime) {
				frame.phase = "color keys step two"
				frame.nextKey += 2
				return frame.interpolateCurrentColorKeys(keys)
			}
			frame.phase = "color keys save third time"
			frame.oldTime = frame.nextTime
			frame.phase = "color keys advance third"
			frame.lastKey++

			if err := frame.loadCurrentColorNext(keys, frame.nextKey+3, "color keys scan fourth"); err != nil {
				return err
			}
			if !(frame.ratio > frame.nextTime) {
				frame.phase = "color keys step three"
				frame.nextKey += 3
				return frame.interpolateCurrentColorKeys(keys)
			}
			frame.phase = "color keys save fourth time"
			frame.oldTime = frame.nextTime
			frame.phase = "color keys advance fourth"
			frame.lastKey++
			frame.phase = "color keys step four"
			frame.nextKey += 4
			if frame.nextKey > last-3 {
				break
			}
		}
	} else {
		frame.phase = "color keys repeat time"
		frame.nextTime = frame.oldTime
	}
	for frame.nextKey <= last {
		if err := frame.loadCurrentColorNext(keys, frame.nextKey, "color keys scan tail"); err != nil {
			return err
		}
		if !(frame.ratio > frame.nextTime) {
			break
		}
		frame.phase = "color keys advance tail"
		frame.lastKey++
		frame.phase = "color keys save tail time"
		frame.oldTime = frame.nextTime
		frame.phase = "color keys step tail"
		frame.nextKey++
	}
	return frame.interpolateCurrentColorKeys(keys)
}

func (frame *particleColorFrame) interpolateCurrentColorKeys(keys []nap.KFKey) error {
	frame.phase = "color keys offset"
	frame.numerator = pc24.Sub(float64(frame.ratio), float64(frame.oldTime))
	frame.phase = "color keys interval"
	frame.denominator = pc24.Sub(float64(frame.nextTime), float64(frame.oldTime))
	frame.phase = "color keys normalize"
	if frame.denominator == 0 {
		return errors.New("Color factor reaches a zero key-time divisor")
	}
	frame.factorWide = pc24.Div(frame.numerator, frame.denominator)
	frame.phase = "color keys clear r"
	frame.callback[0] = 0
	frame.phase = "color keys clear g"
	frame.callback[1] = 0
	frame.phase = "color keys clear b"
	frame.callback[2] = 0
	frame.phase = "color keys clear a"
	frame.callback[3] = 0
	frame.phase = "color keys factor"
	frame.factor = float32(frame.factorWide)
	frame.phase = "color keys select mode"
	switch frame.mode {
	case 1:
		if err := frame.linearCurrentColorKeys(keys); err != nil {
			return err
		}
	case 5:
		if err := frame.stepCurrentColorKeys(keys); err != nil {
			return err
		}
	default:
		return fmt.Errorf("Color mode%d lacks its qualified reached callback", frame.mode)
	}
	frame.phase = "color keys sample r"
	frame.sample[0] = frame.callback[0]
	frame.phase = "color keys sample g"
	frame.sample[1] = frame.callback[1]
	frame.phase = "color keys sample b"
	frame.sample[2] = frame.callback[2]
	frame.phase = "color keys sample a"
	frame.sample[3] = frame.callback[3]
	return nil
}

func (frame *particleColorFrame) stepCurrentColorKeys(keys []nap.KFKey) error {
	frame.operation = "step"
	frame.phase = "color keys select step"
	if frame.factor < 1 {
		frame.phase = "color keys previous key"
		if uint64(frame.lastKey) >= uint64(len(keys)) {
			return errors.New("Color left step key lacks reached payload storage")
		}
		frame.phase = "color keys previous r"
		frame.callback[0] = keys[frame.lastKey].Value[0]
		frame.phase = "color keys previous g"
		frame.callback[1] = keys[frame.lastKey].Value[1]
		frame.phase = "color keys previous b"
		frame.callback[2] = keys[frame.lastKey].Value[2]
		frame.phase = "color keys previous a"
		frame.callback[3] = keys[frame.lastKey].Value[3]
	} else {
		frame.phase = "color keys next key"
		if uint64(frame.nextKey) >= uint64(len(keys)) {
			return errors.New("Color right step key lacks reached payload storage")
		}
		frame.phase = "color keys next r"
		frame.callback[0] = keys[frame.nextKey].Value[0]
		frame.phase = "color keys next g"
		frame.callback[1] = keys[frame.nextKey].Value[1]
		frame.phase = "color keys next b"
		frame.callback[2] = keys[frame.nextKey].Value[2]
		frame.phase = "color keys next a"
		frame.callback[3] = keys[frame.nextKey].Value[3]
	}
	return nil
}

func (frame *particleColorFrame) linearCurrentColorKeys(keys []nap.KFKey) error {
	frame.phase = "color keys inverse"
	inverseWide := pc24.Sub(1, float64(frame.factor))
	frame.phase = "color keys round inverse"
	frame.inverse = float32(inverseWide)
	frame.operation = "left"
	frame.phase = "color keys weight previous"
	if err := frame.multiplyCurrentColorKey(keys, frame.lastKey, frame.inverse, &frame.left); err != nil {
		return err
	}
	frame.operation = "right"
	frame.phase = "color keys weight next"
	if err := frame.multiplyCurrentColorKey(keys, frame.nextKey, frame.factor, &frame.right); err != nil {
		return err
	}
	frame.operation = "sum"
	frame.phase = "color keys add products"
	if err := frame.addCurrentColorProducts(); err != nil {
		return err
	}
	frame.phase = "color keys blend r"
	frame.callback[0] = frame.sum[0]
	frame.phase = "color keys blend g"
	frame.callback[1] = frame.sum[1]
	frame.phase = "color keys blend b"
	frame.callback[2] = frame.sum[2]
	frame.phase = "color keys blend a"
	frame.callback[3] = frame.sum[3]
	return nil
}

func (frame *particleColorFrame) multiplyCurrentColorKey(keys []nap.KFKey, index uint32, scalar float32, output *[4]float32) error {
	frame.phase = "color keys weighted index"
	if uint64(index) >= uint64(len(keys)) {
		return errors.New("Color scalar key lacks reached payload storage")
	}
	rawR := keys[index].Value[0]
	rawG := keys[index].Value[1]
	frame.phase = "color keys load r"
	frame.operatorLocal[0] = rawR
	frame.phase = "color keys validate r"
	if !finiteBirth(frame.operatorLocal[0]) {
		return errors.New("Color R exceeds the finite PC24 operand contract")
	}
	frame.operatorWide = float64(frame.operatorLocal[0])
	frame.phase = "color keys multiply r"
	if invalidCurrentColorProduct(frame.operatorWide, scalar) {
		return errors.New("Color scalar R reaches zero times infinity")
	}
	frame.operatorWide = pc24.Mul(frame.operatorWide, float64(scalar))
	rawB := keys[index].Value[2]
	rawA := keys[index].Value[3]
	frame.phase = "color keys load g"
	frame.operatorLocal[1] = rawG
	frame.phase = "color keys round r"
	frame.operatorLocal[0] = float32(frame.operatorWide)
	frame.phase = "color keys load b"
	frame.operatorLocal[2] = rawB

	frame.phase = "color keys validate g"
	if !finiteBirth(frame.operatorLocal[1]) {
		return errors.New("Color G exceeds the finite PC24 operand contract")
	}
	frame.operatorWide = float64(frame.operatorLocal[1])
	frame.phase = "color keys multiply g"
	if invalidCurrentColorProduct(frame.operatorWide, scalar) {
		return errors.New("Color scalar G reaches zero times infinity")
	}
	frame.operatorWide = pc24.Mul(frame.operatorWide, float64(scalar))
	frame.phase = "color keys load a"
	frame.operatorLocal[3] = rawA
	resultR := frame.operatorLocal[0]
	frame.phase = "color keys round g"
	frame.operatorLocal[1] = float32(frame.operatorWide)
	frame.phase = "color keys store r"
	output[0] = resultR

	frame.phase = "color keys validate b"
	if !finiteBirth(frame.operatorLocal[2]) {
		return errors.New("Color B exceeds the finite PC24 operand contract")
	}
	frame.operatorWide = float64(frame.operatorLocal[2])
	resultG := frame.operatorLocal[1]
	frame.phase = "color keys multiply b"
	if invalidCurrentColorProduct(frame.operatorWide, scalar) {
		return errors.New("Color scalar B reaches zero times infinity")
	}
	frame.operatorWide = pc24.Mul(frame.operatorWide, float64(scalar))
	frame.phase = "color keys store g"
	output[1] = resultG
	frame.phase = "color keys round b"
	frame.operatorLocal[2] = float32(frame.operatorWide)
	resultB := frame.operatorLocal[2]
	frame.phase = "color keys validate a"
	if !finiteBirth(frame.operatorLocal[3]) {
		return errors.New("Color A exceeds the finite PC24 operand contract")
	}
	frame.operatorWide = float64(frame.operatorLocal[3])
	frame.phase = "color keys store b"
	output[2] = resultB
	frame.phase = "color keys multiply a"
	if invalidCurrentColorProduct(frame.operatorWide, scalar) {
		return errors.New("Color scalar A reaches zero times infinity")
	}
	frame.operatorWide = pc24.Mul(frame.operatorWide, float64(scalar))
	frame.phase = "color keys round a"
	frame.operatorLocal[3] = float32(frame.operatorWide)
	frame.phase = "color keys store a"
	output[3] = frame.operatorLocal[3]
	return nil
}

func (frame *particleColorFrame) addCurrentColorProducts() error {
	rawR := frame.right[0]
	rawG := frame.right[1]
	frame.phase = "color keys read r"
	frame.operatorLocal[0] = rawR
	frame.phase = "color keys add r"
	frame.operatorWide = float64(frame.operatorLocal[0])
	rawB := frame.right[2]
	rawA := frame.right[3]
	frame.phase = "color keys read b"
	frame.operatorLocal[2] = rawB
	frame.phase = "color keys check sum r"
	if invalidCurrentColorSum(frame.operatorWide, frame.left[0]) {
		return errors.New("Color sum R reaches opposite infinities")
	}
	frame.operatorWide = pc24.Add(frame.operatorWide, float64(frame.left[0]))
	frame.phase = "color keys read g"
	frame.operatorLocal[1] = rawG
	frame.phase = "color keys read a"
	frame.operatorLocal[3] = rawA
	frame.phase = "color keys round sum r"
	frame.operatorLocal[0] = float32(frame.operatorWide)
	resultR := frame.operatorLocal[0]

	frame.phase = "color keys add g"
	frame.operatorWide = float64(frame.operatorLocal[1])
	frame.phase = "color keys check sum g"
	if invalidCurrentColorSum(frame.operatorWide, frame.left[1]) {
		return errors.New("Color sum G reaches opposite infinities")
	}
	frame.operatorWide = pc24.Add(frame.operatorWide, float64(frame.left[1]))
	frame.phase = "color keys round sum g"
	frame.operatorLocal[1] = float32(frame.operatorWide)
	frame.phase = "color keys add b"
	frame.operatorWide = float64(frame.operatorLocal[2])
	frame.phase = "color keys check sum b"
	if invalidCurrentColorSum(frame.operatorWide, frame.left[2]) {
		return errors.New("Color sum B reaches opposite infinities")
	}
	frame.operatorWide = pc24.Add(frame.operatorWide, float64(frame.left[2]))
	frame.phase = "color keys round sum b"
	frame.operatorLocal[2] = float32(frame.operatorWide)
	frame.phase = "color keys add a"
	frame.operatorWide = float64(frame.operatorLocal[3])
	frame.phase = "color keys check sum a"
	if invalidCurrentColorSum(frame.operatorWide, frame.left[3]) {
		return errors.New("Color sum A reaches opposite infinities")
	}
	frame.operatorWide = pc24.Add(frame.operatorWide, float64(frame.left[3]))
	frame.phase = "color keys store sum r"
	frame.sum[0] = resultR
	resultG := frame.operatorLocal[1]
	frame.phase = "color keys round sum a"
	frame.operatorLocal[3] = float32(frame.operatorWide)
	frame.phase = "color keys store sum g"
	frame.sum[1] = resultG
	frame.phase = "color keys store sum b"
	frame.sum[2] = frame.operatorLocal[2]
	frame.phase = "color keys store sum a"
	frame.sum[3] = frame.operatorLocal[3]
	return nil
}

func invalidCurrentColorProduct(value float64, scalar float32) bool {
	return (value == 0 && math.IsInf(float64(scalar), 0)) ||
		(scalar == 0 && math.IsInf(value, 0))
}
func invalidCurrentColorSum(value float64, other float32) bool {
	return math.IsInf(value, 0) && math.IsInf(float64(other), 0) &&
		math.Signbit(value) != math.Signbit(float64(other))
}
