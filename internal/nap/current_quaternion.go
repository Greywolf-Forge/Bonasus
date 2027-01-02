// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

type currentQuaternionSource struct{ keys *KFTrack }

func prepareCurrentQuaternion(keys *KFTrack) (*currentQuaternionSource, error) {
	source := &currentQuaternionSource{keys: keys}
	if keys == nil {
		return source, nil
	}
	if len(keys.Keys) > 1 && keys.Mode != 1 && keys.Mode != 5 {
		return nil, unsupportedCurrent("CURRENT Quaternion requires key type %d operator", keys.Mode)
	}
	if err := validateCurrentQuaternionKeys(keys); err != nil {
		return nil, err
	}
	return source, nil
}

func validateCurrentQuaternionKeys(keys *KFTrack) error {
	for index, key := range keys.Keys {
		unreachable := keys.boundedRotation && index == len(keys.Keys)-1
		if !finite32(key.Time) || !unreachable && index > 0 && key.Time <= keys.Keys[index-1].Time {
			return errors.New("invalid CURRENT Quaternion key time")
		}
		for _, v := range key.Value {
			if !finite32(v) {
				return errors.New("nonfinite CURRENT Quaternion key value")
			}
		}
	}
	return nil
}

func loadCurrentQuaternionKeys(raw KFTrack) (KFTrack, error) {
	if raw.Mode == 2 {
		return loadCurrentQuaternionBezierKeys(raw)
	}
	if raw.Mode == 3 {
		return loadCurrentQuaternionTCBKeys(raw)
	}
	if raw.Mode != 1 && raw.Mode != 5 {
		return raw, unsupportedCurrent("CURRENT Quaternion Load requires key type %d operator", raw.Mode)
	}
	if _, err := prepareCurrentQuaternion(&raw); err != nil {
		return raw, err
	}
	loaded := raw
	loaded.Keys = append([]KFKey(nil), raw.Keys...)
	currentQuaternionPreprocessKeys(loaded.Keys)
	return loaded, nil
}

func currentQuaternionPreprocessKeys(keys []KFKey) {
	for index := 1; index < len(keys); index++ {
		previous, current := keys[index-1].Value, &keys[index].Value
		dot := pc24.Add(
			pc24.Add(
				pc24.Add(pc24.Mul(float64(current[1]), float64(previous[1])),
					pc24.Mul(float64(current[3]), float64(previous[3]))),
				pc24.Mul(float64(previous[0]), float64(current[0]))),
			pc24.Mul(float64(previous[2]), float64(current[2])))
		if dot < 0 {
			for component := range current {
				current[component] = -current[component]
			}
		}
	}
	for index := range keys {
		w := &keys[index].Value[0]
		if *w < -1 {
			*w = -1
		} else if *w > 1 {
			*w = 1
		}
	}
}

func (source *currentQuaternionSource) sampleKeys(at float32, cursor *int) ([4]float32, error) {
	keys := source.keys.Keys
	if len(keys) == 1 {
		return keys[0].Value, nil
	}
	if len(keys) < 2 || *cursor < 0 || *cursor >= len(keys) {
		return [4]float32{}, errors.New("invalid CURRENT Quaternion cursor")
	}
	if source.keys.boundedRotation && (!finite32(at) || at > keys[len(keys)-2].Time || *cursor >= len(keys)-2) {
		return [4]float32{}, errors.New("CURRENT Quaternion outside ordered sequence segments")
	}
	if v, ok := source.keys.tailValue(at); ok {
		return v, nil
	}
	if at < keys[*cursor].Time {
		*cursor = 0
	}
	for *cursor+1 < len(keys) && at > keys[*cursor+1].Time {
		(*cursor)++
	}
	if *cursor+1 >= len(keys) {
		return [4]float32{}, errors.New("CURRENT Quaternion cursor has no following key")
	}
	left, right := &keys[*cursor], &keys[*cursor+1]
	fraction := float32(pc24.Div(pc24.Sub(float64(at), float64(left.Time)), pc24.Sub(float64(right.Time), float64(left.Time))))
	switch source.keys.Mode {
	case 1:
		return currentQuaternionFastSlerp(left.Value, right.Value, fraction), nil
	case 2:
		return currentQuaternionSquad(left.Value, right.Value, left.Out, right.Out, fraction), nil
	case 3:
		return currentQuaternionTCBSquad(left, right, fraction), nil
	case 5:
		if fraction < 1 {
			return left.Value, nil
		}
		return right.Value, nil
	default:
		return [4]float32{}, unsupportedCurrent("CURRENT Quaternion requires key type %d operator", source.keys.Mode)
	}
}

func currentQuaternionFastSlerp(left, right [4]float32, fraction float32) [4]float32 {
	dot := float64(float32(pc24.Add(
		pc24.Add(
			pc24.Add(pc24.Mul(float64(left[2]), float64(right[2])),
				pc24.Mul(float64(left[1]), float64(right[1]))),
			pc24.Mul(float64(left[0]), float64(right[0]))),
		pc24.Mul(float64(right[3]), float64(left[3])))))
	v := float64(fraction)
	if fraction > .5 {
		v = pc24.Sub(1, v)
	}
	correction := pc24.Sub(1, pc24.Mul(dot, float64(math.Float32frombits(0x3f52a2d1))))
	polynomial := pc24.Add(pc24.Mul(pc24.Sub(pc24.Add(v, v), 3), v), 1)
	t := pc24.Mul(pc24.Add(pc24.Mul(pc24.Mul(pc24.Mul(correction, correction), float64(math.Float32frombits(0x3f15e2d1))), polynomial), 1), v)
	if fraction > .5 {
		t = pc24.Sub(1, t)
	}
	var value [4]float32
	for component := range value {
		value[component] = float32(pc24.Add(pc24.Mul(pc24.Sub(float64(right[component]), float64(left[component])), t), float64(left[component])))
	}
	return currentQuaternionNormalize(value)
}

func currentQuaternionNormalize(value [4]float32) [4]float32 {
	norm := float64(float32(pc24.Add(
		pc24.Add(
			pc24.Add(pc24.Mul(float64(value[0]), float64(value[0])),
				pc24.Mul(float64(value[1]), float64(value[1]))),
			pc24.Mul(float64(value[2]), float64(value[2]))),
		pc24.Mul(float64(value[3]), float64(value[3])))))
	c := float64(math.Float32frombits(0x3f758559))
	a, b := float64(math.Float32frombits(0x3f82be63)), float64(math.Float32frombits(0xbf0852f1))
	factor := pc24.Add(pc24.Mul(pc24.Sub(norm, c), b), a)
	refine := func() {
		factor = pc24.Mul(pc24.Add(pc24.Mul(pc24.Sub(pc24.Mul(pc24.Mul(factor, factor), norm), c), b), a), factor)
	}
	if norm <= float64(math.Float32frombits(0x3f6a4b55)) {
		refine()
		if norm <= float64(math.Float32frombits(0x3f26f151)) {
			refine()
		}
	}
	for component := range value {
		value[component] = float32(pc24.Mul(factor, float64(value[component])))
	}
	return value
}
