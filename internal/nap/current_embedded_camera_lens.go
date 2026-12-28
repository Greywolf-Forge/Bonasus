// SPDX-License-Identifier: MIT
package nap

import (
	"math"

	"bonasusx5/internal/pc24"
)

func (c *CurrentEmbeddedCamera) SetFrustum(frustum [6]float32, orthographic bool) error {
	n, err := c.live()
	if err != nil {
		return err
	}
	return setCurrentCameraFrustum(n.camera, frustum, orthographic)
}

func setCurrentCameraFrustum(state *CurrentCameraState, frustum [6]float32, orthographic bool) error {
	state.Frustum[4] = frustum[4]
	quotient := float32(pc24.X87Div(float64(frustum[5]), float64(state.MaxFarNearRatio)))
	if frustum[4] < quotient {
		state.Frustum[4] = quotient
	}
	if state.Frustum[4] < state.MinNearPlaneDistance {
		state.Frustum[4] = state.MinNearPlaneDistance
	}
	state.Frustum[0] = frustum[0]
	state.Frustum[1] = frustum[1]
	state.Frustum[2] = frustum[2]
	state.Frustum[3] = frustum[3]
	state.Frustum[5] = frustum[5]
	state.Orthographic = orthographic
	return nil
}

func currentEmbeddedCameraNormalize(v [3]float32) [3]float32 {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	square := currentX87Add(currentX87Add(currentX87Mul(x, x), currentX87Mul(y, y)), currentX87Mul(z, z))
	length := pc24.Sqrt(square)
	if !(length > float64(math.Float32frombits(0x358637bd))) {
		return [3]float32{}
	}
	inverse := pc24.X87Div(1, length)
	return [3]float32{
		float32(currentX87Mul(inverse, x)),
		float32(currentX87Mul(inverse, y)),
		float32(currentX87Mul(inverse, z)),
	}
}

func currentEmbeddedCameraParentBasis(parent, desired [9]float32) [9]float32 {
	orders := [9][3]int{{1, 0, 2}, {2, 0, 1}, {2, 0, 1}, {2, 1, 0}, {2, 1, 0}, {2, 1, 0}, {2, 0, 1}, {0, 2, 1}, {0, 2, 1}}
	var result [9]float32
	for _, index := range [9]int{0, 3, 6, 1, 4, 7, 2, 5, 8} {
		row, column := index/3, index%3
		term := func(k int) float64 {
			return currentX87Mul(float64(parent[k*3+row]), float64(desired[k*3+column]))
		}
		order := orders[index]
		result[index] = float32(currentX87Add(currentX87Add(term(order[0]), term(order[1])), term(order[2])))
	}
	return result
}

func (c *CurrentEmbeddedCamera) LookAt(target, up [3]float32) (bool, error) {
	n, err := c.live()
	if err != nil {
		return false, err
	}
	q := [3]float32{
		float32(currentX87Sub(float64(n.world.Translation[0]), float64(target[0]))),
		float32(currentX87Sub(float64(n.world.Translation[1]), float64(target[1]))),
		0,
	}
	wideZ := currentX87Sub(float64(n.world.Translation[2]), float64(target[2]))
	q[2] = float32(wideZ)
	square := currentX87Add(
		currentX87Add(currentX87Mul(wideZ, float64(q[2])), currentX87Mul(float64(q[1]), float64(q[1]))),
		currentX87Mul(float64(q[0]), float64(q[0])),
	)
	if square < float64(math.Float32frombits(0x2edbe6ff)) {
		return false, nil
	}
	q = currentEmbeddedCameraNormalize(q)
	side := currentPathUnitCross(up, q)
	squaredStored := func(v [3]float32) float64 {
		x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
		return currentX87Add(currentX87Add(currentX87Mul(z, z), currentX87Mul(y, y)), currentX87Mul(x, x))
	}
	if squaredStored(side) < .5 {
		return false, nil
	}
	correctedUp := currentPathUnitCross(q, side)
	if squaredStored(correctedUp) < .5 {
		return false, nil
	}

	basis := [9]float32{
		-q[0], correctedUp[0], side[0],
		-q[1], correctedUp[1], side[1],
		-q[2], correctedUp[2], side[2],
	}
	if n.parent >= 0 {
		if !c.tree.valid(n.parent) {
			return false, unsupportedCurrent("embedded Camera LookAt reached unavailable parent World %d", n.parent)
		}
		basis = currentEmbeddedCameraParentBasis(c.tree.nodes[n.parent].world.Rotation, basis)
	}
	n.local.Rotation = basis

	if err := c.tree.Update(c.object, CurrentUpdate{Time: 0, VisitHidden: true, Controllers: false}); err != nil {
		return false, err
	}
	return true, nil
}
