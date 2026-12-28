package window

import (
	"errors"
	"math"

	"bonasusx5/internal/gfc"
	"bonasusx5/internal/presentation"
)

const (
	ordinarySceneLayer = 1
	plotUnitLayer      = 2
	plotGroundLayer    = 4
	mappedGroundLayer  = 8
	mappedOverlayLayer = 16
	cameraOverlayLayer = 32
	mapCaptionLayer    = 128
	mappedRenderLayers = ordinarySceneLayer | plotUnitLayer | mappedGroundLayer | mappedOverlayLayer | cameraOverlayLayer
)

func (c PlotReport) cameraLayers() int {
	mask := ordinarySceneLayer | plotGroundLayer | cameraOverlayLayer
	if c.RenderUnits {
		mask |= plotUnitLayer
	}
	return mask
}

type PlotReport struct {
	Pending                                 []string `json:",omitempty"`
	Widget                                  string
	Plot                                    [2]int32
	Eye, Target                             [3]float32
	Width, Height                           int
	Near, Far, VerticalFOV                  float64
	RenderUnits                             bool
	GroundTriangles, RouteRoots, RiverRoots int
}

func plotLens(name string, rect gfc.Rect, plot gfc.PlotGraphic) (PlotReport, error) {
	width := (int64(rect.Width) + 1) &^ 1
	if width <= 0 || width > math.MaxInt32 || rect.Height <= 0 {
		return PlotReport{}, errors.New("plot target extent outside native dimensions")
	}
	d := float32(plot.Distance)
	target := plot.Point
	eye := [3]float32{target[0], target[1] - float32(1.3)*d, target[2] + d}
	aspect := float64(width) / float64(rect.Height)
	fov := 2 * math.Atan(math.Tan(math.Pi/8)/math.Hypot(1, aspect)) * 180 / math.Pi
	return PlotReport{Widget: name, Plot: [2]int32{plot.X, plot.Y}, Eye: eye, Target: target, Width: int(width), Height: int(rect.Height), Near: 20, Far: 5000, VerticalFOV: fov, RenderUnits: plot.RenderUnits}, nil
}

func (c PlotReport) axes() (forward, up, right [3]float64) {
	dy, dz := float64(c.Target[1]-c.Eye[1]), float64(c.Target[2]-c.Eye[2])
	length := math.Hypot(dy, dz)
	if length*length < 1e-10 || (dy/length)*(dy/length) < .5 {
		return [3]float64{1, 0, 0}, [3]float64{0, 1, 0}, [3]float64{0, 0, 1}
	}
	dy, dz = dy/length, dz/length
	sign := math.Copysign(1, dy)
	return [3]float64{0, dy, dz}, [3]float64{0, -dz * sign, dy * sign}, [3]float64{sign, 0, 0}
}

func (c PlotReport) frame() presentation.WorldFrame {
	forward, up, right := c.axes()
	hy := math.Tan(c.VerticalFOV * math.Pi / 360)
	hx := hy * float64(c.Width) / float64(c.Height)
	return presentation.WorldFrame{Target: [3]float64{float64(c.Target[0]), float64(c.Target[1]), float64(c.Target[2])}, Eye: [3]float64{float64(c.Eye[0]), float64(c.Eye[1]), float64(c.Eye[2])}, Forward: forward, Up: up, Right: right, Left: -hx, RightEdge: hx, Bottom: -hy, Top: hy, Width: c.Width, Height: c.Height, Near: c.Near, Far: c.Far}
}
