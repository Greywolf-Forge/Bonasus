//go:build libgodot && linux && amd64 && cgo

package window

import (
	"math"
)

type GlowReport struct {
	NIF     string
	Visible bool
	Alpha   float32
	Shapes  int
}

func highlightAlpha(sample float32, selected, hovered bool) float32 {
	if !selected {
		if hovered {
			return .5
		}
		return 0
	}
	if hovered {
		return 1
	}
	phase := math.Mod(float64(sample), .75) * float64(math.Float32frombits(0x3faaaaab)) * math.Float64frombits(0x401921fb54442d18)
	return float32(((math.Sin(phase)+1)*.5 + 1) * .5)
}
