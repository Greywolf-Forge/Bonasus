package terrain

import (
	"bonasusx5/internal/pc24"
	"errors"
)

func (h *Relief) InputPoint(eye, direction [3]float32) ([3]float32, error) {
	if h.recipe == nil || direction[2] == 0 {
		return [3]float32{}, errors.New("ordinary ground ray requires a landscape and a nonparallel direction")
	}
	for axis := range eye {
		if !finite(eye[axis]) || !finite(direction[axis]) {
			return [3]float32{}, errors.New("nonfinite ordinary ground ray")
		}
	}
	wrap := [2]bool{h.recipe.wrapX, h.recipe.wrapY}

	span := h.contourSpan()
	intersect := func(z float32) ([3]float32, error) {
		t := pc24.Div(pc24.Sub(float64(z), float64(eye[2])), float64(direction[2]))
		var p [3]float32
		for i := range p {
			product := pc24.Mul(t, float64(direction[i]))
			if i != 0 {
				product = float64(float32(product))
			}
			p[i] = float32(pc24.Add(float64(eye[i]), product))
			if !finite(p[i]) {
				return p, errors.New("nonfinite ordinary ground contact")
			}
		}
		for axis, enabled := range wrap {
			if !enabled {
				continue
			}
			half := span[axis] * .5
			if p[axis] > half {
				p[axis] -= span[axis]
			} else if p[axis] < -half {
				p[axis] += span[axis]
			}
		}
		return p, nil
	}
	waterPoint, err := intersect(h.water)
	if err != nil {
		return waterPoint, err
	}
	sample, err := h.AtWorld(waterPoint)
	if err != nil {
		return [3]float32{}, err
	}
	height := sample.Z
	if h.water > height {
		height = h.water
	}
	return intersect(height)
}
