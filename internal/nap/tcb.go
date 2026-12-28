package nap

import "math"

type quaternion = [4]float32

func mulQuat(a, b quaternion) quaternion {
	w, x, y, z := a[0], a[1], a[2], a[3]
	v, p, q, r := b[0], b[1], b[2], b[3]
	return quaternion{w*v - x*p - y*q - z*r, w*p + x*v + y*r - z*q, w*q - x*r + y*v + z*p, w*r + x*q - y*p + z*v}
}
func conjugate(q quaternion) quaternion { return quaternion{q[0], -q[1], -q[2], -q[3]} }
func qLog(q quaternion) quaternion {
	angle := float32(math.Acos(float64(min(max(q[0], -1), 1))))
	sn := float32(math.Sin(float64(angle)))
	factor := float32(1)
	if math.Abs(float64(sn)) >= .001 {
		factor = angle / sn
	}
	return quaternion{0, q[1] * factor, q[2] * factor, q[3] * factor}
}
func qExp(q quaternion) quaternion {
	l := float32(math.Sqrt(float64(q[1]*q[1] + q[2]*q[2] + q[3]*q[3])))
	sn := float32(math.Sin(float64(l)))
	factor := float32(1)
	if math.Abs(float64(sn)) >= .001 {
		factor = sn / l
	}
	return quaternion{float32(math.Cos(float64(l))), q[1] * factor, q[2] * factor, q[3] * factor}
}
func qNormalized(q quaternion) quaternion {
	n := float32(1 / math.Sqrt(float64(q[0]*q[0]+q[1]*q[1]+q[2]*q[2]+q[3]*q[3])))
	for i := range q {
		q[i] *= n
	}
	return q
}

func quatControls(t KFTrack) {
	for i := range t.Keys {
		k := &t.Keys[i]
		prev := t.Keys[max(i-1, 0)]
		next := t.Keys[min(i+1, len(t.Keys)-1)]
		if t.Mode == 2 {
			a := qLog(mulQuat(conjugate(k.Value), prev.Value))
			b := qLog(mulQuat(conjugate(k.Value), next.Value))
			for j := range a {
				a[j] = -(a[j] + b[j]) * .25
			}
			k.Out = qNormalized(mulQuat(k.Value, qExp(a)))
			k.In = k.Out
			continue
		}
		total := next.Time - prev.Time
		if total == 0 {
			k.In, k.Out = k.Value, k.Value
			continue
		}
		a := qLog(mulQuat(conjugate(prev.Value), k.Value))
		b := qLog(mulQuat(conjugate(k.Value), next.Value))
		pr, nr := (k.Time-prev.Time)/total, (next.Time-k.Time)/total
		tension, cont, bias := k.TCB[0], k.TCB[1], k.TCB[2]
		one, mc, pc, mb, pb := 1-tension, 1-cont, 1+cont, 1-bias, 1+bias
		var ao, bi quaternion
		for j := range a {
			ao[j] = (a[j]*(pr*pc*pb*one) + b[j]*(pr*mc*mb*one) - b[j]) * .5
			bi[j] = (a[j]*(nr*pc*mb*one) + b[j]*(nr*mc*pb*one) - a[j]) * .5
		}
		k.Out = mulQuat(k.Value, qExp(ao))
		k.In = mulQuat(k.Value, qExp(bi))
	}
}
func tcbChannel(t KFTrack) KFTrack {
	if t.Mode != 3 {
		return t
	}
	t.Keys = append([]KFKey(nil), t.Keys...)
	for i := range t.Keys {
		k := &t.Keys[i]
		a := t.Keys[max(i-1, 0)]
		b := t.Keys[min(i+1, len(t.Keys)-1)]
		left, right := float32(1), float32(1)
		if i > 0 && i+1 < len(t.Keys) {
			left = k.Time - a.Time
			right = b.Time - k.Time
		}
		half := (1 - k.TCB[0]) * .5
		bp, bm := (1+k.TCB[2])*half, (1-k.TCB[2])*half
		cp, cm := 1+k.TCB[1], 1-k.TCB[1]
		span := 2 / (left + right)
		for j := range k.Value {
			v := k.Value[j]
			prev, next := a.Value[j], b.Value[j]
			if i == 0 {
				prev = 2*v - next
			}
			if i == len(t.Keys)-1 {
				next = 2*v - prev
			}
			d1, d2 := v-prev, next-v
			k.In[j] = (bm*cp*d1 + bp*cm*d2) * span * left
			k.Out[j] = (bp*cp*d1 + bm*cm*d2) * span * right
		}
	}
	return t
}
