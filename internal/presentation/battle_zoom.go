package presentation

import "math"

type BattleZoom struct {
	Distance, FieldOfView, MinimumDistance, GlobeFirstKey float32
	TargetHeight                                          float32
}

func (v BattleZoom) Valid() bool {
	return v.Distance > 0 && v.FieldOfView > 0 && v.FieldOfView < 180 &&
		v.GlobeFirstKey > v.MinimumDistance && !math.IsInf(float64(v.Distance), 0) &&
		!math.IsInf(float64(v.GlobeFirstKey), 0) && !math.IsInf(float64(v.MinimumDistance), 0)
}

func RotateMapPoint(x, y, angle float32) (float32, float32) {
	if angle == 0 {
		return x, y
	}
	s, c := math.Sincos(float64(angle))
	return float32(c*float64(x) - s*float64(y)), float32(s*float64(x) + c*float64(y))
}

func BattleHeading(direction [3]float32, ordinary, base float32) float32 {
	octant := func(x float64) int {
		return (int(math.Copysign(math.Ceil(math.Abs(x)-0.5), x))%8 + 8) % 8
	}
	attack := octant(math.Atan2(float64(direction[0]), float64(direction[1])) * (4 / math.Pi))
	view := octant(-float64(ordinary) * (180 / math.Pi) * float64(math.Float32frombits(0x3cb60b61)))
	turns := [8]float32{45, 35, -40, -30, -45, 35, 30, -30}
	return base + turns[(attack-view+8)%8]*(math.Pi/180)
}

func (v BattleZoom) PlanarLens(width, height int, plotSize float32) (scale, centerY float32) {
	focal := math.Hypot(float64(width), float64(height)) / (2 * math.Tan(float64(v.FieldOfView)*math.Pi/360))
	scale = float32(focal * float64(plotSize) / float64(v.Distance))
	fraction := min(float32(1), max(float32(0), (v.Distance-v.MinimumDistance)/(v.GlobeFirstKey-v.MinimumDistance)))
	center := math.Float32frombits(0x3ebceeee) + math.Float32frombits(0x3df5c28f)*(1-fraction)
	return scale, 1 - center
}
