package presentation

import (
	"bonasusx5/internal/pc24"
	"errors"
	"image"
	"math"
)

type WorldFrame struct {
	Orthographic                 bool `json:",omitempty"`
	FlightMouse                  bool `json:",omitempty"`
	PhysicalMain                 bool
	Script                       WorldCameraScript
	Current                      WorldCameraCurrent
	CameraRequestSerial          uint64
	Target                       [3]float64
	Eye, Right, Up, Forward      [3]float64
	Left, RightEdge, Bottom, Top float64
	Near, Far                    float64
	FocusDistance                float64 `json:",omitempty"`
	MaximumDistance              float32 `json:",omitempty"`
	Width, Height                int
}

func (v OrdinaryLens) frame(target [3]float64, distance, turn float64, width, height int, offensive bool) WorldFrame {
	t := unitZoom((distance - v.Minimum) / (v.GlobeFirst - v.Minimum))
	pitch := -(v.LowerPitch + (v.UpperPitch-v.LowerPitch)*t*t) * math.Pi / 180

	yaw := turn
	centerBase := math.Float32frombits(0x3ebceeee)
	if !offensive {
		yaw += (v.MinYaw + (v.MaxYaw-v.MinYaw)*(.5+.5*v.MaxTurn*(1-t)*(1-t))) * math.Pi / 180
		centerBase = math.Float32frombits(0x3f11aaaa)
	}
	sp, cp := math.Sincos(pitch)
	sy, cy := math.Sincos(yaw)
	f := WorldFrame{Current: v.appliedCameraCurrent(turn, offensive), Target: target, FocusDistance: distance, Right: [3]float64{cy, sy, 0}, Up: [3]float64{-sy * sp, cy * sp, cp}, Forward: [3]float64{-sy * cp, cy * cp, -sp}, Width: width, Height: height}
	for i := range f.Eye {
		f.Eye[i] = target[i] - distance*f.Forward[i]
	}
	hy := math.Tan(v.FieldOfView*math.Pi/360) * float64(height) / math.Hypot(float64(width), float64(height))
	hx := hy * float64(width) / float64(height)
	center := float64(centerBase) + float64(math.Float32frombits(0x3df5c28f))*(1-t)
	shift := 2 * hy * (center - .5)
	f.Left, f.RightEdge, f.Bottom, f.Top = -hx, hx, -hy-shift, hy-shift
	return f
}

func (z *OrdinaryZoom) Frame(target [3]float64, turn float64) (WorldFrame, error) {
	return z.frameAtDistance(target, turn, z.lens.distance(float64(z.current.Zoom)), false)
}

func (z *OrdinaryZoom) FrameAtScale(target [3]float64, turn float64, scale float32, offensive bool) (WorldFrame, error) {
	if scale == z.Scale() {
		return z.frameAtDistance(target, turn, z.lens.distance(float64(z.current.Zoom)), offensive)
	}
	if !(scale > 0) {
		return WorldFrame{}, errors.New("non-positive mapped camera scale")
	}
	return z.frameAtDistance(target, turn, z.lens.focalPlots/float64(scale), offensive)
}

func (z *OrdinaryZoom) frameAtDistance(target [3]float64, turn, distance float64, offensive bool) (WorldFrame, error) {
	if err := z.legacyMainProjection(); err != nil {
		return WorldFrame{}, err
	}
	r := z.lens
	v := r.source
	f := v.frame(target, distance, turn, r.width, r.height, offensive)
	f.MaximumDistance = float32(r.maximum)
	f.Current.Look = z.look.snapshot()
	f.Current.Zoom = CameraZoomCurrent{Known: true, Value: z.current.Zoom}
	if err := f.clip(v.FarClipHeight, v.NearFarRatio, r.maximum, distance >= v.GlobeFirst); err != nil {
		return WorldFrame{}, err
	}
	return f, nil
}

func (f *WorldFrame) clip(height, ratio, maximum float64, fixed bool) error {
	near, far := 10., maximum*2
	if !fixed {
		if !(ratio > 0) {
			return errors.New("ordinary camera requires a positive near/far ratio")
		}
		far = 0
		for _, v := range [2]float64{f.Top, f.Bottom} {
			for _, u := range [2]float64{f.Left, f.RightEdge} {
				ray := f.direction(u, v)
				if ray[2] == 0 {
					return errors.New("camera corner parallel to the far clip plane")
				}

				far = max(far, math.Abs((height-f.Eye[2])/ray[2]))
			}
		}
		capNear := max(10., .2*math.Abs(f.Eye[2]))
		near = far / ratio
		if near > capNear {
			near, far = capNear, ratio*capNear
		}
	}
	near = max(near, far/10000., float64(math.Float32frombits(0x3dcccccd)))
	if !(near < far) || math.IsInf(far, 0) {
		return errors.New("invalid ordinary camera clipping planes")
	}
	f.Near, f.Far = near, far
	return nil
}

func (f WorldFrame) direction(u, v float64) [3]float64 {
	var d [3]float64
	for i := range d {
		d[i] = f.Forward[i] + u*f.Right[i] + v*f.Up[i]
	}
	return d
}

func (f WorldFrame) Ray(x, y float64) [3]float64 {
	if f.Orthographic {
		return f.Forward
	}
	return f.direction(f.Left+(f.RightEdge-f.Left)*x/float64(f.Width), f.Top-(f.Top-f.Bottom)*y/float64(f.Height))
}

func (f WorldFrame) PickRay(x, y float64) (eye, direction [3]float32) {

	word := func(v float64) float64 { return float64(float32(v)) }
	u := word(pc24.Div(x, float64(f.Width)))
	v := word(pc24.Sub(1, pc24.Div(y, float64(f.Height))))
	u = word(pc24.Add(word(f.Left), pc24.Mul(u, pc24.Sub(word(f.RightEdge), word(f.Left)))))
	v = word(pc24.Add(word(f.Bottom), pc24.Mul(v, pc24.Sub(word(f.Top), word(f.Bottom)))))
	if f.Orthographic {
		camera := f.CurrentShaderDrawCamera()
		eye = mainCameraRayCombine(camera.Eye, camera.Basis, float32(u), float32(v))
		direction, _ = NormalizeEntityDirectionPC24([3]float32{camera.Basis[0], camera.Basis[3], camera.Basis[6]})
		return
	}
	var q [3]float64
	for i := range eye {
		eye[i] = float32(f.Eye[i])
		q[i] = word(pc24.Add(pc24.Add(word(f.Forward[i]), pc24.Mul(word(f.Right[i]), u)), pc24.Mul(word(f.Up[i]), v)))
	}

	length := pc24.Sqrt(pc24.Add(pc24.Add(pc24.Mul(q[0], q[0]), pc24.Mul(q[1], q[1])), pc24.Mul(q[2], q[2])))
	if !(length > float64(math.Float32frombits(0x358637bd))) {
		return
	}
	inv := pc24.Div(1, length)
	for i := range q {
		direction[i] = float32(pc24.Mul(q[i], inv))
	}
	return
}

func (f WorldFrame) cameraPoint(p [3]float64) (u, v, depth float64) {
	for i := range p {
		d := p[i] - f.Eye[i]
		u += d * f.Right[i]
		v += d * f.Up[i]
		depth += d * f.Forward[i]
	}
	return
}

func (f WorldFrame) IntersectsSphere(center [3]float64, radius float64) bool {
	u, v, depth := f.cameraPoint(center)
	if !(radius >= 0 && depth+radius > f.Near && depth-radius < f.Far) {
		return false
	}
	if f.Orthographic {
		return u-f.Left > -radius && f.RightEdge-u > -radius && v-f.Bottom > -radius && f.Top-v > -radius
	}
	return u-f.Left*depth > -radius*math.Hypot(1, f.Left) &&
		f.RightEdge*depth-u > -radius*math.Hypot(1, f.RightEdge) &&
		v-f.Bottom*depth > -radius*math.Hypot(1, f.Bottom) &&
		f.Top*depth-v > -radius*math.Hypot(1, f.Top)
}

func (f WorldFrame) Project(p [3]float64) (x, y, depth float64) {
	u, v, depth := f.cameraPoint(p)
	if f.Orthographic {
		return float64(f.Width) * (u - f.Left) / (f.RightEdge - f.Left), float64(f.Height) * (f.Top - v) / (f.Top - f.Bottom), depth
	}
	if depth <= 0 {
		return math.NaN(), math.NaN(), depth
	}
	return float64(f.Width) * (u/depth - f.Left) / (f.RightEdge - f.Left), float64(f.Height) * (f.Top - v/depth) / (f.Top - f.Bottom), depth
}

func (f WorldFrame) TerrainAnchors(grid image.Point, size, minZ, maxZ float64) image.Rectangle {
	return f.terrainBounds(grid, size, minZ, maxZ).anchors(grid, 0)
}

func (f WorldFrame) TerrainPanAnchors(grid image.Point, size, minZ, maxZ float64) (visible, installed image.Rectangle) {
	b := f.terrainBounds(grid, size, minZ, maxZ)
	return b.anchors(grid, 0), b.anchors(grid, .5)
}

type terrainAnchorBounds struct{ x0, y0, x1, y1 float64 }

func (f WorldFrame) terrainBounds(grid image.Point, size, minZ, maxZ float64) terrainAnchorBounds {
	var corners [8][3]float64
	for i := range corners {
		t := f.Near
		if i&4 != 0 {
			t = f.Far
		}
		x, y := f.Left, f.Bottom
		if i&1 != 0 {
			x = f.RightEdge
		}
		if i&2 != 0 {
			y = f.Top
		}
		if f.Orthographic {
			for k := range corners[i] {
				corners[i][k] = f.Eye[k] + x*f.Right[k] + y*f.Up[k] + t*f.Forward[k]
			}
			continue
		}
		d := f.direction(x, y)
		for k := range corners[i] {
			corners[i][k] = f.Eye[k] + t*d[k]
		}
	}
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	extend := func(x, y float64) {
		ax, ay := x/size+float64(grid.X)*.5, y/size+float64(grid.Y)*.5
		x0, y0 = math.Min(x0, ax), math.Min(y0, ay)
		x1, y1 = math.Max(x1, ax), math.Max(y1, ay)
	}
	for i, a := range corners {
		if minZ <= a[2] && a[2] <= maxZ {
			extend(a[0], a[1])
		}
		for _, bit := range [...]int{1, 2, 4} {
			if i&bit != 0 {
				continue
			}
			b := corners[i|bit]
			if a[2] == b[2] {
				continue
			}
			for _, z := range [...]float64{minZ, maxZ} {
				t := (z - a[2]) / (b[2] - a[2])
				if t >= 0 && t <= 1 {
					extend(a[0]+t*(b[0]-a[0]), a[1]+t*(b[1]-a[1]))
				}
			}
		}
	}
	return terrainAnchorBounds{x0, y0, x1, y1}
}

func (b terrainAnchorBounds) anchors(grid image.Point, margin float64) image.Rectangle {
	if math.IsInf(b.x0, 1) {
		return image.Rectangle{}
	}

	x0, y0 := math.Max(0, math.Ceil(b.x0-.5-margin)), math.Max(0, math.Ceil(b.y0-.5-margin))
	x1, y1 := math.Min(float64(grid.X+1), math.Floor(b.x1+.5+margin)+1), math.Min(float64(grid.Y+1), math.Floor(b.y1+.5+margin)+1)
	if x0 >= x1 || y0 >= y1 {
		return image.Rectangle{}
	}
	return image.Rect(int(x0), int(y0), int(x1), int(y1))
}
