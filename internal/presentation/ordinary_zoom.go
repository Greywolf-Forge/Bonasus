package presentation

import (
	"errors"
	"math"
)

type OrdinaryLens struct {
	Overlays                                               *CameraOverlays
	SkyFirst, MorphFirst                                   float32
	Minimum, SmallestMaximum, Start, FieldOfView, PlotSize float64
	GlobeFirst, GlobeLast, MaximumFader                    float64
	LowerPitch, UpperPitch, MinYaw, MaxYaw, MaxTurn        float64
	FarClipHeight, NearFarRatio                            float64
	MinScrollSpeed, MaxScrollSpeed                         float64
	ForceSmallest, WindowScroll                            bool
}

type CameraMap struct {
	Width, Height, RasterHeight int
	Round, WrapX, WrapY         bool
	GraphicsLevel               int
}

type ZoomRange struct {
	source                         OrdinaryLens
	width, height                  int
	cloudStart, cloudThreshold     float32
	minimum, maximum, near, far    float64
	focalPlots                     float64
	minScroll, maxScroll, plotSize float64
	windowScroll                   bool
}

func unitZoom(v float64) float64 { return min(1, max(0, v)) }

func (v OrdinaryLens) Range(m CameraMap, width, height int) (ZoomRange, error) {
	if width <= 0 || height <= 0 || m.Width <= 0 || m.Height <= 0 || !(v.Minimum > 0 && v.SmallestMaximum > v.Minimum && v.Start >= v.Minimum && v.GlobeFirst > v.Minimum && v.GlobeLast >= v.GlobeFirst && v.FieldOfView > 0 && v.FieldOfView < 180 && v.PlotSize > 0) {
		return ZoomRange{}, errors.New("invalid ordinary camera source or viewport")
	}
	vw, vh := float64(width), float64(height)
	slope := math.Tan(v.FieldOfView * math.Pi / 360)
	maximum := v.SmallestMaximum
	if !v.ForceSmallest {
		if !(v.MaximumFader > 0 && v.MaximumFader*v.FieldOfView < 180) {
			return ZoomRange{}, errors.New("invalid camera maximum distance fader")
		}
		var fit float64
		if m.Round && m.WrapX != m.WrapY {
			if m.RasterHeight <= 0 {
				return ZoomRange{}, errors.New("round camera fit requires the landscape raster height")
			}
			n := min(150, max(60, m.RasterHeight>>4))
			extent := float64(m.Width)
			if m.WrapY {
				if m.GraphicsLevel < 0 || m.GraphicsLevel > 2 {
					return ZoomRange{}, errors.New("unknown renderer resolution for vertical globe")
				}
				grid := float64(int(2048) >> uint(m.GraphicsLevel))
				n |= 1
				n = int(math.Trunc(grid*float64(m.Height)/float64(m.Width)) * float64(n) / grid)
				extent = float64(m.Height)
			}
			n += n & 1
			if n <= 0 {
				return ZoomRange{}, errors.New("empty cylindrical camera mesh")
			}
			const aspectSlope = (.20593367516994476 - .20942407846450806) / (1.6249998807907104 - 1)
			correction := min(2, max(.1, .20942407846450806+aspectSlope*(float64(m.Width)/float64(m.Height)-1)))
			radius := extent * v.PlotSize * .5 * correction / (float64(n) * math.Sin(math.Pi*.4300000071525574/float64(n)))
			fit = radius / math.Tan(v.FieldOfView*v.MaximumFader*math.Pi/360)
		} else {

			frame := v.frame([3]float64{}, v.Start, 0, width, height, false)
			hit := func(u, v float64) (float64, float64) {
				d := frame.direction(u, v)
				if d[2] >= 0 {
					return math.NaN(), math.NaN()
				}
				return -d[0] / d[2], -d[1] / d[2]
			}
			right, _ := hit(frame.RightEdge, 0)
			left, _ := hit(frame.Left, 0)
			_, top := hit(0, frame.Top)
			_, bottom := hit(0, frame.Bottom)
			fit = min(float64(m.Width)*v.PlotSize/math.Abs(right-left), float64(m.Height)*v.PlotSize/math.Abs(top-bottom)) * v.MaximumFader / -frame.Forward[2]
		}
		if !(fit > 0) || math.IsInf(fit, 0) {
			return ZoomRange{}, errors.New("ordinary camera map fit has no finite ground extent")
		}
		maximum = max(maximum, fit)
	}
	if !(v.MinScrollSpeed >= 0 && v.MaxScrollSpeed >= v.MinScrollSpeed) || math.IsInf(v.MaxScrollSpeed, 0) {
		return ZoomRange{}, errors.New("invalid camera scroll speed range")
	}
	r := ZoomRange{source: v, width: width, height: height, minimum: v.Minimum, maximum: maximum, minScroll: v.MinScrollSpeed, maxScroll: v.MaxScrollSpeed, plotSize: v.PlotSize, windowScroll: v.WindowScroll, focalPlots: math.Hypot(vw, vh) * v.PlotSize / (2 * slope)}
	if math.IsNaN(maximum) || math.IsInf(maximum, 0) || math.IsInf(r.focalPlots, 0) || math.IsNaN(r.focalPlots) {
		return ZoomRange{}, errors.New("non-finite ordinary camera projection")
	}

	transition := func(distance float64, margin uint32) float64 {
		d := float64(float32(distance) * math.Float32frombits(margin))
		v := (d - r.minimum) / (r.maximum - r.minimum)
		return float64(float32(math.Copysign(math.Sqrt(math.Abs(v)), v)))
	}
	r.near = transition(v.GlobeFirst, 0x3f733333)
	r.far = transition(v.GlobeLast, 0x3f866666)
	h := float64(float32(v.SkyFirst * float32(1.1)))
	if r.minimum < v.Start && v.Start < h && h < r.maximum {
		start, high := float32(r.zoomAt(v.Start)), float32(r.zoomAt(h))
		if start > 0 && start < high && high < 1 {
			r.cloudStart, r.cloudThreshold = start, high
		}
	}
	return r, nil
}

func (r ZoomRange) zoomAt(distance float64) float64 {
	return math.Sqrt(unitZoom((distance - r.minimum) / (r.maximum - r.minimum)))
}
func (r ZoomRange) distance(z float64) float64 {
	return r.minimum + (r.maximum-r.minimum)*z*z
}

type OrdinaryZoom struct {
	main *mainCameraReceiver
	look cameraLookControl
	lens ZoomRange

	current, desired, saved cameraSourceBank
	lensBound               bool
}

func (z OrdinaryZoom) ScriptCameraControls(frame WorldFrame) (zoom, baseTurn, basePitch float32) {
	current := float64(z.current.Zoom)
	if frame.FocusDistance != z.lens.distance(current) {
		current = z.lens.zoomAt(frame.FocusDistance)
	}
	return float32(current), z.desired.BaseTurn, z.desired.BasePitch
}

func (r ZoomRange) Start(distance float64) OrdinaryZoom {
	z := OrdinaryZoom{look: newCameraLookControl(), lens: r, lensBound: true,
		current: newCameraSourceBank(), desired: newCameraSourceBank(), saved: newCameraSourceBank()}
	z.current.Zoom = float32(r.zoomAt(distance))
	z.desired.Zoom = z.current.Zoom
	return z
}

func (z *OrdinaryZoom) Reframe(r ZoomRange) error {
	if err := z.legacyMainProjection(); err != nil {
		return err
	}

	if !z.lensBound {
		z.lens, z.lensBound = r, true
		return nil
	}
	if r == z.lens {
		return nil
	}
	z.current.Zoom = float32(r.zoomAt(z.lens.distance(float64(z.current.Zoom))))
	z.desired.Zoom = float32(r.zoomAt(z.lens.distance(float64(z.desired.Zoom))))
	z.lens = r
	return nil
}

func (z *OrdinaryZoom) SetZoom(value float32) {
	target := float64(value)
	if target >= z.lens.near && target <= z.lens.far {
		if target > float64(z.desired.Zoom) {
			target = z.lens.far
		} else {
			target = z.lens.near
		}
	}
	z.desired.Zoom = float32(unitZoom(target))
}

func (z *OrdinaryZoom) change(delta float64) {
	z.SetZoom(float32(float64(z.desired.Zoom) + delta))
}

func (z OrdinaryZoom) GlobeDetail(frame WorldFrame) (canToggle bool, phase GlobePhase) {
	sky, morph := z.lens.source.SkyFirst, z.lens.source.MorphFirst
	if sky <= 0 || morph <= 0 || float32(z.lens.maximum) < sky {
		return false, GlobeNear
	}
	d := float32(frame.FocusDistance)
	switch {
	case d < sky:
		return true, GlobeNear
	case d < morph:
		return true, GlobeTransition
	default:
		return true, GlobeFar
	}
}

func (z *OrdinaryZoom) Wheel(out bool) {
	step := float64(math.Float32frombits(0x3d3020c5))
	if !out {
		step = -step
	}
	z.change(step)
}

func (z *OrdinaryZoom) Pages(up, down bool, seconds float64) {
	if seconds <= 0 {
		return
	}
	step := min(seconds, .3) * .5

	if up {
		z.change(-step)
	}
	if down {
		z.change(step)
	}
}

func (z OrdinaryZoom) ZoomPending() bool {
	return z.current.Zoom != z.desired.Zoom
}

func (z *OrdinaryZoom) Advance(seconds float64) bool {
	if z.current.Zoom == z.desired.Zoom || seconds < 0 {
		return false
	}
	current, desired := float64(z.current.Zoom), float64(z.desired.Zoom)
	next := current + (desired-current)*min(5*seconds, .3)

	if seconds == 0 || math.Abs(z.lens.distance(desired)-z.lens.distance(current)) < .1 {
		next = desired
	}
	z.current.Zoom = float32(next)
	return true
}

func (z OrdinaryZoom) CloudWind() (float32, bool) {
	levels, ok := z.AmbientLevels()
	return levels.Cloud, ok
}

func (z OrdinaryZoom) Scale() float32 {
	return float32(z.lens.focalPlots / z.lens.distance(float64(z.current.Zoom)))
}
