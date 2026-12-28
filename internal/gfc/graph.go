package gfc

import (
	"errors"
	"image"
	"math"
	"slices"
	"sort"
	"sync"
)

type Graph struct {
	Bounds       [4]float32
	Label        [2]string
	limits       [2][2]float32
	fixed        [2]bool
	white, black int32
	grid         *graphGrid
	layers       []graphLayer
	cache        *sync.Map
}
type graphPoint struct{ x, y float32 }
type graphLayer struct {
	color          [4]byte
	points         []graphPoint
	present, owned bool
}

func (g *Graph) clone() *Graph {
	c := *g
	c.layers = slices.Clone(g.layers)
	for i := range c.layers {
		c.layers[i].owned = false
	}
	return &c
}

func (o *Owner) BindGraphSources(resolve func() (string, int32, int32, error)) {
	o.graphSources = resolve
}
func (o *Owner) newGraph(args []any) (ScreenWidget, error) {
	if o.graphSources == nil {
		return ScreenWidget{}, errors.New("graph has no active SDK art and color registry")
	}
	path, white, black, e := o.graphSources()
	if e != nil {
		return ScreenWidget{}, e
	}
	g := &Graph{white: white, black: black, cache: new(sync.Map)}
	for i, k := range [...]int{3, 4, 6, 7} {
		v := args[k].(float64)
		if v < math.MinInt32 || v > math.MaxInt32 {
			return ScreenWidget{}, errors.New("graph geometry outside native screen coordinates")
		}
		g.Bounds[i] = float32(v)
	}
	b := g.Bounds
	return ScreenWidget{Kind: "Graph", Name: args[0].(string), Art: path, Graph: g, Rect: Rect{int32(b[0]), int32(b[1]), int32(b[2]), int32(b[3])}, Action: WidgetAction{args[8].(int32), args[9].(int32), args[10].(int32)}}, nil
}
func (o *Owner) addGraphLayer(g *Graph, index int, colorID int32) error {
	color, err := o.graphColor(colorID)
	if err != nil {
		return err
	}
	l := graphLayer{present: true, owned: true, color: color}
	if index >= len(g.layers) {
		g.layers = append(g.layers, l)
	} else {
		g.layers[index] = l
	}
	return nil
}
func (o *Owner) graphColor(colorID int32) (color [4]byte, err error) {
	if o.lookupColor == nil {
		return color, errors.New("graph has no active ColorInfo provider")
	}
	rgba, e := o.lookupColor(colorID)
	if e != nil {
		return color, e
	}
	for i, v := range rgba {
		if !(v >= 0 && v <= 1) {
			return color, errors.New("invalid graph ColorInfo channel")
		}
		color[i] = byte(math.RoundToEven(float64(float32(v * 255))))
	}
	return color, nil
}

func (o *Owner) updateGraph(s *Screen, method string, args []any) (bool, error) {
	at, found := s.named[args[0].(string)]
	if !found {
		return false, nil
	}
	g := s.Widgets[at].Graph
	if g == nil {
		return false, nil
	}
	switch method {
	case "setGraphGrid":
		var grid graphGrid
		for i := range grid.axis {
			grid.axis[i] = [2]float32{float32(args[1+2*i].(float64)), float32(args[2+2*i].(float64))}
			for _, f := range grid.axis[i] {
				if math.IsInf(float64(f), 0) {
					return false, errors.New("graph grid exceeds native float")
				}
			}
		}
		if g.grid != nil {
			if g.grid.axis == grid.axis {
				return false, nil
			}
			grid.color = g.grid.color
		} else {
			color, err := o.graphColor(g.black)
			if err != nil {
				return false, err
			}
			grid.color = color
		}
		g.grid = &grid
	case "setGraphLabelX", "setGraphLabelY":
		axis := 0
		if method == "setGraphLabelY" {
			axis = 1
		}
		value := args[1].(string)
		if g.Label[axis] == value {
			return false, nil
		}
		g.Label[axis] = value
		return true, nil
	case "setGraphXDataRange", "setGraphYDataRange":
		axis := 0
		if method == "setGraphYDataRange" {
			axis = 1
		}
		limits := [2]float32{float32(args[1].(float64)), float32(args[2].(float64))}
		if math.IsInf(float64(limits[0]), 0) || math.IsInf(float64(limits[1]), 0) {
			return false, errors.New("graph axis exceeds native float")
		}
		if g.fixed[axis] && g.limits[axis] == limits {
			return false, nil
		}
		g.fixed[axis] = true
		g.limits[axis] = limits
	case "addGraphLayer", "clearGraphData", "addGraphData":
		slot := 1
		if method == "addGraphData" {
			slot = 3
		}
		index := int(args[slot].(int32))
		if index < 0 {
			return false, errors.New("negative graph layer")
		}
		switch method {
		case "addGraphLayer":
			if e := o.addGraphLayer(g, index, args[2].(int32)); e != nil {
				return false, e
			}
		case "clearGraphData":
			if index >= len(g.layers) || !g.layers[index].present {
				return false, nil
			}
			g.layers[index] = graphLayer{}
		case "addGraphData":
			x, y := float32(args[1].(float64)), float32(args[2].(float64))
			if math.IsInf(float64(x), 0) || math.IsInf(float64(y), 0) {
				return false, errors.New("graph sample exceeds native float")
			}
			if index >= len(g.layers) {

				if index > len(g.layers) {
					return false, errors.New("graph sample skips unallocated layer slots")
				}
				if e := o.addGraphLayer(g, index, g.white); e != nil {
					return false, e
				}
			}
			l := &g.layers[index]
			if !l.present {
				return false, nil
			}
			if !l.owned {
				l.points = slices.Clone(l.points)
				l.owned = true
			}
			p := graphPoint{x, y}
			if n := len(l.points); n > 0 && x < l.points[n-1].x {

				pos := sort.Search(n, func(i int) bool { return l.points[i].x > x })
				l.points = slices.Insert(l.points, pos, p)
			} else {
				l.points = append(l.points, p)
				for axis, value := range [2]float32{x, y} {
					if g.fixed[axis] {
						continue
					}
					r := &g.limits[axis]
					if len(l.points) == 1 {
						*r = [2]float32{value, value}
					} else {
						r[0] = min(r[0], value)
						r[1] = max(r[1], value)
					}
				}
			}
		}
	}
	g.cache = new(sync.Map)
	return true, nil
}

func (g *Graph) SameRaster(previous *Graph) bool {
	return previous != nil && previous.cache == g.cache
}

func (g *Graph) LayerCount() int { return len(g.layers) }
func graphCoordinate(value float32, r [2]float32) (int, bool) {
	span := float32(r[1] - r[0])
	if math.Abs(float64(span)) < 1e-7 {
		return 0, false
	}
	pixel := float32(float32(float32(float32(value-r[0])*128)/span) + .5)
	if math.IsNaN(float64(pixel)) {
		return 0, false
	}
	return int(max(float32(0), min(float32(127), pixel))), true
}

func (g *Graph) LayerImage(i int) *image.NRGBA {
	if i < 0 || i >= len(g.layers) {
		return nil
	}
	l := g.layers[i]
	if !l.present || len(l.points) < 2 {
		return nil
	}
	if img, ok := g.cache.Load(i); ok {
		return img.(*image.NRGBA)
	}
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	var height [128]int
	for k := 1; k < len(l.points); k++ {
		a, b := l.points[k-1], l.points[k]
		x0, ok0 := graphCoordinate(a.x, g.limits[0])
		x1, ok1 := graphCoordinate(b.x, g.limits[0])
		y0, ok2 := graphCoordinate(a.y, g.limits[1])
		y1, ok3 := graphCoordinate(b.y, g.limits[1])
		if !ok0 || !ok1 || !ok2 || !ok3 || x0 >= x1 {
			continue
		}
		for x := x0; x <= x1; x++ {
			height[x] = ((x1-x)*y0 + (x-x0)*y1) / (x1 - x0)
		}
	}
	for x := 1; x < 127; x++ {
		for y := 1; y <= min(126, height[x]); y++ {
			at := img.PixOffset(x, 127-y)
			copy(img.Pix[at:at+4], l.color[:])
		}
	}
	kept, _ := g.cache.LoadOrStore(i, img)
	return kept.(*image.NRGBA)
}
