// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type currentFloatSource struct {
	record      int32
	value       float32
	keys        *KFTrack
	derived     []currentFloatTCB
	compactPose bool
	compact     *KFCompactChannel
}
type currentFloatTCB struct{ incoming, outgoing float32 }
type currentFloatState struct {
	compact *currentCompactInput
	source  *currentFloatSource
	value   float32
	key     int
	last    float32
}

func bindCurrentFloat(records []NIFRecordRange, id int32) (*currentFloatSource, error) {
	if id < 0 || int(id) >= len(records) {
		return nil, errors.New("invalid CURRENT Float record")
	}
	record := &records[id]
	input := record.FloatInterpolator
	if record.Type != "NiFloatInterpolator" || input == nil {
		return nil, unsupportedCurrent("CURRENT Float requires its %s input operator", record.Type)
	}
	if input.Data < -1 || int(input.Data) >= len(records) {
		return nil, errors.New("invalid CURRENT Float Data reference")
	}
	var keys *KFTrack
	if input.Data >= 0 {
		data := &records[input.Data]
		if data.Type != "NiFloatData" || data.FloatData == nil {
			return nil, errors.New("CURRENT Float lacks physical FloatData")
		}
		keys = data.FloatData
	}
	return prepareCurrentFloat(id, input.Scalar, keys)
}

func prepareCurrentFloat(record int32, value float32, keys *KFTrack) (*currentFloatSource, error) {
	source, err := admitCurrentFloat(record, value, keys)
	if err != nil {
		return nil, err
	}
	if keys != nil && keys.Mode == 3 {
		var known []uint8
		if err := fillCurrentFloatTCB(keys.Keys, &source.derived, &known); err != nil {

			return nil, errors.New("nonfinite derived CURRENT Float TCB tangent")
		}
	}
	return source, nil
}

func admitCurrentFloat(record int32, value float32, keys *KFTrack) (*currentFloatSource, error) {
	if !finite32(value) {
		return nil, errors.New("nonfinite CURRENT Float posed input")
	}
	source := &currentFloatSource{record: record, value: value, keys: keys}
	if keys == nil {
		return source, nil
	}
	for _, key := range keys.Keys {

		if !finite32(key.Time) || !finite32(key.Value[0]) {
			return nil, errors.New("nonfinite CURRENT Float key time/value")
		}
		if keys.Mode == 2 && (!finite32(key.In[0]) || !finite32(key.Out[0])) {
			return nil, errors.New("nonfinite CURRENT Float tangent")
		}
		if keys.Mode == 3 {
			for _, parameter := range key.TCB {
				if !finite32(parameter) {
					return nil, errors.New("nonfinite CURRENT Float TCB parameter")
				}
			}
		}
	}

	if len(keys.Keys) > 1 && keys.Mode != 1 && keys.Mode != 2 && keys.Mode != 3 && keys.Mode != 5 {
		return nil, unsupportedCurrent("CURRENT Float requires key type %d operator", keys.Mode)
	}

	return source, nil
}

func deriveCurrentFloatTCB(key *KFKey, previous, next, left, right float32) currentFloatTCB {
	d1 := pc24.Sub(float64(key.Value[0]), float64(previous))
	d2 := pc24.Sub(float64(next), float64(key.Value[0]))
	bp, bm := pc24.Add(float64(key.TCB[2]), 1), pc24.Sub(1, float64(key.TCB[2]))
	half := pc24.Mul(pc24.Sub(1, float64(key.TCB[0])), .5)
	cp := float64(float32(pc24.Mul(pc24.Add(float64(key.TCB[1]), 1), half)))
	cm := pc24.Mul(pc24.Sub(1, float64(key.TCB[1])), half)
	ratio := pc24.Div(2, pc24.Add(float64(left), float64(right)))
	incoming := pc24.Add(pc24.Mul(pc24.Mul(cp, bm), d2), pc24.Mul(pc24.Mul(cm, bp), d1))
	outgoing := pc24.Add(pc24.Mul(pc24.Mul(cm, bm), d2), pc24.Mul(pc24.Mul(cp, bp), d1))
	return currentFloatTCB{
		incoming: float32(pc24.Mul(pc24.Mul(incoming, ratio), float64(left))),
		outgoing: float32(pc24.Mul(pc24.Mul(outgoing, ratio), float64(right))),
	}
}

func sampleCurrentFloatCubic(left, right, outgoing, incoming, fraction float32) float32 {
	delta := pc24.Sub(float64(right), float64(left))
	cubic := pc24.Sub(pc24.Add(float64(outgoing), float64(incoming)), pc24.Add(delta, delta))
	quadratic := pc24.Sub(pc24.Mul(delta, 3), pc24.Add(pc24.Add(float64(outgoing), float64(outgoing)), float64(incoming)))
	t := float64(fraction)
	return float32(pc24.Add(pc24.Mul(pc24.Add(pc24.Mul(pc24.Add(pc24.Mul(cubic, t), quadratic), t), float64(outgoing)), t), float64(left)))
}

func (source *currentFloatSource) sampleKeys(at float32, cursor *int) (float32, error) {
	keys := source.keys.Keys
	if len(keys) == 1 {
		return keys[0].Value[0], nil
	}
	if len(keys) < 2 || *cursor < 0 || *cursor >= len(keys) {
		return 0, errors.New("invalid CURRENT Float cursor")
	}
	if v, ok := source.keys.tailValue(at); ok {
		return v[0], nil
	}
	if at < keys[*cursor].Time {
		*cursor = 0
	}
	for *cursor+1 < len(keys) && at > keys[*cursor+1].Time {
		(*cursor)++
	}
	if *cursor+1 >= len(keys) {
		return 0, errors.New("CURRENT Float cursor has no following key")
	}
	left, right := &keys[*cursor], &keys[*cursor+1]
	fraction := float32(pc24.Div(pc24.Sub(float64(at), float64(left.Time)), pc24.Sub(float64(right.Time), float64(left.Time))))
	switch source.keys.Mode {
	case 1:
		return float32(pc24.Add(pc24.Mul(pc24.Sub(1, float64(fraction)), float64(left.Value[0])), pc24.Mul(float64(fraction), float64(right.Value[0])))), nil
	case 2:
		return sampleCurrentFloatCubic(left.Value[0], right.Value[0], left.Out[0], right.In[0], fraction), nil
	case 3:
		return sampleCurrentFloatCubic(left.Value[0], right.Value[0], source.derived[*cursor].outgoing, source.derived[*cursor+1].incoming, fraction), nil
	case 5:
		if fraction < 1 {
			return left.Value[0], nil
		}
		return right.Value[0], nil
	default:
		return 0, unsupportedCurrent("CURRENT Float requires key type %d operator", source.keys.Mode)
	}
}

func (s *currentFloatState) sample(at float32) (float32, bool, error) {
	if s == nil || s.source == nil {
		return 0, false, errors.New("invalid physical CURRENT Float/time")
	}
	if s.source.compact != nil {
		return s.sampleCompact(at)
	}
	if !finite32(at) {
		return 0, false, errors.New("invalid physical CURRENT Float/time")
	}
	if at != s.last && s.source.keys != nil && len(s.source.keys.Keys) > 0 {
		value, err := s.source.sampleKeys(at, &s.key)
		if err != nil {
			return s.value, false, err
		}
		s.value = value
	}
	if !finite32(s.value) {
		return s.value, false, errors.New("nonfinite retained CURRENT Float sample")
	}
	if s.value == -math.MaxFloat32 {
		return s.value, false, nil
	}
	if at != s.last {
		s.last = at
	}
	return s.value, true, nil
}
