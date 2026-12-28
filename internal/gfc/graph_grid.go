package gfc

import (
	"errors"
	"image"
	"math"
	"sort"
)

type graphGrid struct {
	axis  [2][2]float32
	color [4]byte
}

func nextGridTick(value, step float32, limits [2]float32, pixel int) (float32, error) {
	next := value + step
	if next <= value {
		return 0, errors.New("graph grid increment does not advance the active axis")
	}
	nextPixel, _ := graphCoordinate(next, limits)
	if next >= limits[1] || nextPixel != pixel {
		return next, nil
	}
	bits := math.Float32bits(value)
	second := next + step
	const fraction = uint32(1<<23) - 1
	if bits&^fraction != math.Float32bits(second)&^fraction ||
		float64(next)-float64(value) != float64(second)-float64(next) {
		return next, nil
	}
	edge := bits | fraction
	if value < 0 {
		edge = bits &^ fraction
	}
	end := min(limits[1], math.Float32frombits(edge))
	stride := float64(next) - float64(value)
	count := int((float64(end) - float64(value)) / stride)
	if count < 2 {
		return next, nil
	}
	tick := func(i int) float32 { return float32(float64(value) + float64(i)*stride) }

	i := sort.Search(count, func(i int) bool {
		p, _ := graphCoordinate(tick(i+1), limits)
		return p != pixel
	})
	return tick(min(i+1, count)), nil
}

func (g *Graph) GridImage() (*image.NRGBA, error) {
	if g.grid == nil {
		return nil, nil
	}
	const key = -1
	if cached, ok := g.cache.Load(key); ok {
		return cached.(*image.NRGBA), nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	var marks [2][128]bool
	for axis, definition := range g.grid.axis {
		other := g.limits[1-axis]
		if _, ok := graphCoordinate((other[0]+other[1])*.5, other); !ok {
			continue
		}
		limits := g.limits[axis]
		for tick := definition[0]; tick <= limits[1]; {
			pixel, ok := graphCoordinate(tick, limits)
			if !ok {
				break
			}
			marks[axis][pixel] = true
			next, err := nextGridTick(tick, definition[1], limits, pixel)
			if err != nil {
				return nil, err
			}
			tick = next
		}
	}
	for y := 1; y < 127; y++ {
		for x := 1; x < 127; x++ {
			if marks[0][x] || marks[1][y] {
				p := img.PixOffset(x, 127-y)
				copy(img.Pix[p:p+4], g.grid.color[:])
			}
		}
	}
	cached, _ := g.cache.LoadOrStore(key, img)
	return cached.(*image.NRGBA), nil
}
