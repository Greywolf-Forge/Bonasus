package window

import (
	"image"
	"math"
)

type overlayMeshExtent struct {
	area      image.Rectangle
	low, high float32
}

func overlayMeshBounds(grid image.Point, points [][3]float32) overlayMeshExtent {
	if len(points) == 0 {
		return overlayMeshExtent{}
	}
	low, high := points[0], points[0]
	for _, p := range points[1:] {
		for i := range p {
			low[i] = min(low[i], p[i])
			high[i] = max(high[i], p[i])
		}
	}
	begin := func(x float64, size int) int { return int(min(float64(size+1), max(0, math.Ceil(x-.5)))) }
	end := func(x float64, size int) int { return int(min(float64(size+1), max(0, math.Floor(x+.5)+1))) }
	area := image.Rectangle{
		Min: image.Pt(begin(float64(low[0]), grid.X), begin(float64(grid.Y)-float64(high[2]), grid.Y)),
		Max: image.Pt(end(float64(high[0]), grid.X), end(float64(grid.Y)-float64(low[2]), grid.Y)),
	}
	return overlayMeshExtent{area, low[1], high[1]}
}
