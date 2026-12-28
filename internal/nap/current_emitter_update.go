// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"fmt"

	"bonasusx5/internal/pc24"
)

type currentEmitterInput struct {
	present bool
	direct  emitterLeaf
	blend   *currentBlend
}

type currentEmitterInputs struct {
	rate, active currentEmitterInput
	owner        *InlinePlayback
	physical     *currentTimeController
	getFloat     func(*trackBinding) (*currentFloatState, error)
	getBool      func(*trackBinding) (*currentBoolState, error)
}

type emitterLeaf struct {
	input *currentScalarInterpolator
	track *trackBinding
}

func (v emitterLeaf) isBool() bool {
	return v.input != nil && v.input.boolean != nil || v.track != nil && v.track.boolSource != nil
}

func (v emitterLeaf) isFloat() bool {
	return v.input != nil && v.input.floating != nil || v.track != nil && v.track.scalar != nil
}

func (v emitterLeaf) identity(owner *InlinePlayback) currentKFInputIdentity {
	if v.input != nil {
		return currentKFInputIdentity{current: owner, record: int32(v.input.record)}
	}
	return v.track.sourceInput
}

func (in currentEmitterInput) selectInput() (emitterLeaf, float32, error) {
	if in.blend == nil {
		return in.direct, currentBlendUnset, nil
	}
	b := in.blend
	if err := b.normalize(); err != nil {
		return emitterLeaf{}, currentBlendUnset, err
	}
	index := currentBlendNoSlot
	if b.count == 1 {
		index = b.single
	} else {
		best := float32(0)
		for j := range b.slots {
			if b.slots[j].normalized > best {
				index = uint8(j)
				best = b.slots[j].normalized
			}
		}
	}
	if index == currentBlendNoSlot {
		return emitterLeaf{}, currentBlendUnset, nil
	}
	if int(index) >= len(b.slots) {
		return emitterLeaf{}, currentBlendUnset, errors.New("emitter winner lies outside physical blend slots")
	}
	at := b.slots[index].time
	if b.count == 1 && index == b.single {
		at = b.singleTime
	}
	return emitterLeaf{track: b.slots[index].track}, at, nil
}

func (b *EmissionPlayback) updateEmitter(op *emissionOp, s *emissionState, caller float32, cache *InlineTimeCache, targetPresent, emitterPresent bool, inputs currentEmitterInputs) error {
	if s.clock.last > caller {
		s.previous = currentBlendUnset
	}
	if !targetPresent || !emitterPresent {
		return nil
	}
	if op.clock.Flags&0x20 != 0 {
		s.clock.scaled = currentBlendUnset
	}
	_, changed, err := s.clock.checkTime(op.clock, caller, cache)
	if err != nil || !changed {
		return err
	}
	if !inputs.active.present || !inputs.rate.present {
		return nil
	}
	activeTrack, activeTime, err := inputs.active.selectInput()
	if err != nil {
		return err
	}
	rateTrack, rateTime, err := inputs.rate.selectInput()
	if err != nil {
		return err
	}

	if !activeTrack.isBool() || !rateTrack.isFloat() {
		return nil
	}
	if inputs.physical == nil && (inputs.getFloat == nil || inputs.getBool == nil) {
		return errors.New("emitter inputs lack their physical retained bank")
	}
	activeState, boolKeys, err := inputs.boolState(activeTrack)
	if err != nil {
		return err
	}
	rateState, err := inputs.floatState(rateTrack)
	if err != nil {
		return err
	}
	if activeState == nil || rateState == nil {
		return errors.New("emitter selected an absent physical input")
	}
	rateID := rateTrack.identity(inputs.owner)
	at := s.clock.scaled
	if activeTime != currentBlendUnset || rateTime != currentBlendUnset {
		at = rateTime
	}
	if op.clock.Flags&0x20 != 0 {
		if !s.selectedKnown {
			return unsupportedCurrent("managed emitter cached Float pointer requires its reached construction/history")
		}
		if s.selectedFloat != rateID {
			s.previous = at
			value, valid, err := activeState.sample(boolKeys, at)
			if err != nil {
				return err
			}
			if valid {
				s.active = 0
				if value {
					s.active = 1
				}
			}
			s.selectedFloat, s.selectedKnown = rateID, true
			return nil
		}
	}
	s.selectedFloat, s.selectedKnown = rateID, true
	boolCount := 0
	if boolKeys != nil {
		boolCount = len(boolKeys.Keys)
	}
	boolPosed := boolCount == 0 && activeState.value != 2
	if boolCount == 0 && !boolPosed {
		return nil
	}
	if boolPosed {
		value, _, err := activeState.sample(boolKeys, 0)
		if err != nil {
			return err
		}
		if !value {
			return nil
		}
		old := s.previous
		s.previous = at
		if rateState.source == nil || rateState.source.compactPose {
			return unsupportedCurrent("emitter Float key interface requires its physical ordinary Float source")
		}
		keys := rateState.source.keys
		if (keys == nil || len(keys.Keys) == 0) && rateState.value != currentBlendUnset {
			delta := float32(pc24.Sub(float64(at), float64(old)))
			if old > at {
				old, delta = 0, at
			}
			rate, valid, err := rateState.sample(0)
			if err != nil || !valid {
				return err
			}
			current := *op
			current.rate = rate
			return b.interval(&current, s, caller, float32(pc24.Add(float64(*b.systemTime), float64(delta))), at, old, 0, at)
		}
		if keys == nil || len(keys.Keys) == 0 {
			return unsupportedCurrent("emitter Float key range reaches absent first key")
		}
		start, end := keys.Keys[0].Time, keys.Keys[len(keys.Keys)-1].Time
		systemTime := *b.systemTime
		if old > at {
			delta := float32(pc24.Sub(float64(end), float64(old)))
			midpoint := float32(pc24.Add(pc24.Mul(float64(delta), .5), float64(old)))
			rate, _, err := rateState.sample(midpoint)
			if err != nil {
				return err
			}
			current := *op
			current.rate = rate
			until := float32(pc24.Add(float64(systemTime), float64(delta)))
			systemTime = until
			if err = b.interval(&current, s, caller, until, end, old, start, end); err != nil || b.first != nil {
				return err
			}
			old = start
		}
		delta := float32(pc24.Sub(float64(at), float64(old)))
		midpoint := float32(pc24.Add(pc24.Mul(float64(delta), .5), float64(old)))
		rate, _, err := rateState.sample(midpoint)
		if err != nil {
			return err
		}
		current := *op
		current.rate = rate
		until := float32(pc24.Add(float64(systemTime), float64(delta)))
		return b.interval(&current, s, caller, until, at, old, start, end)
	}
	return b.updateEmitterBoolKeys(op, s, caller, at, boolKeys, rateState)
}

func (b *EmissionPlayback) updateEmitterBoolKeys(op *emissionOp, s *emissionState, caller, at float32, track *KFTrack, rate *currentFloatState) error {
	keys := track.Keys
	cursor := 0
	active, err := sourceBoolKey(keys, at, &cursor)
	if err != nil {
		return err
	}
	old, on := s.previous, s.active
	s.previous, s.active = at, active
	if old == currentBlendUnset {
		return nil
	}
	for {
		wrap := old > at
		first := 0
		if on != 0 {
			first = len(keys)
			for first > 0 {
				key := keys[first-1]
				if key.Time <= old && key.Value[0] == 0 {
					break
				}
				first--
			}
		} else {
			for first < len(keys) {
				key := keys[first]
				if key.Time > old && (wrap || key.Time <= at) && key.Value[0] != 0 {
					break
				}
				first++
			}
			if first == len(keys) {
				if !wrap {
					return nil
				}
				first = 0
				for first < len(keys) && !(keys[first].Time < at && keys[first].Value[0] != 0) {
					first++
				}
				if first == len(keys) {
					return nil
				}
			}
		}
		if first >= len(keys) {
			return fmt.Errorf("emitter active interval begins outside BoolData")
		}
		stop := first
		for stop < len(keys) && keys[stop].Value[0] != 0 {
			stop++
		}
		if stop == len(keys) {
			stop--
		}
		start, end := keys[first].Time, keys[stop].Time
		until, begin, limit := at, old, end
		sampleAt := at
		if wrap {
			if end > old {
				until = keys[len(keys)-1].Time
			} else {
				begin = keys[0].Time
				limit = min(end, at)
			}
			sampleAt = float32(pc24.Add(pc24.Mul(pc24.Sub(float64(limit), float64(start)), .5), float64(start)))
		} else if end < at {
			until = end
			sampleAt = float32(pc24.Add(pc24.Mul(pc24.Sub(float64(end), float64(start)), .5), float64(start)))
		}
		value, _, err := rate.sample(sampleAt)
		if err != nil {
			return err
		}
		previous := float64(*b.systemTime)
		if wrap {
			previous = pc24.Add(previous, pc24.Sub(float64(op.clock.Stop), float64(op.clock.Start)))
		}
		systemTime := float32(pc24.Sub(pc24.Add(previous, float64(at)), float64(old)))
		current := *op
		current.rate = value
		if err = b.interval(&current, s, caller, systemTime, until, begin, start, limit); err != nil || b.first != nil {
			return err
		}
		if end >= at {
			return nil
		}
		nextCursor := cursor
		nextOn, err := sourceBoolKey(keys, until, &nextCursor)
		if err != nil {
			return err
		}
		if until == old && on == nextOn {
			return errors.New("emitter source active-key traversal made no progress")
		}
		old, on, cursor = until, nextOn, nextCursor
	}
}
