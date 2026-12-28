// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"fmt"
	"math"

	"bonasusx5/internal/graphicscrt"
	"bonasusx5/internal/lsystem"
	"bonasusx5/internal/pc24"
)

type AqueductSite struct {
	Sources *lsystem.CityAqueductSources
	Origin  [3]float32
	Plot    [2]int32
	Water   float32
	Terrain func([2]float32) (float32, error)
	Allows  func([2]float32) bool
	Append  func(lsystem.Circle) error
	Refresh func() error
}

type aqueductRoute struct {
	*AqueductSite
	state uint32
}

func (r *aqueductRoute) center() [2]float32 { return [2]float32(r.Origin[:2]) }

func (r *aqueductRoute) draw() float64 {
	r.state = r.state*0x343fd + 0x269ec3
	v := float64(int32(r.state))
	if v < 0 {
		v = pc24.Add(v, 0x1p32)
	}
	return v
}
func (r *aqueductRoute) between(low, high float32) float32 {
	return float32(pc24.Add(pc24.Mul(pc24.Mul(float64(high-low), r.draw()), 0x1p-32), float64(low)))
}
func (r *aqueductRoute) ground(p [2]float32) (float32, error) {
	if !builderFinite(p[0]) || !builderFinite(p[1]) {
		return 0, errors.New("nonfinite aqueduct sample point")
	}
	v, err := r.Terrain(p)
	if err == nil && !builderFinite(v) {
		err = errors.New("nonfinite aqueduct height")
	}
	return v, err
}
func (r *aqueductRoute) accepts(p [2]float32) (bool, error) {
	z, err := r.ground(p)
	if err != nil {
		return false, err
	}
	return z >= r.Water && r.Allows(p), nil
}

func (r *aqueductRoute) source() ([2]float32, error) {
	d := r.Sources
	var p [2]float32
	best := float32(math.MaxFloat32)
	found := false
	weighted := false
	for _, c := range d.Candidates {
		if !builderFinite(c.Weight) {
			return p, errors.New("nonfinite aqueduct weight")
		}
		if c.Weight <= 0 {
			continue
		}
		weighted = true
		x, y := float64(r.Plot[0]-c.Tile[0]), float64(r.Plot[1]-c.Tile[1])
		distance := pc24.Sqrt(pc24.Add(pc24.Mul(y, y), pc24.Mul(x, x)))
		noise := pc24.Mul(r.draw(), math.Float64frombits(0x3db99999a0000000))
		score := pc24.Div(pc24.Add(distance, noise), float64(c.Weight))
		if score < float64(best) {
			p, best = c.Point, float32(score)
			found = true
		}
	}
	if !weighted {

		for range 101 {
			radius := r.between(d.SourceMin, d.SourceMax)
			angle := float32(pc24.Mul(r.draw(), math.Float64frombits(0x3e1921fb60000000)))
			x, y := pc24.RotateAddXY(radius, 0, 0, 0, -angle, false)
			p = [2]float32{r.Origin[0] + x, r.Origin[1] + y}
			if ok, err := r.accepts(p); ok || err != nil {
				return p, err
			}
		}
		return p, nil
	}
	if !found {
		return p, errors.New("no representable aqueduct source score")
	}
	v := builderUnit(builderDelta(r.center(), p))
	x, y := pc24.RotateAddXY(v[0], v[1], 0, 0, -r.between(-d.Twist, d.Twist), false)
	for t := float32(25); t < 180; t += 15 {
		c := [2]float32{p[0] + float32(x*t), p[1] + float32(y*t)}
		height, err := r.ground(c)
		if err != nil {
			return p, err
		}
		if height >= r.Water {
			return c, nil
		}
	}
	return p, nil
}

func (r *aqueductRoute) sink(p [2]float32) [2]float32 {
	d := r.Sources
	u := builderUnit(builderDelta(p, r.center()))
	radius := r.between(d.SinkMin, d.SinkMax)
	x, y := pc24.RotateAddXY(u[0]*radius, u[1]*radius, r.Origin[0], r.Origin[1], -r.between(-d.Twist, d.Twist), false)
	return [2]float32{x, y}
}

func aqueductNoise(curve [][2]float32, at float32) float64 {
	if at < curve[0][0] {
		return float64(curve[0][1])
	}
	for j := 1; j < len(curve); j++ {
		a, b := curve[j-1], curve[j]
		if at >= a[0] && at < b[0] {
			f := pc24.Div(float64(at-a[0]), float64(b[0]-a[0]))
			return pc24.Add(pc24.Mul(f, float64(b[1]-a[1])), float64(a[1]))
		}
	}
	return float64(curve[len(curve)-1][1])
}

func (r *aqueductRoute) split(a, b [2]float32, length float32) ([2]float32, error) {
	tangent := float32(aqueductNoise(r.Sources.Tangent, length))
	normal := aqueductNoise(r.Sources.Normal, length)
	low := float32(-normal)
	width := float32(pc24.Sub(normal, float64(low)))
	d := builderDelta(b, a)
	perp := builderUnit([2]float32{-d[1], d[0]})
	var p [2]float32
	for range 100 {
		t := pc24.Add(.5, float64(r.between(-tangent, tangent)))
		offset := pc24.Add(pc24.Mul(pc24.Mul(float64(width), r.draw()), 0x1p-32), float64(low))
		mag := float32(pc24.Mul(offset, float64(length)))
		p = pathInterpolate(a, b, t)
		for j := range p {
			p[j] += float32(perp[j] * mag)
		}
		if ok, err := r.accepts(p); ok || err != nil {
			return p, err
		}
	}
	return p, nil
}

func (r *aqueductRoute) route() ([][2]float32, error) {
	p, err := r.source()
	if err != nil {
		return nil, err
	}
	points := [][2]float32{p, r.sink(p)}
	next := []int{1, -1}
	pending := [][2]int{{0, 1}}
	for head := 0; head < len(pending); head++ {
		a, b := pending[head][0], pending[head][1]
		length := builderSpan(points[a], points[b])
		if !builderFinite(float32(length)) {
			return nil, errors.New("nonfinite aqueduct span")
		}
		if length < float64(r.Sources.MinLength) {
			continue
		}
		if len(points) >= math.MaxUint16 {
			return nil, errors.New("aqueduct subdivision exceeds native indices")
		}
		m, err := r.split(points[a], points[b], float32(length))
		if err != nil {
			return nil, err
		}
		idx := len(points)
		next = append(next, b)
		next[a] = idx
		points = append(points, m)
		pending = append(pending, [2]int{a, idx}, [2]int{idx, b})
	}
	ordered := make([][2]float32, 0, len(points))
	for j := 0; j >= 0; j = next[j] {
		ordered = append(ordered, points[j])
	}
	return ordered, nil
}

func (r *aqueductRoute) project(route [][2]float32) ([][3]float32, error) {
	d := r.Sources
	sampled, err := resamplePath(route, d.MinLength)
	if err != nil {
		return nil, fmt.Errorf("aqueduct initial path: %w", err)
	}
	if len(sampled) <= 3 {
		step := float32(pc24.Mul(pathLength(sampled), float64(float32(1.0/3))))
		sampled, err = resamplePath(sampled, step)
		if err != nil {
			return nil, fmt.Errorf("aqueduct short path: %w", err)
		}
	}
	filtered := sampled[:0]
	for _, p := range sampled {
		z, err := r.ground(p)
		if err != nil {
			return nil, err
		}
		if z <= d.HeightCutoff && r.Water <= d.HeightCutoff {
			filtered = append(filtered, p)
		}
	}
	cuts, err := resamplePath(filtered, d.CutDensity)
	if err != nil {
		return nil, fmt.Errorf("aqueduct cuts: %w", err)
	}
	for _, p := range cuts {
		if err = r.Append(lsystem.Circle{Center: p, Radius: d.CutRadius, Kind: 7}); err != nil {
			return nil, err
		}
	}
	if err = r.Refresh(); err != nil {
		return nil, err
	}
	points := make([][3]float32, len(filtered))
	for j, p := range filtered {
		z, err := r.ground(p)
		if err != nil {
			return nil, err
		}
		if r.Water > z {
			z = r.Water
		}
		points[j] = [3]float32{p[0] - r.Origin[0], p[1] - r.Origin[1], z - r.Origin[2]}
		if !builderFinitePoint(points[j]) {
			return nil, errors.New("nonfinite projected aqueduct point")
		}
	}
	return points, nil
}

func BuildAqueductPath(site AqueductSite, crt *graphicscrt.Stream) ([][3]float32, error) {
	d := site.Sources
	if d == nil || site.Terrain == nil || site.Allows == nil || site.Append == nil || site.Refresh == nil || crt == nil {
		return nil, errors.New("missing aqueduct source, surface, region or random owner")
	}
	if !builderFinitePoint(site.Origin) || !builderFinite(site.Water) || len(d.Tangent) == 0 || len(d.Normal) == 0 ||
		!builderFinite(d.MinLength) || d.MinLength <= 0 || !builderFinite(d.CutDensity) || d.CutDensity <= 0 || d.CutRadius < 0 || !builderFinite(d.CutRadius) || !builderFinite(d.HeightCutoff) {
		return nil, errors.New("invalid aqueduct site or faders")
	}
	state := crt.First(graphicscrt.Coordinate(int(site.Plot[0]), int(site.Plot[1]))) % 32767
	r := aqueductRoute{&site, uint32(state)}
	route, err := r.route()
	if err != nil {
		return nil, err
	}
	return r.project(route)
}
