// SPDX-License-Identifier: MIT
package nap

import (
	"fmt"
	"math"

	"bonasusx5/internal/pc24"
)

func loadCurrentQuaternionTCBKeys(raw KFTrack) (KFTrack, error) {
	if err := validateCurrentQuaternionKeys(&raw); err != nil {
		return raw, err
	}
	loaded := raw
	loaded.Keys = append([]KFKey(nil), raw.Keys...)
	if len(loaded.Keys) < 2 {
		return loaded, nil
	}
	currentQuaternionPreprocessKeys(loaded.Keys)
	for index := range loaded.Keys {
		previous, next := index-1, index+1
		if previous < 0 {
			previous = index
		}
		if next == len(loaded.Keys) {
			next = index
		}
		if err := currentQuaternionTCBControls(&loaded.Keys[index], &loaded.Keys[previous], &loaded.Keys[next]); err != nil {
			return loaded, fmt.Errorf("CURRENT Quaternion TCB Fill key %d: %w", index, err)
		}
	}
	return loaded, nil
}

func currentQuaternionTCBControls(key, previous, next *KFKey) error {
	for _, value := range key.TCB {
		if !finite32(value) {
			return unsupportedCurrent("CURRENT Quaternion TCB requires finite T/B/C")
		}
	}
	la, err := currentQuaternionTCBLog(currentQuaternionTCBMul(currentQuaternionTCBConjugate(previous.Value), key.Value))
	if err != nil {
		return err
	}
	lb, err := currentQuaternionTCBLog(currentQuaternionTCBMul(currentQuaternionTCBConjugate(key.Value), next.Value))
	if err != nil {
		return err
	}
	inv := float32(pc24.Div(1, pc24.Sub(float64(next.Time), float64(previous.Time))))
	u := float32(pc24.Sub(1, float64(key.TCB[0])))
	bm := float32(pc24.Sub(1, float64(key.TCB[2])))
	bp := float32(pc24.Add(float64(key.TCB[2]), 1))
	cm := float32(pc24.Sub(1, float64(key.TCB[1])))
	cp := float32(pc24.Add(float64(key.TCB[1]), 1))
	l := float32(pc24.Mul(pc24.Sub(float64(key.Time), float64(previous.Time)), float64(inv)))
	k1 := float32(pc24.Mul(pc24.Mul(pc24.Mul(float64(l), float64(cp)), float64(bp)), float64(u)))
	k2 := float32(pc24.Mul(pc24.Mul(pc24.Mul(float64(l), float64(cm)), float64(bm)), float64(u)))
	outLog := currentQuaternionTCBScale(currentQuaternionTCBSub(
		currentQuaternionTCBAdd(currentQuaternionTCBScale(la, k1), currentQuaternionTCBScale(lb, k2)), lb), .5)
	out, err := currentQuaternionTCBExp(outLog)
	if err != nil {
		return err
	}

	key.Out = currentQuaternionTCBMul(key.Value, out)
	r := float32(pc24.Mul(pc24.Sub(float64(next.Time), float64(key.Time)), float64(inv)))
	k3 := float32(pc24.Mul(pc24.Mul(pc24.Mul(float64(r), float64(cp)), float64(bm)), float64(u)))
	k4 := float32(pc24.Mul(pc24.Mul(pc24.Mul(float64(r), float64(cm)), float64(bp)), float64(u)))
	inLog := currentQuaternionTCBScale(currentQuaternionTCBSub(la,
		currentQuaternionTCBAdd(currentQuaternionTCBScale(la, k3), currentQuaternionTCBScale(lb, k4))), .5)
	in, err := currentQuaternionTCBExp(inLog)
	if err != nil {
		return err
	}
	key.In = currentQuaternionTCBMul(key.Value, in)
	return nil
}

func currentQuaternionTCBConjugate(q [4]float32) [4]float32 {
	return [4]float32{q[0], -q[1], -q[2], -q[3]}
}

func currentQuaternionTCBMul(a, b [4]float32) [4]float32 {
	mul := func(i, j int) float64 { return pc24.Mul(float64(a[i]), float64(b[j])) }
	z := pc24.Sub(pc24.Add(pc24.Add(mul(0, 3), mul(1, 2)), mul(3, 0)), mul(2, 1))
	y := pc24.Sub(pc24.Add(pc24.Add(mul(3, 1), mul(0, 2)), mul(2, 0)), mul(1, 3))
	x := pc24.Sub(pc24.Add(pc24.Add(mul(1, 0), mul(2, 3)), mul(0, 1)), mul(3, 2))
	w := pc24.Sub(pc24.Sub(pc24.Sub(mul(0, 0), mul(1, 1)), mul(2, 2)), mul(3, 3))
	return [4]float32{float32(w), float32(x), float32(y), float32(z)}
}

func currentQuaternionTCBScale(q [4]float32, scale float32) [4]float32 {
	for i := 3; i >= 0; i-- {
		q[i] = float32(pc24.Mul(float64(scale), float64(q[i])))
	}
	return q
}

func currentQuaternionTCBAdd(a, b [4]float32) [4]float32 {
	for i := 3; i >= 0; i-- {
		a[i] = float32(pc24.Add(float64(b[i]), float64(a[i])))
	}
	return a
}

func currentQuaternionTCBSub(a, b [4]float32) [4]float32 {
	for i := 3; i >= 0; i-- {
		a[i] = float32(pc24.Sub(float64(a[i]), float64(b[i])))
	}
	return a
}

func currentQuaternionTCBLogScale(w float32) (float64, error) {
	if !finite32(w) {
		return 0, unsupportedCurrent("CURRENT Quaternion TCB Log requires finite W")
	}
	if w > -1 && w < 1 {
		scale := pc24.QuaternionTCBLogScale(float64(w))
		if math.IsNaN(scale) || math.IsInf(scale, 0) {
			return 0, unsupportedCurrent("CURRENT Quaternion TCB requires finite x87 acos/log scale")
		}
		return scale, nil
	}

	return 1, nil
}

func currentQuaternionTCBLog(q [4]float32) ([4]float32, error) {
	scale, err := currentQuaternionTCBLogScale(q[0])
	if err != nil {
		return [4]float32{}, err
	}
	var out [4]float32
	for i := 3; i > 0; i-- {
		out[i] = float32(pc24.Mul(scale, float64(q[i])))
	}
	return out, nil
}

func currentQuaternionTCBExp(q [4]float32) ([4]float32, error) {
	x, y, z := float64(q[1]), float64(q[2]), float64(q[3])
	angle := float32(pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(x, x), pc24.Mul(y, y)), pc24.Mul(z, z))))
	if !finite32(angle) || float64(angle) >= 0x1p63 {
		return [4]float32{}, unsupportedCurrent("CURRENT Quaternion TCB Exp requires finite FSINCOS range")
	}
	sine, cosine := pc24.SinCos(float64(angle))
	if !finite32(sine) || !finite32(cosine) {
		return [4]float32{}, unsupportedCurrent("CURRENT Quaternion TCB Exp requires x87 FSINCOS")
	}
	scale := float64(1)
	if math.Abs(float64(sine)) >= float64(math.Float32frombits(0x3a83126f)) {
		scale = pc24.Div(float64(sine), float64(angle))
	}
	out := [4]float32{cosine}
	for i := 3; i > 0; i-- {
		out[i] = float32(pc24.Mul(scale, float64(q[i])))
	}
	return out, nil
}

func currentQuaternionTCBSquad(left, right *KFKey, fraction float32) [4]float32 {
	return currentQuaternionSquad(left.Value, right.Value, left.Out, right.In, fraction)
}

func currentQuaternionSquad(left, right, leftControl, rightControl [4]float32, fraction float32) [4]float32 {
	controls := currentQuaternionFastSlerp(leftControl, rightControl, fraction)
	endpoints := currentQuaternionFastSlerp(left, right, fraction)
	v := pc24.Mul(pc24.Sub(1, float64(fraction)), float64(fraction))
	mix := float32(pc24.Add(v, v))
	return currentQuaternionFastSlerp(endpoints, controls, mix)
}
