package presentation

import "math"

type GroundLandscape interface {
	PlotSize() float32
	InputPoint(eye, direction [3]float32) ([3]float32, error)
}

type MapProjection struct {
	Globe                            *GlobeProjection `json:"-"`
	OriginX, OriginY, Scale, Bearing float32
	Width, Height, ClientW, ClientH  int
	EyeHeight                        float32
	Perspective                      *WorldFrame     `json:",omitempty"`
	Landscape                        GroundLandscape `json:"-"`
}

func (p MapProjection) CameraAxes() (forward, up, right [3]float32) {
	if f := p.Perspective; f != nil {
		for i := range forward {
			forward[i], up[i], right[i] = float32(f.Forward[i]), float32(f.Up[i]), float32(f.Right[i])
		}
		return
	}
	x, y := RotateMapPoint(1, 0, p.Bearing)
	return [3]float32{0, 0, -1}, [3]float32{-y, x, 0}, [3]float32{x, y, 0}
}

func (p MapProjection) MapFromScreen(x, y float32) (float32, float32) {
	return RotateMapPoint((x-p.OriginX)/p.Scale, (y-p.OriginY)/p.Scale, -p.Bearing)
}

func (p MapProjection) ScreenFromMap(x, y float32) (float32, float32) {
	x, y = RotateMapPoint(x, y, p.Bearing)
	return p.OriginX + x*p.Scale, p.OriginY + y*p.Scale
}

func (p MapProjection) ContainsPoint(point [3]float32) bool {
	if p.Globe != nil {
		var ok bool
		point, ok = p.Globe.MapPoint(point[0], point[1])
		if !ok {
			return false
		}
	}
	if f := p.Perspective; f != nil {
		return f.IntersectsSphere([3]float64{float64(point[0]), float64(point[1]), float64(point[2])}, 0)
	}
	if p.Landscape == nil || p.Scale <= 0 {
		return false
	}
	size := p.Landscape.PlotSize()
	x, y := p.ScreenFromMap(float32(p.Width)*.5+point[0]/size, float32(p.Height)*.5-point[1]/size)
	return x >= 0 && y >= 0 && x < float32(p.ClientW) && y < float32(p.ClientH)
}

func (p MapProjection) GridAt(x, y float32) (gx, gy float32, px, py int, inside bool) {
	if p.Perspective != nil {
		if x < 0 || y < 0 || x >= float32(p.ClientW) || y >= float32(p.ClientH) {
			return
		}
		if p.Globe != nil {
			u, v, found := p.Globe.UVAt(x, y)
			if !found {
				return
			}
			gx, gy = u*float32(p.Width), v*float32(p.Height)
			px, py = int(math.Floor(float64(gx))), int(math.Floor(float64(float32(p.Height)-gy)))
			inside = px >= 0 && px < p.Width && py >= 0 && py < p.Height
			return
		}
		if p.Landscape == nil {
			return
		}
		size := p.Landscape.PlotSize()
		origin, dir := p.Ray(x, y, size)
		contact, e := p.Landscape.InputPoint(origin, dir)
		if e != nil {
			return
		}
		gx, gy = float32(p.Width)*.5+contact[0]/size, float32(p.Height)*.5-contact[1]/size
		px, py = int(math.Floor(float64(gx))), int(math.Floor(float64(float32(p.Height)*.5+contact[1]/size)))
		inside = px >= 0 && py >= 0 && px < p.Width && py < p.Height
		return
	}
	gx, gy = p.MapFromScreen(x, y)
	px, py = int(math.Floor(float64(gx))), p.Height-1-int(math.Floor(float64(gy)))
	inside = px >= 0 && py >= 0 && px < p.Width && py < p.Height
	return
}

func (p MapProjection) CameraEye(plotSize float32) [3]float32 {
	if f := p.Perspective; f != nil {
		return [3]float32{float32(f.Eye[0]), float32(f.Eye[1]), float32(f.Eye[2])}
	}
	eye, _ := p.Ray(float32(p.ClientW)/2, float32(p.ClientH)/2, plotSize)
	return eye
}

func (p MapProjection) Ray(x, y, plotSize float32) (origin, direction [3]float32) {
	if p.Perspective != nil {
		return p.Perspective.PickRay(float64(x), float64(y))
	}
	gx, gy := p.MapFromScreen(x, y)
	return [3]float32{(gx - float32(p.Width)*.5) * plotSize, (float32(p.Height)*.5 - gy) * plotSize, p.EyeHeight * plotSize}, [3]float32{0, 0, -1}
}

func (p MapProjection) GroundRay(x, y, plotSize float32) (origin, direction [3]float32, hit bool) {
	if p.Globe != nil {
		gx, gy, _, _, ok := p.GridAt(x, y)
		if !ok {
			return
		}
		origin = [3]float32{(gx - float32(p.Width)*.5) * plotSize, (float32(p.Height)*.5 - gy) * plotSize, float32(p.Globe.Frame.Eye[2])}
		return origin, [3]float32{0, 0, -1}, true
	}
	origin, direction = p.Ray(x, y, plotSize)
	return origin, direction, true
}
