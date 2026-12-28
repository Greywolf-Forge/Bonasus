// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

type currentPathFrame struct {
	tangent, normal, binormal [3]float32
	curvature                 float32
}

func currentPathCurveFrame(u float32, key *KFKey, coefficients currentPoint3Cubic) (currentPathFrame, error) {
	d := currentPathQuadraticDerivative(u, key, coefficients)
	e := currentPathQuadraticSecondDerivative(u, coefficients)
	dx, dy, dz := float64(d[0]), float64(d[1]), float64(d[2])
	ex, ey, ez := float64(e[0]), float64(e[1]), float64(e[2])
	square := currentX87Add(currentX87Add(currentX87Mul(dz, dz), currentX87Mul(dy, dy)), currentX87Mul(dx, dx))
	inverse := pc24.X87Div(1, pc24.Sqrt(square))
	frame := currentPathFrame{tangent: [3]float32{
		float32(currentX87Mul(dx, inverse)), float32(currentX87Mul(dy, inverse)), float32(currentX87Mul(dz, inverse)),
	}}
	rx := currentX87Sub(currentX87Mul(ez, dy), currentX87Mul(ey, dz))
	ry := currentX87Sub(currentX87Mul(dz, ex), currentX87Mul(ez, dx))
	rz := currentX87Sub(currentX87Mul(ey, dx), currentX87Mul(dy, ex))
	crossSquare := currentX87Add(currentX87Add(currentX87Mul(rz, rz), currentX87Mul(ry, ry)), currentX87Mul(rx, rx))
	curvature := currentX87Mul(inverse, currentX87Mul(pc24.Sqrt(crossSquare), inverse))
	frame.curvature = float32(curvature)
	epsilon := float64(math.Float32frombits(0x358637bd))
	if math.Abs(curvature) > epsilon {
		dot := currentX87Add(currentX87Add(currentX87Mul(ez, dz), currentX87Mul(ey, dy)), currentX87Mul(ex, dx))
		ax := currentX87Mul(dx, dot)
		ay := float64(float32(currentX87Mul(dy, dot)))
		az := float64(float32(currentX87Mul(dz, dot)))
		bx := currentX87Mul(ex, square)
		by := float64(float32(currentX87Mul(ey, square)))
		bz := float64(float32(currentX87Mul(ez, square)))
		frame.normal = [3]float32{
			float32(currentX87Sub(bx, ax)), float32(currentX87Sub(by, ay)), float32(currentX87Sub(bz, az)),
		}
	} else {
		frame.curvature = 0
		t := frame.tangent
		if !(math.Abs(float64(t[0])) > epsilon) && !(math.Abs(float64(t[1])) > epsilon) {
			frame.normal = [3]float32{0, -t[2], t[1]}
		} else {
			frame.normal = [3]float32{t[1], -t[0], 0}
		}
	}
	normal, err := normalizeCurrentDirection(frame.normal)
	if err != nil {
		return frame, err
	}
	frame.normal = normal
	tx, ty, tz := float64(frame.tangent[0]), float64(frame.tangent[1]), float64(frame.tangent[2])
	nx, ny, nz := float64(normal[0]), float64(normal[1]), float64(normal[2])
	frame.binormal = [3]float32{
		float32(currentX87Sub(currentX87Mul(ty, nz), currentX87Mul(tz, ny))),
		float32(currentX87Sub(currentX87Mul(tz, nx), currentX87Mul(tx, nz))),
		float32(currentX87Sub(currentX87Mul(ny, tx), currentX87Mul(ty, nx))),
	}
	return frame, nil
}

func currentPathUnitCross(a, b [3]float32) [3]float32 {
	ax, ay, az := float64(a[0]), float64(a[1]), float64(a[2])
	bx, by, bz := float64(b[0]), float64(b[1]), float64(b[2])
	x := currentX87Sub(currentX87Mul(ay, bz), currentX87Mul(by, az))
	y := float64(float32(currentX87Sub(currentX87Mul(bx, az), currentX87Mul(ax, bz))))
	z := currentX87Sub(currentX87Mul(by, ax), currentX87Mul(ay, bx))
	square := currentX87Add(currentX87Add(currentX87Mul(y, y), currentX87Mul(z, z)), currentX87Mul(x, x))
	length := pc24.Sqrt(square)
	if !(length > float64(math.Float32frombits(0x358637bd))) {
		return [3]float32{}
	}
	inverse := pc24.X87Div(1, length)
	return [3]float32{
		float32(currentX87Mul(inverse, x)), float32(currentX87Mul(y, inverse)), float32(currentX87Mul(inverse, z)),
	}
}

func (p *currentTransformInterpolator) pathFollow(left, right uint32, u float32, matrix func() NIFMatrix3Raw, bank CurrentPathBankProcess) (NIFMatrix3Raw, error) {
	if matrix == nil {
		return NIFMatrix3Raw{}, unsupportedCurrent("path following requires a rotation basis")
	}

	m := matrix()
	d, err := p.pathUpdateData(&p.path.path, "NiPosData")
	if err != nil {
		return m, err
	}
	if d == nil || len(d.track.Keys) < 2 {
		return m, nil
	}
	key, coefficients, err := p.pathQuadraticKey(left, "path frame derivative")
	if err != nil {
		return m, err
	}
	frame, err := currentPathCurveFrame(u, key, coefficients)
	if err != nil {
		return m, err
	}
	t := frame.tangent
	if p.path.flags&4 != 0 {

		if p.path.smoothing != 0 {
			frame, err = p.pathSmoothedFrame(frame, left, right, u, uint32(len(d.track.Keys)))
			if err != nil {
				return m, err
			}
		}

		n, b := frame.normal, frame.binormal
		m = NIFMatrix3Raw{t[0], -n[0], -b[0], t[1], -n[1], -b[1], t[2], -n[2], -b[2]}
	} else {

		r := currentPathUnitCross([3]float32{0, 0, 1}, t)
		tx, ty, tz := float64(t[0]), float64(t[1]), float64(t[2])
		rx, ry, rz := float64(r[0]), float64(r[1]), float64(r[2])
		ux := currentX87Sub(currentX87Mul(rz, ty), currentX87Mul(ry, tz))
		uy := currentX87Sub(currentX87Mul(tz, rx), currentX87Mul(rz, tx))
		uz := float32(currentX87Sub(currentX87Mul(ry, tx), currentX87Mul(ty, rx)))
		m = NIFMatrix3Raw{t[0], r[0], float32(ux), t[1], r[1], float32(uy), t[2], r[2], uz}
	}

	if p.path.flags&0x40 != 0 {
		for row := 0; row < 3; row++ {
			m[row*3] = -m[row*3]
			m[row*3+1] = -m[row*3+1]
		}
	}

	switch p.path.followAxis {
	case 1:
		for row := 0; row < 3; row++ {
			tangent := m[row*3]
			m[row*3] = -m[row*3+1]
			m[row*3+1] = tangent
		}
	case 2:
		for row := 0; row < 3; row++ {
			tangent := m[row*3]
			m[row*3] = -m[row*3+2]
			m[row*3+2] = tangent
		}
	}
	if p.path.flags&8 != 0 {
		if bank == nil {
			return m, unsupportedCurrent("path banking requires active process state")
		}

		scale, err := bank.CurrentPathBankScale()
		if err != nil {
			return m, err
		}
		angle := currentPathBankAngle(p.path.bankDirection, p.path.maxBankAngle, frame.curvature, p.path.linkMetric, scale)
		rotation, err := currentPathBankRotation(t, angle)
		if err != nil {
			return m, err
		}
		m = lookAtProduct24(rotation, m)
	}
	return m, nil
}
