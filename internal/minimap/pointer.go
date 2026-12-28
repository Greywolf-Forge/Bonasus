package minimap

import "image"

func (s Section) PointerXY(local [2]float32, extent [2]float32, grid image.Point, plot float32) (xy [2]float32, inside bool) {
	if !(local[0] >= 0 && local[0] < extent[0] && local[1] >= 0 && local[1] < extent[1]) || grid.X <= 0 || grid.Y <= 0 || !(plot > 0) {
		return xy, false
	}
	lerp := func(a, b, t float32) float32 { return float32((1-t)*a) + float32(t*b) }
	u, v := local[0]/extent[0], local[1]/extent[1]
	edge := s.FittedEdges()
	tx := lerp(edge.Left, edge.Right, u)
	ty := lerp(edge.Top, edge.Bottom, v)
	hx, hy := float32(grid.X)*plot*.5, float32(grid.Y)*plot*.5
	return [2]float32{lerp(-hx, hx, tx), lerp(-hy, hy, 1-ty)}, true
}
