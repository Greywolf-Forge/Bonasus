// SPDX-License-Identifier: MIT
package terrain

import "math"

func (h *Relief) CloudHeightRange() (float32, float32) {
	r := h.recipe
	if r == nil || r.sources == nil {
		return h.CaptureHeightRange()
	}
	src := r.sources
	low, high := byte(255), byte(0)
	for _, kind := range []int{ocean, flat, coast1, coast3, coast5, coast7} {
		for _, patch := range src.families[kind] {
			for _, sample := range patch {
				low = min(low, sample)
				high = max(high, sample)
			}
		}
	}
	if low > high {
		return h.CaptureHeightRange()
	}

	var extra [16][16 * 16]float32
	var maximum float32
	for i, patch := range src.families[hill][:min(15, len(src.families[hill]))] {
		for j, sample := range patch {
			extra[i+1][j] = float32(math.Floor(float64(float32(sample) * r.hill)))
			maximum = max(maximum, extra[i+1][j])
		}
	}
	for k, patch := range src.families[peak][:min(15, len(src.families[peak]))] {
		for j, sample := range patch {
			z := float32(math.Floor(float64(float32(sample) * r.peak)))
			for mask := range extra {
				if mask&(k+1) == 0 {
					maximum = max(maximum, z+extra[mask][j])
				}
			}
		}
	}
	return min(h.water, float32(low)*h.zScale), max(h.water, min(255, float32(high)+maximum)*h.zScale)
}
