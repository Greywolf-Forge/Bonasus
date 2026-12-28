// SPDX-License-Identifier: MIT
package terrain

import "errors"

func (h *Relief) NormalAt(point [3]float32, clampToWater bool) ([3]float32, error) {
	if h == nil || h.stride < 2 || h.rows < 2 || len(h.pixels) != h.stride*h.rows {
		return [3]float32{}, errors.New("incomplete CURRENT terrain normal grid")
	}
	for _, v := range point {
		if !finite(v) {
			return [3]float32{}, errors.New("nonfinite CURRENT terrain normal query")
		}
	}
	if !finite(h.size) || h.size <= 0 || !finite(h.zScale) || !finite(h.water) {
		return [3]float32{}, errors.New("invalid CURRENT terrain normal scales")
	}
	s := lightSampler{h: h, spacing: h.size / 16, math: true}
	var water func() (bool, error)
	if clampToWater {
		water = func() (bool, error) {
			waterHeight := h.water
			height, err := h.HeightAt(point, false)
			return height <= waterHeight, err
		}
	}
	result, err := s.sample(point[0], point[1], water)
	if err != nil {
		return [3]float32{}, err
	}
	for _, v := range result {
		if !finite(v) {
			return [3]float32{}, errors.New("nonfinite CURRENT interpolated terrain normal")
		}
	}
	return [3]float32(result), nil
}

func (h *Relief) sampleCurrentTerrain(point [3]float32, followNormal, clampToWater bool) (float32, [3]float32, error) {
	if h == nil || h.recipe == nil {
		return 0, [3]float32{}, errors.New("missing CURRENT terrain alignment domain")
	}
	return h.sampleCurrentTerrainWrapped(point, followNormal, clampToWater, h.contourSpan(), [2]bool{h.recipe.wrapX, h.recipe.wrapY})
}

func (h *Relief) sampleCurrentTerrainWrapped(point [3]float32, followNormal, clampToWater bool, span [2]float32, wrap [2]bool) (float32, [3]float32, error) {
	for _, i := range [...]int{1, 0} {
		if wrap[i] {
			v, err := nearestPeriod(point[i], 0, span[i])
			if err != nil {
				return 0, [3]float32{}, err
			}
			point[i] = v
		}
	}
	point[2] = 0

	water := float32(0)
	if clampToWater {
		water = h.water
	}
	height, err := h.HeightAt(point, false)
	if err != nil {
		return 0, [3]float32{}, err
	}
	if clampToWater && height < water {
		height = water
	}
	var normal [3]float32
	if followNormal {
		normal, err = h.NormalAt(point, clampToWater)
		if err != nil {
			return 0, normal, err
		}
	}
	return height, normal, nil
}

func (h *Relief) SampleCurrentTerrain(point [3]float32, followNormal, clampToWater bool) (float32, [3]float32, error) {
	return h.sampleCurrentTerrain(point, followNormal, clampToWater)
}

func (h *Relief) SampleCurrentTerrainWithQueries(point [3]float32, followNormal, clampToWater bool, readWrap func(int) (bool, error)) (float32, [3]float32, error) {
	if h == nil || h.recipe == nil || readWrap == nil {
		return 0, [3]float32{}, errors.New("missing current terrain/map query receiver")
	}
	span := h.contourSpan()
	y, err := readWrap(1)
	if err != nil {
		return 0, [3]float32{}, err
	}
	x, err := readWrap(0)
	if err != nil {
		return 0, [3]float32{}, err
	}
	return h.sampleCurrentTerrainWrapped(point, followNormal, clampToWater, span, [2]bool{x, y})
}

func (h *Relief) NormalizeCurrentPosition(point [3]float32) ([3]float32, error) {
	if h == nil || h.recipe == nil {
		return point, errors.New("Unit position lacks the actual terrain wrap domain")
	}
	for _, value := range point {
		if !finite(value) {
			return point, errors.New("nonfinite Unit position")
		}
	}
	span := h.contourSpan()
	for axis, wrap := range [2]bool{h.recipe.wrapX, h.recipe.wrapY} {
		if !wrap {
			continue
		}
		value, err := nearestPeriod(point[axis], 0, span[axis])
		if err != nil {
			return point, err
		}
		point[axis] = value
	}
	return point, nil
}

func (h *Relief) CurrentMovementPeriod() ([2]float32, error) {
	if h == nil || h.recipe == nil {
		return [2]float32{}, errors.New("Unit movement lacks its current terrain domain")
	}
	span := h.contourSpan()
	var period [2]float32
	for axis, wrap := range [2]bool{h.recipe.wrapX, h.recipe.wrapY} {
		if wrap {
			period[axis] = span[axis]
		}
	}
	return period, nil
}
