// SPDX-License-Identifier: MIT
package nap

import "bonasusx5/internal/pc24"

func (p *currentTransformInterpolator) pathSmoothedFrame(frame currentPathFrame, left, right uint32, u float32, count uint32) (currentPathFrame, error) {
	s := float64(p.path.smoothing)
	threshold := currentX87Sub(1, s)
	var neighbor uint32
	var currentU, neighborU, a, b float32
	if threshold <= float64(u) {
		neighbor = right
		if p.path.flags&2 == 0 && right == count-1 {
			neighbor = 0
		}
		if neighbor >= count-1 {
			return frame, nil
		}
		a = float32(pc24.X87Div(currentX87Add(currentX87Sub(1, float64(u)), s), currentX87Add(s, s)))
		b = float32(currentX87Sub(1, float64(a)))
		currentU, neighborU = float32(threshold), p.path.smoothing
	} else if float64(u) <= s {
		neighbor = left
		if p.path.flags&2 == 0 && left == 0 {
			neighbor = count - 1
		}
		if neighbor < 1 {
			return frame, nil
		}
		neighbor--
		b = float32(pc24.X87Div(currentX87Sub(s, float64(u)), currentX87Add(s, s)))
		a = float32(currentX87Sub(1, float64(b)))
		currentU, neighborU = p.path.smoothing, float32(threshold)
	} else {
		return frame, nil
	}
	current, err := p.pathFrameAt(left, currentU)
	if err != nil {
		return frame, err
	}
	adjacent, err := p.pathFrameAt(neighbor, neighborU)
	if err != nil {
		return frame, err
	}

	weightedNeighbor := currentPathScaleNormal(b, adjacent.normal)
	weightedCurrent := currentPathScaleNormal(a, current.normal)
	sz := currentX87Add(float64(weightedNeighbor[2]), float64(weightedCurrent[2]))
	sy := currentX87Add(float64(weightedNeighbor[1]), float64(weightedCurrent[1]))
	sx := currentX87Add(float64(weightedNeighbor[0]), float64(weightedCurrent[0]))
	sum := [3]float32{float32(sx), float32(sy), float32(sz)}
	normal, err := normalizeCurrentDirection(sum)
	if err != nil {
		return frame, err
	}
	frame.normal = normal

	frame.curvature = float32(currentX87Add(
		currentX87Mul(float64(adjacent.curvature), float64(b)),
		currentX87Mul(float64(a), float64(current.curvature))))

	tx, ty, tz := float64(frame.tangent[0]), float64(frame.tangent[1]), float64(frame.tangent[2])
	nx, ny, nz := float64(normal[0]), float64(normal[1]), float64(normal[2])
	z := currentX87Sub(currentX87Mul(tx, ny), currentX87Mul(ty, nx))
	y := currentX87Sub(currentX87Mul(tz, nx), currentX87Mul(nz, tx))
	x := currentX87Sub(currentX87Mul(ty, nz), currentX87Mul(tz, ny))
	frame.binormal = [3]float32{float32(x), float32(y), float32(z)}
	return frame, nil
}

func (p *currentTransformInterpolator) pathFrameAt(index uint32, u float32) (currentPathFrame, error) {
	key, coefficients, err := p.pathQuadraticKey(index, "smoothed frame derivative")
	if err != nil {
		return currentPathFrame{}, err
	}
	return currentPathCurveFrame(u, key, coefficients)
}

func currentPathScaleNormal(weight float32, normal [3]float32) [3]float32 {
	w := float64(weight)
	z := currentX87Mul(w, float64(normal[2]))
	y := currentX87Mul(w, float64(normal[1]))
	x := currentX87Mul(w, float64(normal[0]))
	return [3]float32{float32(x), float32(y), float32(z)}
}
