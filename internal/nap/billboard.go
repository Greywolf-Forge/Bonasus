package nap

import (
	"errors"
	"math"
)

func CameraRotation(eye, target, up NIFVec3) (NIFMatrix3Raw, error) {
	normalize := func(a NIFVec3) (NIFVec3, error) {
		n := math.Sqrt(float64(a.X)*float64(a.X) + float64(a.Y)*float64(a.Y) + float64(a.Z)*float64(a.Z))
		if n == 0 || math.IsNaN(n) || math.IsInf(n, 0) {
			return NIFVec3{}, errors.New("degenerate NiCamera axes")
		}
		return NIFVec3{float32(float64(a.X) / n), float32(float64(a.Y) / n), float32(float64(a.Z) / n)}, nil
	}
	cross := func(a, b NIFVec3) NIFVec3 { return NIFVec3{a.Y*b.Z - a.Z*b.Y, a.Z*b.X - a.X*b.Z, a.X*b.Y - a.Y*b.X} }
	forward, e := normalize(NIFVec3{target.X - eye.X, target.Y - eye.Y, target.Z - eye.Z})
	if e != nil {
		return NIFMatrix3Raw{}, e
	}
	right, e := normalize(cross(forward, up))
	if e != nil {
		return NIFMatrix3Raw{}, e
	}
	up = cross(right, forward)
	return NIFMatrix3Raw{forward.X, up.X, right.X, forward.Y, up.Y, right.Y, forward.Z, up.Z, right.Z}, nil
}

func faceCamera(world affine, scale float64, camera NIFMatrix3Raw, upright bool) affine {
	if scale == 0 {
		return world
	}
	var basis [9]float32
	for i, v := range world.basis {
		basis[i] = float32(v / scale)
	}
	transposed := func(column int, sign float64) (out [3]float32) {
		for c := range 3 {
			out[c] = float32(sign * ((float64(basis[6+c])*float64(camera[6+column]) + float64(basis[3+c])*float64(camera[3+column])) + float64(basis[c])*float64(camera[column])))
		}
		return out
	}
	forward, up, right := transposed(0, -1), transposed(1, 1), transposed(2, 1)
	length := math.Sqrt(float64(up[1])*float64(up[1]) + float64(right[1])*float64(right[1]))
	adjustment := affine{uniform: 1}
	for r := range 3 {
		x, y := right[r], up[r]
		if upright {
			if length <= float64(math.Float32frombits(0x358637bd)) {
				x, y = -x, -y
			} else {
				a, b := float64(up[1])/length, -float64(right[1])/length
				x = float32(float64(up[r])*b + float64(right[r])*a)
				y = float32(float64(up[r])*a - float64(right[r])*b)
			}
		}
		adjustment.basis[3*r], adjustment.basis[3*r+1], adjustment.basis[3*r+2] = float64(x), float64(y), float64(forward[r])
	}
	return world.compose(adjustment)
}

func faceCameraCenter(world affine, eye NIFVec3, camera NIFMatrix3Raw) affine {
	return faceEye(world, eye, camera, true)
}

func faceEye(world affine, eye NIFVec3, camera NIFMatrix3Raw, upright bool) affine {
	direction := [3]float32{eye.X - float32(world.t[0]), eye.Y - float32(world.t[1]), eye.Z - float32(world.t[2])}
	lengthSquared := direction[2]*direction[2] + direction[1]*direction[1] + direction[0]*direction[0]
	if lengthSquared < math.Float32frombits(0x3a83126f) {
		return world
	}
	inv := 1 / float32(math.Sqrt(float64(lengthSquared)))
	for j := range direction {
		direction[j] *= inv
	}
	normal := [3]float32{-camera[0], -camera[3], -camera[6]}
	dot := direction[2]*normal[2] + direction[1]*normal[1] + direction[0]*normal[0]
	if dot < math.Float32frombits(0x3f7fffef) {

		axis := [3]float32{direction[1]*normal[2] - direction[2]*normal[1], direction[2]*normal[0] - direction[0]*normal[2], direction[0]*normal[1] - direction[1]*normal[0]}
		length := float32(math.Sqrt(float64(axis[0]*axis[0] + axis[2]*axis[2] + axis[1]*axis[1])))
		if length > math.Float32frombits(0x358637bd) {
			for j := range axis {
				axis[j] *= 1 / length
			}
		} else {
			axis = [3]float32{}
		}
		angle := float32(math.Acos(float64(max(float32(-1), min(float32(1), dot)))))
		sn, cs := math.Sincos(float64(angle))
		s, c := float32(sn), float32(cs)
		x, y, z := axis[0], axis[1], axis[2]
		k := 1 - c
		rotation := NIFMatrix3Raw{
			x*x*k + c, x*y*k + s*z, x*z*k - s*y,
			x*y*k - s*z, y*y*k + c, y*z*k + s*x,
			x*z*k + s*y, y*z*k - s*x, z*z*k + c,
		}
		for col := 1; col < 3; col++ {
			a, b, d := camera[col], camera[col+3], camera[col+6]
			for row := range 3 {
				camera[col+3*row] = rotation[row*3]*a + rotation[row*3+1]*b + rotation[row*3+2]*d
			}
		}
		camera[0], camera[3], camera[6] = -direction[0], -direction[1], -direction[2]
	}
	return faceCamera(world, world.uniform, camera, upright)
}
