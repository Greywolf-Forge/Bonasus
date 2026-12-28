// SPDX-License-Identifier: MIT
package presentation

import (
	"fmt"

	"bonasusx5/internal/nap"
)

type particleBoundFrame struct {
	record                         int32
	capturedData                   nap.CurrentParticleDataReference
	phase                          string
	active                         uint16
	index, cursor, step            uint32
	state                          *particleBoundCurrent
	node, child                    nap.CurrentAVReference
	minimum, maximum, center       [3]float32
	sampleRadius                   float64
	maxZCandidate, centerSumZ      float32
	extentX, extentY               float32
	extentZ, normSquared, distance float64
	local                          particleBoundLocal
	merge                          *particleBoundMergeFrame
}
type particleBoundPrefixError struct {
	cause error
	frame *particleBoundFrame
}

func (e *particleBoundPrefixError) Error() string { return e.cause.Error() }
func (e *particleBoundPrefixError) Unwrap() error { return e.cause }

func particleBoundPosition(values []nap.NIFVec3, index uint32, component int, phase string) (float64, error) {
	if uint64(index) >= uint64(len(values)) {
		return 0, fmt.Errorf("%s lacks reached Position[%d] storage", phase, index)
	}
	var value float32
	switch component {
	case 0:
		value = values[index].X
	case 1:
		value = values[index].Y
	default:
		value = values[index].Z
	}
	return particleBoundFinite(value, phase)
}
func particleBoundArray(values []float32, index uint32, phase string) (float64, error) {
	if uint64(index) >= uint64(len(values)) {
		return 0, fmt.Errorf("%s lacks reached scalar[%d] storage", phase, index)
	}
	return particleBoundFinite(values[index], phase)
}

func (e *ParticleInstance) updateCurrentBound(record int32, capturedData nap.CurrentParticleDataReference, at float32) error {
	return e.updateParticleBound(record, particleDataOperand{physical: capturedData}, at)
}

func (e *ParticleInstance) updateParticleBound(record int32, operand particleDataOperand, _ float32) (returned error) {
	frame := &particleBoundFrame{record: record, capturedData: operand.physical, phase: "bounds data"}
	defer func() {
		if returned != nil {
			returned = &particleBoundPrefixError{cause: returned, frame: frame}
		}
	}()
	data, err := operand.borrow()
	if err != nil {
		return err
	}
	frame.phase = "bounds count"
	frame.active = data.Active
	if frame.active == 0 {
		frame.phase = "bounds clear x"
		data.Bound.Center.X = 0
		frame.phase = "bounds clear y"
		data.Bound.Center.Y = 0
		frame.phase = "bounds clear radius"
		data.Bound.Radius = 0
		frame.phase = "bounds clear z"
		data.Bound.Center.Z = 0

		frame.phase = "bounds read state"
		state, err := operand.bound(e, record)
		if err != nil {
			return err
		}
		frame.state = state
		state.index = 0
		frame.phase = "bounds empty"
		return nil
	}
	frame.phase = "bounds select data"
	switch operand.kind() {
	case "NiMeshPSysData":
		frame.phase = "bounds update mesh"
		return e.updateCurrentBoundMesh(frame)
	case "NiPSysData":
	default:
		return fmt.Errorf("particle bound has no data type")
	}
	frame.phase = "bounds refresh state"
	state, err := operand.bound(e, record)
	if err != nil {
		return err
	}
	frame.state = state
	if state.skip == 0xffff {
		frame.phase = "bounds maximum"
		maximum, err := operand.maximum()
		if err != nil {
			return err
		}
		frame.phase = "bounds set stride"
		if err := state.setSkip(maximum/50 + 1); err != nil {
			return err
		}
	}
	frame.phase = "bounds read stride"
	step := int32(int16(state.skip))
	limit := int32(frame.active)/50 + 1
	if step >= limit {
		step = limit
	}
	if step <= 1 {
		step = 1
	}
	frame.step = uint32(step)

	frame.phase = "bounds positions"
	positions := data.Positions
	frame.phase = "bounds get x"
	x, err := particleBoundPosition(positions, 0, 0, frame.phase)
	if err != nil {
		return err
	}
	sizes := data.Sizes
	radii := data.Radii
	frame.phase = "bounds min x"
	frame.minimum[0] = float32(x)
	frame.phase = "bounds get y"
	y, err := particleBoundPosition(positions, 0, 1, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds select index"
	frame.index = uint32(state.index)
	frame.cursor = frame.index
	frame.phase = "bounds min y"
	frame.minimum[1] = float32(y)
	more := frame.cursor < uint32(frame.active)
	frame.phase = "bounds get z"
	z, err := particleBoundPosition(positions, 0, 2, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds min z"
	frame.minimum[2] = float32(z)
	frame.phase = "bounds max x"
	frame.maximum[0] = float32(x)
	frame.phase = "bounds max y"
	frame.maximum[1] = float32(y)
	frame.maximum[2] = float32(z)
	for more {
		frame.phase = "bounds size"
		size, err := particleBoundArray(sizes, frame.cursor, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "bounds radius"
		radius, err := particleBoundArray(radii, frame.cursor, frame.phase)
		if err != nil {
			return err
		}
		frame.sampleRadius, err = particleBoundMul(size, radius, frame.phase)
		if err != nil {
			return err
		}
		loadLower := [3]string{"bounds read lower x", "bounds read lower y", "bounds read lower z"}
		subtract := [3]string{"bounds subtract x", "bounds subtract y", "bounds subtract z"}
		minCompare := [3]string{"bounds compare lower x", "bounds compare lower y", "bounds compare lower z"}
		minStore := [3]string{"bounds store lower x", "bounds store lower y", "bounds store lower z"}
		addUpper := [3]string{"bounds add upper x", "bounds add upper y", "bounds add upper z"}
		for c := 0; c < 3; c++ {
			frame.phase = loadLower[c]
			position, err := particleBoundPosition(positions, frame.cursor, c, frame.phase)
			if err != nil {
				return err
			}
			frame.phase = subtract[c]
			lower, err := particleBoundSub(position, frame.sampleRadius, frame.phase)
			if err != nil {
				return err
			}
			frame.phase = minCompare[c]
			if !(float64(frame.minimum[c]) < lower) {
				frame.phase = minStore[c]
				frame.minimum[c] = float32(lower)
			}
			frame.phase = addUpper[c]
			position, err = particleBoundPosition(positions, frame.cursor, c, frame.phase)
			if err != nil {
				return err
			}
			upper, err := particleBoundAdd(frame.sampleRadius, position, frame.phase)
			if err != nil {
				return err
			}
			if c < 2 {
				compare := [2]string{"bounds compare upper x", "bounds compare upper y"}
				store := [2]string{"bounds store upper x", "bounds store upper y"}
				frame.phase = compare[c]
				if float64(frame.maximum[c]) <= upper {
					frame.phase = store[c]
					frame.maximum[c] = float32(upper)
				}
			} else {
				frame.phase = "bounds round upper z"
				frame.maxZCandidate = float32(upper)
				frame.phase = "bounds compare upper z"
				if frame.maximum[2] <= frame.maxZCandidate {
					frame.phase = "bounds store upper z"
					frame.maximum[2] = frame.maxZCandidate
				}
			}
		}
		frame.phase = "bounds advance"
		frame.cursor += frame.step
		more = frame.cursor < uint32(frame.active)
	}
	frame.phase = "bounds sum x"
	sumX, err := particleBoundAdd(float64(frame.maximum[0]), float64(frame.minimum[0]), frame.phase)
	if err != nil {
		return err
	}
	history := state.buffer
	bucketIndex := frame.index
	frame.phase = "bounds sum y"
	sumY, err := particleBoundAdd(float64(frame.maximum[1]), float64(frame.minimum[1]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds sum z"
	sumZ, err := particleBoundAdd(float64(frame.maximum[2]), float64(frame.minimum[2]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds round sum z"
	frame.centerSumZ = float32(sumZ)
	frame.phase = "bounds halve x"
	centerX, err := particleBoundMul(sumX, 0.5, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds round x"
	frame.center[0] = float32(centerX)
	frame.phase = "bounds get history"
	bucket, err := history.bucket(bucketIndex)
	if err != nil {
		return err
	}
	bucket.Center.X = frame.center[0]
	frame.phase = "bounds halve y"
	centerY, err := particleBoundMul(sumY, 0.5, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds round y"
	frame.center[1] = float32(centerY)
	zSum := float64(frame.centerSumZ)
	frame.phase = "bounds store history y"
	bucket.Center.Y = frame.center[1]
	frame.phase = "bounds halve z"
	centerZ, err := particleBoundMul(zSum, 0.5, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds round z"
	frame.center[2] = float32(centerZ)
	widthXBase := float64(frame.maximum[0])
	frame.phase = "bounds store history z"
	bucket.Center.Z = frame.center[2]
	frame.phase = "bounds width x"
	widthX, err := particleBoundSub(widthXBase, float64(frame.minimum[0]), frame.phase)
	if err != nil {
		return err
	}
	radiusIndex := uint32(state.index)
	radiusHistory := state.buffer
	frame.phase = "bounds round width x"
	frame.extentX = float32(widthX)
	frame.phase = "bounds width y"
	widthY, err := particleBoundSub(float64(frame.maximum[1]), float64(frame.minimum[1]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds round width y"
	frame.extentY = float32(widthY)
	frame.phase = "bounds width z"
	frame.extentZ, err = particleBoundSub(float64(frame.maximum[2]), float64(frame.minimum[2]), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds square z"
	z2, err := particleBoundMul(frame.extentZ, frame.extentZ, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds square y"
	y2, err := particleBoundMul(float64(frame.extentY), float64(frame.extentY), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds sum yz"
	frame.normSquared, err = particleBoundAdd(z2, y2, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds square x"
	x2, err := particleBoundMul(float64(frame.extentX), float64(frame.extentX), frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds sum xyz"
	frame.normSquared, err = particleBoundAdd(frame.normSquared, x2, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds diagonal"
	frame.distance, err = particleBoundSqrt(frame.normSquared, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds halve diagonal"
	radius, err := particleBoundMul(frame.distance, 0.5, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "bounds get radii"
	bucket, err = radiusHistory.bucket(radiusIndex)
	if err != nil {
		return err
	}
	bucket.Radius = float32(radius)
	if err := frame.clearHistory(false); err != nil {
		return err
	}

	seed := particleBoundOperand{buffer: state.buffer, index: uint32(state.index)}
	mergeHistory := frame.step > 1
	reads := [4]string{"bounds read history x", "bounds read history y", "bounds read history z", "bounds read history r"}
	stores := [4]string{"bounds copy history x", "bounds copy history y", "bounds copy history z", "bounds copy history r"}
	for c := 0; c < 4; c++ {
		frame.phase = reads[c]
		value, err := seed.read(c, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = stores[c]
		frame.local.raw(c, value)
	}
	if mergeHistory {
		for frame.cursor = 1; frame.cursor < frame.step; frame.cursor++ {
			operand := particleBoundOperand{buffer: state.buffer, index: frame.cursor}
			frame.phase = "bounds source radius"
			value, err := operand.fp(3, frame.phase)
			if err != nil {
				return err
			}
			if value != 0 {
				frame.phase = "bounds merge"
				frame.merge = &particleBoundMergeFrame{}
				if err := mergeCurrentParticleBound(&frame.local, operand, frame.merge); err != nil {
					return err
				}
			}
		}
	}
	xValue := frame.local.values[0]
	frame.phase = "bounds merged radius"
	radius, err = frame.local.fp(3, frame.phase)
	if err != nil {
		return err
	}
	yValue := frame.local.values[1]
	zeroRadius := radius == 0
	frame.phase = "bounds store x"
	data.Bound.Center.X = xValue
	frame.phase = "bounds store y"
	data.Bound.Center.Y = yValue
	frame.phase = "bounds store z"
	data.Bound.Center.Z = frame.local.values[2]
	frame.phase = "bounds store radius"
	data.Bound.Radius = frame.local.values[3]
	if zeroRadius {
		radii = data.Radii
		frame.phase = "bounds default radius"
		radius, err = particleBoundArray(radii, 0, frame.phase)
		if err != nil {
			return err
		}
		sizes = data.Sizes
		frame.phase = "bounds default size"
		size, err := particleBoundArray(sizes, 0, frame.phase)
		if err != nil {
			return err
		}
		radius, err = particleBoundMul(radius, size, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "bounds scale radius"
		data.Bound.Radius = float32(radius)
	}
	frame.phase = "bounds advance index"
	state.index++
	frame.phase = "bounds check stride"
	if uint32(state.index) >= frame.step {
		frame.phase = "bounds wrap"
		state.index = 0
	}
	frame.phase = "bounds finish"
	return nil
}

func (frame *particleBoundFrame) clearHistory(mesh bool) error {
	check, x, y, z, r, next := "bounds check history", "bounds history x", "bounds history y", "bounds history z", "bounds history radius", "bounds next bucket"
	if mesh {
		check, x, y, z, r, next = "bounds check mesh history", "bounds mesh x", "bounds mesh y", "bounds mesh z", "bounds mesh radius", "bounds next mesh bucket"
	}
	state := frame.state
	frame.phase = check
	limit := int32(int16(state.skip))
	frame.cursor = frame.step
	for int32(frame.cursor) < limit {
		history := state.buffer
		frame.phase = x
		bucket, err := history.bucket(frame.cursor)
		if err != nil {
			return err
		}
		bucket.Center.X = 0
		frame.phase = y
		bucket.Center.Y = 0
		frame.phase = z
		bucket.Center.Z = 0
		history = state.buffer
		frame.phase = r
		bucket, err = history.bucket(frame.cursor)
		if err != nil {
			return err
		}
		bucket.Radius = 0
		frame.phase = next
		limit = int32(int16(state.skip))
		frame.cursor++
	}
	return nil
}
