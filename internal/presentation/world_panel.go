package presentation

import "math"

const CityBarOffset = 80

func CityBarAnchor(origin, right [3]float32) [3]float32 {
	origin[0] += CityBarOffset * right[1]
	origin[1] -= CityBarOffset * right[0]
	return origin
}

func (f WorldFrame) ProjectCityBar(origin [3]float32, b *CityBillboard) (x, y, scale float32, visible bool) {
	point := [3]float64{float64(origin[0]), float64(origin[1]), float64(origin[2])}
	anchor := CityBarAnchor(origin, [3]float32{float32(f.Right[0]), float32(f.Right[1]), float32(f.Right[2])})
	px, py, depth := f.Project([3]float64{float64(anchor[0]), float64(anchor[1]), float64(anchor[2])})
	_, _, cityDepth := f.cameraPoint(point)
	if !(depth > 0 && depth >= f.Near && depth <= f.Far && cityDepth > 0) {
		return
	}

	if f.Orthographic {
		depth, cityDepth = 1, 1
	}
	derivative := float64(f.Width) / ((f.RightEdge - f.Left) * depth)
	diameter := float32((250 / cityDepth) / (f.RightEdge - f.Left))
	divisor := min(25., max(.1, float64(f.Width)*float64(diameter)*float64(math.Float32frombits(0x3c03126f))))
	dx, dy, dz := f.Eye[0]-point[0], f.Eye[1]-point[1], f.Eye[2]-point[2]
	angle := float32(0)
	if f.Orthographic {
		dx, dy, dz = -f.Forward[0], -f.Forward[1], -f.Forward[2]
	}
	if length := math.Sqrt(dz*dz + dy*dy + dx*dx); length > float64(math.Float32frombits(0x358637bd)) {
		angle = float32(dz / length)
	}
	wrapper := float32(math.Abs(float64(b.DistanceScale.At(float32(f.FocusDistance))) / float64(float32(divisor)) * float64(b.AngleScale.At(angle))))
	return float32(px), float32(py), float32(float64(b.RootScale()) * derivative * float64(wrapper)), true
}

type IndicatorBounds struct {
	top, bottom                                  float32
	leftEdge, leftBottom, rightEdge, rightBottom float32
}

func (s *EngineSettings) PlotIndicatorBounds(detail MapDetail) (IndicatorBounds, error) {
	var n [6]int32
	set, err := s.Integers("PlotIndicatorBounds", n[:])
	if err != nil {
		return IndicatorBounds{}, err
	}
	b := IndicatorBounds{top: 50, bottom: 165}
	if set {
		b.top, b.bottom = float32(max(0, n[0])), float32(max(1, n[1]))
		b.leftEdge, b.leftBottom = float32(n[2]), float32(max(0, n[3]))
		b.rightEdge, b.rightBottom = float32(n[4]), float32(max(0, n[5]))
	}
	if detail == DetailGlobe {
		b.bottom, b.leftBottom, b.rightBottom = 0, 0, 0
	}
	return b, nil
}

func (b IndicatorBounds) Clamp(x, y, w, h float64, front bool) (float32, float32, bool) {
	bottom := b.bottom
	if float32(x) <= b.leftEdge {
		bottom = max(bottom, b.leftBottom)
	}
	if float32(x) >= b.rightEdge {
		bottom = max(bottom, b.rightBottom)
	}
	top, last := float64(b.top), h-float64(bottom)
	inside := front && x >= 0 && x <= w && y >= top && y <= last
	return float32(min(w, max(0, x))), float32(min(last, max(top, y))), inside
}

func (f WorldFrame) ProjectIndicator(point [3]float64, bounds IndicatorBounds) (float32, float32, bool) {
	x, y, depth := f.Project(point)
	front := depth > float64(math.Float32frombits(0x3727c5ac))
	w, h := float64(f.Width), float64(f.Height)
	if !front && !f.Orthographic {
		u, v, z := f.cameraPoint(point)
		divided := func(num float64) float64 {
			if z != 0 {
				return num / -math.Abs(z)
			}
			if num == 0 {
				return 0
			}
			return math.Copysign(math.Inf(1), -num)
		}
		cx := (2*u - (f.RightEdge+f.Left)*z) / (f.RightEdge - f.Left)
		cy := (2*v - (f.Top+f.Bottom)*z) / (f.Top - f.Bottom)
		x, y = (1+divided(cx))*w/2, (1-divided(cy))*h/2
	}
	return bounds.Clamp(x, y, w, h, front)
}
