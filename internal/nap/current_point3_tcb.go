// SPDX-License-Identifier: MIT
package nap

import (
	"errors"

	"bonasusx5/internal/pc24"
)

type currentPoint3TCB struct{ incoming, outgoing [3]float32 }

func prepareCurrentPoint3TCB(keys []KFKey) ([]currentPoint3TCB, error) {
	if len(keys) < 2 {
		return nil, nil
	}
	out := make([]currentPoint3TCB, len(keys))
	for i := range keys {
		key := &keys[i]
		for _, v := range key.TCB {
			if !finite32(v) {
				return nil, errors.New("nonfinite CURRENT Point3 TCB parameter")
			}
		}
		before, after := keys[max(0, i-1)].Value, keys[min(len(keys)-1, i+1)].Value
		left, right := float32(1), float32(1)
		if i == 0 {
			before = reflectCurrentPoint3TCB(key.Value, after)
		} else if i == len(keys)-1 {
			after = reflectCurrentPoint3TCB(key.Value, before)
		} else {
			left = float32(pc24.Sub(float64(key.Time), float64(keys[i-1].Time)))
			right = float32(pc24.Sub(float64(keys[i+1].Time), float64(key.Time)))
		}
		out[i] = deriveCurrentPoint3TCB(key, before, after, left, right)
		for _, vector := range [2][3]float32{out[i].incoming, out[i].outgoing} {
			for _, v := range vector {
				if !finite32(v) {
					return nil, errors.New("nonfinite derived CURRENT Point3 TCB tangent")
				}
			}
		}
	}
	return out, nil
}

func reflectCurrentPoint3TCB(value, neighbor [4]float32) [4]float32 {
	return [4]float32{
		float32(pc24.Sub(pc24.Add(float64(value[0]), float64(value[0])), float64(neighbor[0]))),
		float32(pc24.Sub(pc24.Add(float64(value[1]), float64(value[1])), float64(neighbor[1]))),
		float32(pc24.Sub(float64(float32(pc24.Add(float64(value[2]), float64(value[2])))), float64(neighbor[2]))),
	}
}

func deriveCurrentPoint3TCB(key *KFKey, previous, next [4]float32, left, right float32) currentPoint3TCB {
	var before, after [3]float64
	for i := range before {
		before[i] = pc24.Sub(float64(key.Value[i]), float64(previous[i]))
		after[i] = pc24.Sub(float64(next[i]), float64(key.Value[i]))
	}
	before[2], after[2] = float64(float32(before[2])), float64(float32(after[2]))
	bp := float64(float32(pc24.Add(float64(key.TCB[2]), 1)))
	bm := pc24.Sub(1, float64(key.TCB[2]))
	half := pc24.Mul(pc24.Sub(1, float64(key.TCB[0])), .5)
	cp := float64(float32(pc24.Mul(pc24.Add(float64(key.TCB[1]), 1), half)))
	cm := pc24.Mul(pc24.Sub(1, float64(key.TCB[1])), half)
	incomingBefore, incomingAfter := pc24.Mul(bp, cm), pc24.Mul(cp, bm)
	var out currentPoint3TCB
	for i := range out.incoming {
		a := float32(pc24.Mul(before[i], incomingBefore))
		b := float32(pc24.Mul(after[i], incomingAfter))
		out.incoming[i] = float32(pc24.Add(float64(a), float64(b)))
	}
	outgoingAfter := float64(float32(pc24.Mul(cm, bm)))
	outgoingBefore := pc24.Mul(cp, bp)
	outgoingBeforeStored := float64(float32(outgoingBefore))
	for i := range out.outgoing {
		b := float32(pc24.Mul(outgoingAfter, after[i]))
		a := pc24.Mul(before[i], outgoingBeforeStored)
		if i == 0 {
			a = float64(float32(pc24.Mul(outgoingBefore, before[i])))
		}
		out.outgoing[i] = float32(pc24.Add(a, float64(b)))
	}
	ratio := pc24.Div(2, pc24.Add(float64(left), float64(right)))
	inRatio, outRatio := pc24.Mul(float64(left), ratio), pc24.Mul(ratio, float64(right))
	for i := range out.incoming {
		out.incoming[i] = float32(pc24.Mul(inRatio, float64(out.incoming[i])))
		out.outgoing[i] = float32(pc24.Mul(outRatio, float64(out.outgoing[i])))
	}
	return out
}
