// SPDX-License-Identifier: MIT

package terrain

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"math/bits"

	"bonasusx5/internal/nap"
	"bonasusx5/internal/pc24"
)

type Lightmap struct {
	Width, Height int
	Pixels        []byte
	CanvasXY      [4]float32
}
type lightNormal [3]float32

type normalArithmetic bool

func (m normalArithmetic) add(a, b float64) float64 {
	if m {
		return pc24.Add(a, b)
	}
	return a + b
}
func (m normalArithmetic) sub(a, b float64) float64 {
	if m {
		return pc24.Sub(a, b)
	}
	return a - b
}
func (m normalArithmetic) mul(a, b float64) float64 {
	if m {
		return pc24.Mul(a, b)
	}
	return a * b
}
func (m normalArithmetic) div(a, b float64) float64 {
	if m {
		return pc24.Div(a, b)
	}
	return a / b
}
func (m normalArithmetic) sqrt(a float64) float64 {
	if m {
		return pc24.Sqrt(a)
	}
	return math.Sqrt(a)
}
func (m normalArithmetic) normalized(v lightNormal, vertex bool) lightNormal {
	x, y, z := float64(v[0]), float64(v[1]), float64(v[2])
	xx, yy, zz := m.mul(x, x), m.mul(y, y), m.mul(z, z)
	sum := m.add(m.add(xx, yy), zz)
	if vertex {
		sum = m.add(m.add(zz, yy), xx)
	}
	length := m.sqrt(sum)
	if length <= float64(math.Float32frombits(0x358637bd)) {
		return lightNormal{}
	}
	inv := m.div(1, length)
	return lightNormal{float32(m.mul(x, inv)), float32(m.mul(y, inv)), float32(m.mul(z, inv))}
}

type lightSampler struct {
	h       *Relief
	spacing float32
	math    normalArithmetic
	row     [2]int
	normal  [2][]lightNormal
}

func (s *lightSampler) face(x, y int, second bool) lightNormal {
	h, m := s.h, s.math
	if x < 0 || y < 0 || x >= h.stride-1 || y >= h.rows-1 {
		return lightNormal{0, 0, 1}
	}
	at := y*h.stride + x
	a, b, c, d := float64(h.pixels[at]), float64(h.pixels[at+1]), float64(h.pixels[at+h.stride]), float64(h.pixels[at+h.stride+1])
	z := m.mul(float64(h.zScale), float64(s.spacing))
	n := lightNormal{float32(m.mul(-m.sub(b, a), z)), float32(m.mul(m.sub(c, a), z)), float32(m.mul(float64(s.spacing), float64(s.spacing)))}
	if second {
		n[0], n[1] = float32(m.mul(-m.sub(d, c), z)), float32(m.mul(m.sub(d, b), z))
	}
	return m.normalized(n, false)
}
func (s *lightSampler) vertex(x, y int) lightNormal {
	a, b, c := s.face(x-1, y-1, true), s.face(x, y-1, false), s.face(x, y-1, true)
	d, e, f := s.face(x-1, y, false), s.face(x-1, y, true), s.face(x, y, false)
	m := s.math
	s0 := float32(m.add(float64(c[0]), m.add(float64(b[0]), float64(a[0]))))
	s1 := float32(m.add(float64(d[1]), m.add(float64(c[1]), m.add(float64(b[1]), float64(a[1])))))
	s2 := float32(m.add(float64(b[2]), float64(a[2])))
	v := lightNormal{
		float32(m.add(float64(f[0]), m.add(float64(e[0]), float64(float32(m.add(float64(d[0]), float64(s0))))))),
		float32(m.add(float64(f[1]), float64(float32(m.add(float64(e[1]), float64(s1)))))),
		float32(m.add(float64(f[2]), float64(float32(m.add(float64(e[2]), m.add(float64(d[2]), m.add(float64(c[2]), float64(s2)))))))),
	}
	return m.normalized(v, true)
}
func (s *lightSampler) line(y int) []lightNormal {
	slot := y % 2
	if s.row[slot] != y {
		s.row[slot] = y
		for x := range s.normal[slot] {
			s.normal[slot][x] = s.vertex(x, y)
		}
	}
	return s.normal[slot]
}
func (s *lightSampler) sample(px, py float32, water func() (bool, error)) (lightNormal, error) {
	h, m := s.h, s.math
	spacing := float64(s.spacing)
	dx, dy := float32(m.sub(float64(px), float64(h.rootX))), float32(m.sub(float64(h.rootY), float64(py)))

	index := func(d float32, n int) int {
		full := float32(m.mul(float64(n-1), spacing))
		if d < 0 {
			return 0
		}
		if d > full {
			return n - 1
		}
		return int(m.mul(m.div(float64(d), float64(full)), float64(float32(n-1))))
	}
	x, y := index(dx, h.stride), index(dy, h.rows)
	if x >= h.stride-1 || y >= h.rows-1 {
		return lightNormal{0, 0, 1}, nil
	}

	if water != nil {
		flat, err := water()
		if err != nil {
			return lightNormal{}, err
		}
		if flat {
			return lightNormal{0, 0, 1}, nil
		}
	}
	var a, b, c, d lightNormal
	if s.normal[0] != nil {
		top, bottom := s.line(y), s.line(y+1)
		a, b, c, d = top[x], top[x+1], bottom[x+1], bottom[x]
	} else {
		a, b, c, d = s.vertex(x, y), s.vertex(x+1, y), s.vertex(x+1, y+1), s.vertex(x, y+1)
	}
	u := float64(float32(m.div(float64(float32(m.sub(float64(px), m.add(m.mul(float64(x), spacing), float64(h.rootX))))), spacing)))
	v := m.div(m.sub(m.sub(float64(h.rootY), m.mul(float64(y), spacing)), float64(py)), spacing)
	iu, iv := m.sub(1, u), m.sub(1, v)
	var lerp lightNormal
	for i := range 3 {
		bu := float32(m.mul(float64(b[i]), u))
		topA := m.mul(float64(a[i]), iu)
		botC := m.mul(float64(c[i]), u)
		if i != 0 {
			topA = float64(float32(topA))
			botC = float64(float32(botC))
		}
		top := float64(float32(m.add(topA, float64(bu))))
		bottom := m.add(float64(float32(m.mul(float64(d[i]), iu))), botC)
		if i == 2 {
			bottom = float64(float32(bottom))
		}
		top, bottom = m.mul(top, iv), m.mul(bottom, v)
		if i != 0 {
			top = float64(float32(top))
		}
		if i != 1 {
			bottom = float64(float32(bottom))
		}
		lerp[i] = float32(m.add(top, bottom))
	}
	return m.normalized(lerp, false), nil
}
func shadeSun(sun nap.StaticLightRig, n lightNormal) [3]byte {
	dot := (-float64(sun.Direction[2])*float64(n[2]) - float64(sun.Direction[1])*float64(n[1])) - float64(sun.Direction[0])*float64(n[0])
	var c [3]byte
	for k := range c {
		raw := float32(float64(sun.Ambient[k]) + float64(sun.Diffuse[k])*dot)
		c[k] = byte(float64(float32(max(0.0, min(1.0, float64(raw)*.5)))) * 255)
	}
	return c
}
func (h *Relief) ClassicLightmap(sun nap.StaticLightRig) (*Lightmap, error) {
	const perPlot = 10
	if h.width > math.MaxInt/perPlot || h.height > math.MaxInt/perPlot {
		return nil, errors.New("landscape lightmap dimensions overflow")
	}
	lw, lh := perPlot*h.width, perPlot*h.height
	pow2 := func(n int) int {
		if n <= 1 {
			return 1
		}
		return 1 << bits.Len(uint(n-1))
	}
	w, ht := pow2(lw), pow2(lh)
	if w < 1 || ht < 1 || ht > math.MaxInt/4 || w > math.MaxInt/(ht*4) {
		return nil, errors.New("landscape lightmap backing overflow")
	}
	spacing := h.size / 16
	s := lightSampler{h: h, spacing: spacing, row: [2]int{-1, -1}, normal: [2][]lightNormal{make([]lightNormal, h.stride), make([]lightNormal, h.stride)}}
	rx, ry := float64(float32(float64(lw)/float64(w))), float64(lh)/float64(ht)
	ax := float32(rx / (float64(h.stride-1) * float64(spacing)))
	ay := float32(-ry / (float64(h.rows-1) * float64(spacing)))
	ox, oy := float32(rx*.5), float32(ry*.5)
	sx := float32((-2 * float64(h.rootX)) / float64(lw))
	sy := float32((-2 * float64(h.rootY)) / float64(lh))

	bounds := func(scale, offset float32, half float64, physical, logical int) (int, int) {
		a := (-half*float64(scale)+float64(offset))*float64(physical) - .5
		b := (half*float64(scale)+float64(offset))*float64(physical) - .5
		return max(0, int(math.Floor(min(a, b)))-1), min(logical, int(math.Floor(max(a, b)))+3)
	}
	halfX, halfY := float64(h.width)*float64(h.size)*.5, float64(h.height)*float64(h.size)*.5
	x0, x1 := bounds(ax, ox, halfX, w, lw)
	y0, y1 := bounds(ay, oy, halfY, ht, lh)
	if x0 >= x1 || y0 >= y1 {
		return nil, fmt.Errorf("empty terrain lighting support for %dx%d", h.width, h.height)
	}
	out := &Lightmap{Width: w, Height: ht, Pixels: bytes.Repeat([]byte{255}, w*ht*4), CanvasXY: [4]float32{ax * h.size, -ay * h.size, float32(float64(ox) - halfX*float64(ax)), float32(float64(oy) + halfY*float64(ay))}}
	for y := y0; y < y1; y++ {
		py := float32(float64(y)*float64(sy) + float64(h.rootY))
		for x := x0; x < x1; x++ {
			px := float32(float64(x)*float64(sx) + float64(h.rootX))
			normal, err := s.sample(px, py, nil)
			if err != nil {
				return nil, err
			}
			rgb := shadeSun(sun, normal)
			at := 4 * (y*w + x)
			copy(out.Pixels[at:at+3], rgb[:])
		}
	}
	return out, nil
}
