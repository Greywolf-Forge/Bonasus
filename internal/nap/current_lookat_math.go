// SPDX-License-Identifier: MIT
package nap

import (
	"errors"
	"math"

	"bonasusx5/internal/pc24"
)

func lookAt24(position, aim NIFVec3, parent *NIFTransformRaw, flags uint16) ([4]float32, error) {
	basis, _, err := lookAtBasis24(position, aim, parent, flags)
	if err != nil {
		return [4]float32{}, err
	}
	return lookAtFinish24(basis)
}

func lookAtFinish24(basis NIFMatrix3Raw) ([4]float32, error) {
	q := lookAtQuaternion24(basis)
	for _, v := range q {
		if !finite32(v) {
			return q, errors.New("CURRENT LookAt exceeds finite quaternion domain")
		}
	}
	return q, nil
}

func lookAtProduct24(left, right NIFMatrix3Raw) NIFMatrix3Raw {
	order := [9][3]int{{1, 0, 2}, {2, 0, 1}, {2, 0, 1}, {2, 1, 0}, {2, 1, 0}, {2, 1, 0}, {2, 0, 1}, {0, 2, 1}, {0, 2, 1}}
	var result NIFMatrix3Raw
	for row := range 3 {
		for col := range 3 {
			term := func(k int) float64 { return pc24.Mul(float64(left[row*3+k]), float64(right[k*3+col])) }
			o := order[row*3+col]
			result[row*3+col] = float32(pc24.Add(pc24.Add(term(o[0]), term(o[1])), term(o[2])))
		}
	}
	return result
}

func lookAtRoll24(basis NIFMatrix3Raw, roll float32) (NIFMatrix3Raw, error) {
	if !finite32(roll) || math.Abs(float64(roll)) >= 0x1p63 {
		return basis, errors.New("CURRENT LookAt roll exceeds the source FSINCOS range")
	}
	sin, cos := pc24.SinCos(float64(-roll))
	if !finite32(sin) || !finite32(cos) {
		return basis, unsupportedCurrent("CURRENT LookAt requires its native FSINCOS operator")
	}
	rotation := NIFMatrix3Raw{cos, sin, 0, -sin, cos, 0, 0, 0, 1}
	return lookAtProduct24(basis, rotation), nil
}

func lookAtBasis24(position, aim NIFVec3, parent *NIFTransformRaw, flags uint16) (NIFMatrix3Raw, bool, error) {
	return lookAtBasisVariant24(position, aim, parent, flags, true)
}
func lookAtLegacyBasis24(position, aim NIFVec3, parent *NIFTransformRaw, flags uint16) (NIFMatrix3Raw, bool, error) {
	return lookAtBasisVariant24(position, aim, parent, flags, false)
}
func lookAtBasisVariant24(position, aim NIFVec3, parent *NIFTransformRaw, flags uint16, negativePole bool) (NIFMatrix3Raw, bool, error) {
	type vec = [3]float32
	add, sub, mul, div := pc24.Add, pc24.Sub, pc24.Mul, pc24.Div
	store := func(v float64) float64 { return float64(float32(v)) }
	valid := func(v vec) bool { return finite32(v[0]) && finite32(v[1]) && finite32(v[2]) }
	p := vec{position.X, position.Y, position.Z}
	if !valid(p) || !valid(vec{aim.X, aim.Y, aim.Z}) {
		return NIFMatrix3Raw{}, false, errors.New("nonfinite CURRENT LookAt position")
	}
	axis := flags >> 1 & 3
	if axis > 2 {
		return NIFMatrix3Raw{}, false, unsupportedCurrent("CURRENT LookAt axis %d has no source basis", axis)
	}
	identity := NIFMatrix3Raw{1, 0, 0, 0, 1, 0, 0, 0, 1}
	r := identity
	if parent != nil {
		r = parent.Rotation
		if !finite32(parent.Scale) || !valid(vec{parent.Translation.X, parent.Translation.Y, parent.Translation.Z}) {
			return NIFMatrix3Raw{}, false, errors.New("nonfinite CURRENT LookAt parent")
		}
		for _, v := range r {
			if !finite32(v) {
				return NIFMatrix3Raw{}, false, errors.New("nonfinite CURRENT LookAt parent basis")
			}
		}

		v := vec{
			float32(add(add(mul(float64(r[2]), float64(p[2])), mul(float64(r[1]), float64(p[1]))), mul(float64(r[0]), float64(p[0])))),
			float32(add(add(mul(float64(r[5]), float64(p[2])), mul(float64(r[3]), float64(p[0]))), mul(float64(r[4]), float64(p[1])))),
			float32(add(add(mul(float64(r[8]), float64(p[2])), mul(float64(r[6]), float64(p[0]))), mul(float64(r[7]), float64(p[1])))),
		}
		p = vec{
			float32(add(mul(float64(parent.Scale), float64(v[0])), float64(parent.Translation.X))),
			float32(add(mul(float64(parent.Scale), float64(v[1])), float64(parent.Translation.Y))),
			float32(add(store(mul(float64(parent.Scale), float64(v[2]))), float64(parent.Translation.Z))),
		}
	}
	d := vec{float32(sub(float64(aim.X), float64(p[0]))), float32(sub(float64(aim.Y), float64(p[1]))), float32(sub(float64(aim.Z), float64(p[2])))}
	if !valid(d) {
		return NIFMatrix3Raw{}, false, errors.New("CURRENT LookAt exceeds finite position domain")
	}
	squared := func(v vec) float64 {
		return add(add(mul(float64(v[0]), float64(v[0])), mul(float64(v[1]), float64(v[1]))), mul(float64(v[2]), float64(v[2])))
	}
	normalize := func(v vec) vec {
		length := pc24.Sqrt(squared(v))
		if length <= float64(math.Float32frombits(0x358637bd)) {
			return vec{}
		}
		inv := div(1, length)
		return vec{float32(mul(float64(v[0]), inv)), float32(mul(float64(v[1]), inv)), float32(mul(float64(v[2]), inv))}
	}
	if squared(d) < float64(math.Float32frombits(0x3a83126f)) {

		return identity, true, nil
	}
	d = normalize(d)
	pole := d[2] > math.Float32frombits(0x3f7fbe77) && d[2] < math.Float32frombits(0x3f8020c5) ||
		negativePole && d[2] > math.Float32frombits(0xbf8020c5) && d[2] < math.Float32frombits(0xbf7fbe77)
	up, component := vec{0, 0, 1}, d[2]
	if pole {
		up, component = vec{0, 1, 0}, d[1]
	}
	y := normalize(vec{
		float32(sub(float64(up[0]), mul(float64(d[0]), float64(component)))),
		float32(sub(float64(up[1]), store(mul(float64(d[1]), float64(component))))),
		float32(sub(float64(up[2]), store(mul(float64(d[2]), float64(component))))),
	})
	if flags&1 == 0 {
		for i := range d {
			d[i] = -d[i]
		}
	}
	x := vec{
		float32(sub(mul(float64(y[1]), float64(d[2])), mul(float64(y[2]), float64(d[1])))),
		float32(sub(mul(float64(y[2]), float64(d[0])), mul(float64(y[0]), float64(d[2])))),
		float32(sub(mul(float64(y[0]), float64(d[1])), mul(float64(y[1]), float64(d[0])))),
	}
	var world NIFMatrix3Raw
	for row := range 3 {
		switch axis {
		case 0:
			world[row*3], world[row*3+1], world[row*3+2] = d[row], y[row], -x[row]
		case 1:
			world[row*3], world[row*3+1], world[row*3+2] = x[row], d[row], -y[row]
		case 2:
			world[row*3], world[row*3+1], world[row*3+2] = x[row], y[row], d[row]
		}
	}

	transpose := NIFMatrix3Raw{r[0], r[3], r[6], r[1], r[4], r[7], r[2], r[5], r[8]}
	return lookAtProduct24(transpose, world), false, nil
}

func lookAtQuaternion24(m NIFMatrix3Raw) [4]float32 {
	add, sub, mul, div := pc24.Add, pc24.Sub, pc24.Mul, pc24.Div
	trace := add(add(float64(m[0]), float64(m[8])), float64(m[4]))
	var q [4]float32
	if trace > 0 {
		root := pc24.Sqrt(add(trace, 1))
		factor := div(.5, root)
		q[0] = float32(mul(.5, root))
		q[1] = float32(mul(sub(float64(m[7]), float64(m[5])), factor))
		q[2] = float32(mul(sub(float64(m[2]), float64(m[6])), factor))
		q[3] = float32(mul(sub(float64(m[3]), float64(m[1])), factor))
		return q
	}
	i := 0
	if m[4] > m[0] {
		i = 1
	}
	if m[8] > m[i*3+i] {
		i = 2
	}
	j, k := (i+1)%3, (i+2)%3
	root := pc24.Sqrt(add(sub(sub(float64(m[3*i+i]), float64(m[3*j+j])), float64(m[3*k+k])), 1))
	factor := div(.5, root)
	q[i+1] = float32(mul(.5, root))
	q[0] = float32(mul(sub(float64(m[3*k+j]), float64(m[3*j+k])), factor))
	q[j+1] = float32(mul(add(float64(m[3*i+j]), float64(m[3*j+i])), factor))
	q[k+1] = float32(mul(add(float64(m[3*i+k]), float64(m[3*k+i])), factor))
	return q
}
