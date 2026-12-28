package nap

import (
	"bonasusx5/internal/lsystem"
	"errors"
	"math"
)

func (p *RiverPart) RouteLight(i, q int, s StaticLightRig) ([4]float32, error) {
	light := p.OverlayLighting(q, s)
	return light.RouteVertex(i)
}

func (light *OverlayLighting) RouteVertex(i int) ([4]float32, error) {
	p, s := light.part, &light.sun
	white := [4]float32{1, 1, 1, 1}
	if p.Texturing == nil || p.Material == nil {
		return white, errors.New("route lacks texture or material property")
	}
	if p.Texturing.ApplyMode == 0 {
		return white, nil
	}
	if p.Texturing.ApplyMode != 2 || p.VertexColor == nil || p.VertexColor.Light != 1 || p.VertexColor.Vertex > 2 || len(p.Data.Normals) != len(p.Positions) {
		return white, errors.New("unsupported route lighting source")
	}
	if i < 0 || i >= len(p.Data.Normals) || len(p.Data.VertexColors) != 0 && i >= len(p.Data.VertexColors) {
		return white, errors.New("route lighting vertex outside its source streams")
	}
	raw := NIFVec4{X: 1, Y: 1, Z: 1, W: 1}
	if len(p.Data.VertexColors) > 0 {
		raw = p.Data.VertexColors[i]
	}
	mat := p.Material
	ambient, diffuse, emissive := mat.Ambient, mat.Diffuse, mat.Emissive
	vertex := NIFVec3{X: raw.X, Y: raw.Y, Z: raw.Z}
	switch p.VertexColor.Vertex {
	case 1:
		emissive = vertex
	case 2:
		ambient, diffuse = vertex, vertex
		white[3] = raw.W
	}
	if e := light.prepare(); e != nil {
		return white, e
	}
	n := p.Data.Normals[i]
	var dot, length float64
	for j := range 3 {
		a := &light.inverse
		v := a[j]*float64(n.X) + a[j+3]*float64(n.Y) + a[j+6]*float64(n.Z)
		dot -= v * float64(s.Direction[j])
		length += v * v
	}
	lam := float32(0)
	if length > 0 && s.Enabled {
		lam = float32(max(0, dot/math.Sqrt(length)))
	}
	for j := range 3 {
		e := ([3]float32{emissive.X, emissive.Y, emissive.Z})[j]
		if s.Enabled {
			a := ([3]float32{ambient.X, ambient.Y, ambient.Z})[j]
			d := ([3]float32{diffuse.X, diffuse.Y, diffuse.Z})[j]
			e += s.Dimmer * (a*s.Ambient[j] + d*s.Diffuse[j]*lam)
		}
		white[j] = min(float32(1), max(float32(0), e))
	}
	return white, nil
}

func RouteCircles(positions [][]NIFVec3) (SpatialBody, error) {
	var out SpatialBody
	for _, part := range positions {
		if len(part) == 0 {
			continue
		}
		lo, hi := part[0], part[0]
		for i, p := range part {
			lo.X = min(lo.X, p.X)
			lo.Y = min(lo.Y, p.Y)
			lo.Z = min(lo.Z, p.Z)
			hi.X = max(hi.X, p.X)
			hi.Y = max(hi.Y, p.Y)
			hi.Z = max(hi.Z, p.Z)
			if i%4 == 0 {
				out.Circles = append(out.Circles, lsystem.Circle{Center: [2]float32{p.X, p.Y}, Radius: 10, Kind: 5})
			}
		}
		b := lsystem.SceneBound{Center: [3]float32{(hi.X + lo.X) * .5, (hi.Y + lo.Y) * .5, float32((float64(hi.Z) + float64(lo.Z)) * .5)}}
		var r2 float64
		for _, p := range part {
			x, y, z := float64(p.X)-float64(b.Center[0]), float64(p.Y)-float64(b.Center[1]), float64(p.Z)-float64(b.Center[2])
			r2 = max(r2, x*x+y*y+z*z)
		}
		b.Radius = float32(math.Sqrt(r2))
		if out.Bound.Radius == 0 {
			out.Bound = b
		} else if b.Radius > 0 {
			var e error
			out.Bound, e = lsystem.MergeSceneBounds(out.Bound, b, lsystem.DefinitionPrecision53)
			if e != nil {
				return out, e
			}
		}
	}
	return out, nil
}
