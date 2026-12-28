package terrain

import (
	"errors"
	"fmt"
	"image"
	"math"
)

type HeightSample struct {
	Z      float32
	Normal [3]float32
	Inside bool
}

func (h *Relief) AtWorld(p [3]float32) (HeightSample, error) {
	for _, v := range p {
		if !finite(v) {
			return HeightSample{}, errors.New("nonfinite height query")
		}
	}
	spacing := h.size / 16
	x, y := p[0]-h.rootX, p[1]-h.rootY
	if x < 0 || x > float32(h.stride-1)*spacing || y > 0 || y < -float32(h.rows-1)*spacing {
		return HeightSample{}, nil
	}
	gx, gy := x/spacing, -y/spacing
	ix, iy := int(gx), int(gy)
	step := h.step
	if step == 2 {
		ix &^= 1
		iy &^= 1
	}
	bx, by := ix, iy+step
	if gx-float32(ix) > gy-float32(iy) {
		bx, by = ix+step, iy
	}
	vertex := func(a, b int) [3]float32 {
		return [3]float32{float32(a) * spacing, float32(b) * spacing, float32(h.pixels[min(b, h.rows-1)*h.stride+min(a, h.stride-1)]) * h.zScale}
	}
	a, b, d := vertex(ix, iy), vertex(bx, by), vertex(ix+step, iy+step)
	diff := func(a, b [3]float32) [3]float32 { return [3]float32{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
	u, v := diff(a, b), diff(b, d)

	nx := float32(u[1]*v[2]) - float32(v[1]*u[2])
	ny := float32(v[0]*u[2]) - float32(u[0]*v[2])
	nz := float32(v[1]*u[0]) - float32(u[1]*v[0])
	length := float32(math.Sqrt(float64(float32(float32(ny*ny)+float32(nz*nz)) + float32(nx*nx))))
	if !(length > 1e-6) || !finite(length) {
		return HeightSample{}, errors.New("invalid terrain triangle normal")
	}
	inv := float32(1) / length
	nx, ny, nz = float32(nx*inv), float32(ny*inv), float32(nz*inv)
	sum := float32(float32((d[0]-x)*nx)+float32((d[1]+y)*ny)) + float32((d[2]-p[2])*nz)
	if nz == 0 {
		return HeightSample{}, errors.New("vertical terrain plane")
	}
	z := float32(sum/nz) + p[2]
	if !finite(z) {
		return HeightSample{}, errors.New("nonfinite terrain plane intersection")
	}
	if nz < 0 {
		nx, ny, nz = -nx, -ny, -nz
	}
	return HeightSample{Z: z, Normal: [3]float32{nx, -ny, nz}, Inside: true}, nil
}

func (h *Relief) LatticeHeight(x, y int) (float32, bool) {
	if x < 0 || x >= h.stride || y < 0 || y >= h.rows {
		return 0, false
	}
	return float32(h.pixels[y*h.stride+x]) * h.zScale, true
}

func (h *Relief) HeightAt(p [3]float32, clamp bool) (float32, error) {
	sample, err := h.AtWorld(p)
	if err != nil {
		return 0, err
	}
	if clamp {
		return max(sample.Z, h.water), nil
	}
	return sample.Z, nil
}

func (s *Surface) WithRelief(h *Relief) (*Surface, error) {
	size := s.fog.Size()
	if h == nil || h.width != size.X || h.height != size.Y {
		return nil, errors.New("landscape and material extents disagree")
	}
	v := *s
	v.relief = h
	return &v, nil
}

func (s *Surface) WithUnavailableHeight(reason string) *Surface {
	v := *s
	v.heightUnavailable = reason
	return &v
}
func (s *Surface) HeightUnavailable() string { return s.heightUnavailable }

func (s *Surface) LightingSource() (*Relief, string) {
	if s.relief == nil {
		return nil, ""
	}
	return s.relief, s.relief.sunlight
}

func (h *Relief) CaptureHeightRange() (float32, float32) {
	z := 255 * h.zScale
	return min(0, z, h.water), max(0, z, h.water)
}

type HeightView struct {
	Width, Height, SampleStep int
	SHA256                    string
	VisibleSamples            int
	MinZ, MaxZ                float32
}

func (s *Surface) ExposedHeight() *HeightView {
	if s.relief == nil {
		return nil
	}
	h := s.relief
	out := &HeightView{Width: h.stride, Height: h.rows, SampleStep: h.step, SHA256: fmt.Sprintf("%x", h.digest)}
	for y := range h.height {
		for x := range h.width {
			fog, _ := s.fog.AtPlot(x, y)
			if fog == 0 {
				continue
			}
			h.addHeightPlot(out, x, y)
		}
	}
	return out
}

func (s *Surface) ExposedHeightAfter(previous *Surface, prior *HeightView) *HeightView {
	if s.relief == nil || previous == nil || prior == nil || s.relief != previous.relief || !s.fog.SameCapture(previous.fog) {
		return s.ExposedHeight()
	}
	if s.fog == previous.fog {
		return prior
	}
	result := prior
	for y := range s.relief.height {
		for x := range s.relief.width {
			before, _ := previous.fog.AtPlot(x, y)
			now, _ := s.fog.AtPlot(x, y)
			if (before == 0) == (now == 0) {
				continue
			}
			if now == 0 {
				return s.ExposedHeight()
			}
			if result == prior {
				updated := *prior
				result = &updated
			}
			s.relief.addHeightPlot(result, x, y)
		}
	}
	return result
}

func (h *Relief) addHeightPlot(out *HeightView, x, y int) {
	px, py := x*16+8, (h.height-1-y)*16+8
	for v := 0; v <= 16; v += h.step {
		for u := 0; u <= 16; u += h.step {
			z := float32(h.pixels[(py+v)*h.stride+px+u]) * h.zScale
			if out.VisibleSamples == 0 {
				out.MinZ = z
				out.MaxZ = z
			} else {
				out.MinZ = min(out.MinZ, z)
				out.MaxZ = max(out.MaxZ, z)
			}
			out.VisibleSamples++
		}
	}
}

func (h *Relief) PlotGrid() image.Point { return image.Pt(h.width, h.height) }

func (h *Relief) NearestImage(point, reference [3]float32) ([3]float32, error) {
	if h.recipe == nil {
		return point, errors.New("missing landscape wrap geometry")
	}
	return h.nearestImage(point, reference, [2]bool{h.recipe.wrapX, h.recipe.wrapY})
}
