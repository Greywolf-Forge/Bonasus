// SPDX-License-Identifier: MIT
package presentation

func (e *ParticleInstance) updateCurrentBoundMesh(frame *particleBoundFrame) error {
	frame.phase = "mesh bounds data"
	data, err := borrowCurrentParticleData(frame.capturedData)
	if err != nil {
		return err
	}
	frame.phase = "mesh bounds count"
	frame.active = data.Active
	frame.phase = "mesh bounds node"
	frame.node, err = meshMutationNode(frame.capturedData, frame.phase)
	if err != nil {
		return err
	}
	frame.phase = "mesh bounds state"
	state, err := e.currentBound(frame.record)
	if err != nil {
		return err
	}
	frame.state = state

	if state.skip == 0xffff {
		frame.phase = "mesh bounds maximum"
		maximum, err := frame.capturedData.Maximum()
		if err != nil {
			return err
		}
		frame.phase = "mesh bounds set stride"
		if err := state.setSkip(maximum/20 + 1); err != nil {
			return err
		}
	}
	frame.phase = "mesh bounds stride"
	step := int32(int16(state.skip))
	limit := int32(frame.active)/20 + 1
	if step >= limit {
		step = limit
	}
	if step <= 1 {
		step = 1
	}
	frame.step = uint32(step)

	frame.phase = "mesh bounds first child"
	frame.child, err = frame.node.BorrowMeshUpdateChild(0)
	if err != nil {
		return err
	}
	frame.phase = "mesh bounds index"
	frame.index = uint32(state.index)
	frame.cursor = frame.index
	more := frame.cursor < uint32(frame.active)
	seed := particleBoundOperand{av: frame.child, world: true}
	reads := [4]string{"mesh bounds read x", "mesh bounds read y", "mesh bounds read z", "mesh bounds read radius"}
	stores := [4]string{"mesh bounds copy x", "mesh bounds copy y", "mesh bounds copy z", "mesh bounds copy radius"}
	for c := 0; c < 4; c++ {
		frame.phase = reads[c]
		value, err := seed.read(c, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = stores[c]
		frame.local.raw(c, value)
	}

	for more {
		frame.phase = "mesh bounds next child"
		frame.child, err = frame.node.BorrowMeshUpdateChild(uint16(frame.cursor))
		if err != nil {
			return err
		}
		operand := particleBoundOperand{av: frame.child, world: true}
		frame.phase = "mesh bounds merge child"
		frame.merge = &particleBoundMergeFrame{}
		if err := mergeCurrentParticleBound(&frame.local, operand, frame.merge); err != nil {
			return err
		}
		frame.phase = "mesh bounds advance"
		frame.cursor += frame.step
		more = frame.cursor < uint32(frame.active)
	}
	frame.phase = "mesh bounds history index"
	bucketIndex := uint32(state.index)
	history := state.buffer
	frame.phase = "mesh bounds history x"
	bucket, err := history.bucket(bucketIndex)
	if err != nil {
		return err
	}
	bucket.Center.X = frame.local.values[0]
	frame.phase = "mesh bounds history y"
	bucket.Center.Y = frame.local.values[1]
	frame.phase = "mesh bounds history z"
	bucket.Center.Z = frame.local.values[2]
	frame.phase = "mesh bounds radius"
	radius, err := frame.local.fp(3, frame.phase)
	if err != nil {
		return err
	}
	radiusIndex := uint32(state.index)
	radiusHistory := state.buffer
	frame.cursor = frame.step
	frame.phase = "mesh bounds get radii"
	bucket, err = radiusHistory.bucket(radiusIndex)
	if err != nil {
		return err
	}
	bucket.Radius = float32(radius)
	if err := frame.clearHistory(true); err != nil {
		return err
	}

	if frame.step > 1 {
		for frame.cursor = 1; frame.cursor < frame.step; frame.cursor++ {
			operand := particleBoundOperand{buffer: state.buffer, index: frame.cursor}
			frame.phase = "mesh bounds source radius"
			value, err := operand.fp(3, frame.phase)
			if err != nil {
				return err
			}
			if value != 0 {
				frame.phase = "mesh bounds merge history"
				frame.merge = &particleBoundMergeFrame{}
				if err := mergeCurrentParticleBound(&frame.local, operand, frame.merge); err != nil {
					return err
				}
			}
		}
	}

	frame.phase = "mesh bounds merged radius"
	radius, err = frame.local.fp(3, frame.phase)
	if err != nil {
		return err
	}
	if radius == 0 {
		sizes := data.Sizes
		frame.phase = "mesh bounds default size"
		size, err := particleBoundArray(sizes, 0, frame.phase)
		if err != nil {
			return err
		}
		radii := data.Radii
		frame.phase = "mesh bounds default radius"
		radius, err = particleBoundArray(radii, 0, frame.phase)
		if err != nil {
			return err
		}
		radius, err = particleBoundMul(size, radius, frame.phase)
		if err != nil {
			return err
		}
		frame.phase = "mesh bounds scale radius"
		frame.local.derived(3, float32(radius))
	}
	stores = [4]string{"mesh bounds store x", "mesh bounds store y", "mesh bounds store z", "mesh bounds store radius"}
	for c := 0; c < 4; c++ {
		frame.phase = stores[c]
		if err := frame.node.StoreWorldBoundComponent(c, frame.local.values[c]); err != nil {
			return err
		}
	}
	frame.phase = "mesh bounds advance index"
	state.index++
	frame.phase = "mesh bounds check stride"
	if uint32(state.index) >= frame.step {
		frame.phase = "mesh bounds wrap"
		state.index = 0
	}
	frame.phase = "mesh bounds finish"
	return nil
}
