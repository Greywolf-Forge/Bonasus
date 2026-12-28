// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func currentPathQuadraticDerivative(t float32, key *KFKey, coefficients currentPoint3Cubic) [3]float32 {
	q, c := coefficients.quadratic, coefficients.cubic
	u := currentX87Mul(float64(t), 3)
	cx := currentX87Mul(u, float64(c[0]))
	cy := float64(float32(currentX87Mul(u, float64(c[1]))))
	cz := float64(float32(currentX87Mul(u, float64(c[2]))))
	bx := currentX87Add(float64(q[0]), float64(q[0]))
	by := float64(float32(currentX87Add(float64(q[1]), float64(q[1]))))
	bz := float64(float32(currentX87Add(float64(q[2]), float64(q[2]))))
	sx := currentX87Add(cx, bx)
	sy := currentX87Add(by, cy)
	sz := float64(float32(currentX87Add(bz, cz)))
	xt := float64(float32(currentX87Mul(sx, float64(t))))
	yt := currentX87Mul(sy, float64(t))
	zt := currentX87Mul(sz, float64(t))
	x := float32(currentX87Add(xt, float64(key.Out[0])))
	y := float32(currentX87Add(yt, float64(key.Out[1])))
	z := currentX87Add(zt, float64(key.Out[2]))
	return [3]float32{x, y, float32(z)}
}

func currentPathQuadraticLeft(d *currentKeyData, index uint32) (*KFKey, currentPoint3Cubic, error) {
	if d == nil || d.life.terminal || d.life.kind != "NiPosData" ||
		!d.loaded || !d.payloadPresent || uint64(index) >= uint64(len(d.track.Keys)) {
		return nil, currentPoint3Cubic{}, unsupportedCurrent("Path quadratic callback reached unavailable NiPosData key")
	}
	source := d.point3Source
	if source == nil || source.keys != &d.track || uint64(index) >= uint64(len(source.derived)) {
		return nil, currentPoint3Cubic{}, unsupportedCurrent("quadratic path keys are incomplete")
	}
	return &d.track.Keys[index], source.derived[index], nil
}

func (p *currentTransformInterpolator) pathSegment(i, j uint32, parameter float32) (float64, error) {
	if p == nil || p.path == nil || p.life.terminal {
		return 0, unsupportedCurrent("Path segment lacks its live physical receiver")
	}
	nodes := [...]uint32{0x3d4024c8, 0x3e6c4dc0, 0x3f000000, 0x3f44ec90, 0x3f73fdb3}
	weights := [...]uint32{0x3df29cf6, 0x3e750ed1, 0x3e91a2b4, 0x3e750ed1, 0x3df29cf6}
	var sum float32
	for k := range nodes {
		t := float32(currentX87Mul(float64(parameter), float64(math.Float32frombits(nodes[k]))))
		d := p.path.path.data
		var mode uint32
		if d != nil {
			if d.life.terminal || d.life.snapshot != p.life.snapshot {
				return 0, unsupportedCurrent("Path segment reached unavailable Data header")
			}
			mode = d.track.Mode
		}
		if mode != 2 {
			return 0, unsupportedCurrent("unsupported derivative mode %d", mode)
		}
		if !d.strideKnown || d.stride != 64 {
			return 0, unsupportedCurrent("Path segment reached unqualified physical quadratic key stride")
		}

		leftOffset := i * uint32(d.stride)
		_ = j * uint32(d.stride)
		key, coefficients, err := currentPathQuadraticLeft(d, leftOffset/64)
		if err != nil {
			return 0, err
		}
		vec := currentPathQuadraticDerivative(t, key, coefficients)
		x, y, z := float64(vec[0]), float64(vec[1]), float64(vec[2])
		norm := currentX87Add(currentX87Add(currentX87Mul(x, x), currentX87Mul(z, z)), currentX87Mul(y, y))
		weighted := currentX87Mul(pc24.Sqrt(norm), float64(math.Float32frombits(weights[k])))
		sum = float32(currentX87Add(weighted, float64(sum)))
	}
	return currentX87Mul(float64(sum), float64(parameter)), nil
}

func currentPathQuadraticSecondDerivative(t float32, coefficients currentPoint3Cubic) [3]float32 {
	q, c := coefficients.quadratic, coefficients.cubic
	u := currentX87Mul(float64(t), 6)
	cx := currentX87Mul(u, float64(c[0]))
	cy := float64(float32(currentX87Mul(u, float64(c[1]))))
	cz := float64(float32(currentX87Mul(u, float64(c[2]))))
	bx := currentX87Add(float64(q[0]), float64(q[0]))
	by := float64(float32(currentX87Add(float64(q[1]), float64(q[1]))))
	bz := float64(float32(currentX87Add(float64(q[2]), float64(q[2]))))
	return [3]float32{float32(currentX87Add(bx, cx)), float32(currentX87Add(by, cy)), float32(currentX87Add(bz, cz))}
}

func currentPathQuadraticMetricSample(t float32, key *KFKey, coefficients currentPoint3Cubic) float64 {
	d := currentPathQuadraticDerivative(t, key, coefficients)
	e := currentPathQuadraticSecondDerivative(t, coefficients)
	ex, ey, ez := float64(e[0]), float64(e[1]), float64(e[2])
	dx, dy, dz := float64(d[0]), float64(d[1]), float64(d[2])
	rx := currentX87Sub(currentX87Mul(ez, dy), currentX87Mul(dz, ey))
	ry := currentX87Sub(currentX87Mul(dz, ex), currentX87Mul(ez, dx))
	rz := currentX87Sub(currentX87Mul(ey, dx), currentX87Mul(dy, ex))
	norm := currentX87Add(currentX87Add(currentX87Mul(rz, rz), currentX87Mul(ry, ry)), currentX87Mul(rx, rx))
	numerator := pc24.Sqrt(norm)
	denominator := currentX87Add(currentX87Add(currentX87Mul(dz, dz), currentX87Mul(dy, dy)), currentX87Mul(dx, dx))
	return pc24.X87Div(numerator, denominator)
}

func currentPathLinkMetric(d *currentKeyData) (float64, error) {
	if d == nil || d.life.terminal || d.life.snapshot {
		return 0, unsupportedCurrent("Path Link metric reached unavailable Data header")
	}
	if d.track.Mode != 2 {
		return 0, unsupportedCurrent("unsupported path link mode %d", d.track.Mode)
	}
	if uint64(len(d.track.Keys)) > math.MaxUint32 {
		return 0, unsupportedCurrent("Path Link key count exceeds its physical DWORD")
	}
	count := uint32(len(d.track.Keys))
	if count == 1 {
		return 0, nil
	}
	var maximum float32
	for i := uint32(0); i < count-1; i++ {
		for sample := int32(0); sample <= 20; sample++ {
			t := float32(currentX87Mul(float64(sample), float64(math.Float32frombits(0x3d4ccccd))))
			key, coefficients, err := currentPathQuadraticLeft(d, i)
			if err != nil {
				return 0, err
			}
			value := currentPathQuadraticMetricSample(t, key, coefficients)
			if value > float64(maximum) {
				maximum = float32(value)
			}
		}
	}
	return float64(maximum), nil
}
