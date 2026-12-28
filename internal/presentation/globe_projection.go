// SPDX-License-Identifier: MIT
package presentation

import (
	"errors"
	"math"

	"bonasusx5/internal/nap"
)

type GlobeProjection struct {
	Pose      nap.GlobePose
	Frame     WorldFrame
	Land, Sky GlobeTriangles
	Caps      [2]GlobeTriangles
	Night     []GlobeTriangles
}

type GlobeCorner struct {
	X, Y, U, V, InverseZ, Depth float32
	FogU, FogV, Cosine          float32
}
type GlobeTriangles struct {
	Vertices []GlobeCorner
	Indices  []int32
}

func ProjectGlobe(s *nap.GlobeSurface, f WorldFrame) (*GlobeProjection, error) {
	if f.Width <= 0 || f.Height <= 0 || !(f.Left < f.RightEdge && f.Top > f.Bottom && f.Far > f.Near && f.Near > 0) {
		return nil, errors.New("globe projection requires an applied frustum")
	}
	pose, err := s.Pose(float32(f.Target[0]), float32(f.Target[1]))
	if err != nil {
		return nil, err
	}
	g := &GlobeProjection{Pose: pose, Frame: f}
	for _, mesh := range s.Night {
		var dst GlobeTriangles
		g.project(&dst, mesh, 0, false, true)
		g.Night = append(g.Night, dst)
	}
	copies := []int{0}
	if s.WrapX != s.WrapY {
		copies = []int{0, -1, 1}
	}
	for _, copy := range copies {
		g.project(&g.Land, s.Land, copy, false, false)
		g.project(&g.Sky, s.Sky, copy, false, false)
		for i, cap := range s.Caps {
			g.project(&g.Caps[i], cap, copy, true, false)
		}
	}
	return g, nil
}

func (g *GlobeProjection) project(out *GlobeTriangles, mesh nap.GlobeMesh, copy int, cap, night bool) {
	if len(mesh.Positions) == 0 {
		return
	}
	f := g.Frame
	if night {
		f.Near, f.Far = 10, 300
		for i := range f.Eye {
			f.Eye[i] = -40 * f.Forward[i]
		}
	}
	offset := int32(len(out.Vertices))
	for i, p := range mesh.Positions {
		var pt [3]float64
		if night {
			d := g.Pose.Direction(p)
			for j := range pt {
				pt[j] = float64(d[j])
			}
		} else {
			d := g.Pose.Relative(p, copy, cap)

			pt = [3]float64{f.Target[0] + float64(d[0]), f.Target[1] + float64(d[1]), float64(d[2])}
		}
		x, y, z := f.Project(pt)
		v := GlobeCorner{X: float32(x), Y: float32(y), U: mesh.UV[i].X, V: mesh.UV[i].Y}
		if cap {
			v.FogU, v.FogV = mesh.Fog[i].X, mesh.Fog[i].Y
		}
		if len(mesh.Normals) > 0 {
			n := g.Pose.Normal(mesh.Normals[i], copy)
			cos := -(f.Forward[0]*float64(n[0]) + f.Forward[1]*float64(n[1]) + f.Forward[2]*float64(n[2]))
			v.Cosine = float32(max(0, min(cos, 1)))
		}
		if z >= f.Near && z <= f.Far {
			v.Depth = float32(z)
			v.InverseZ = float32(1 / z)
			if f.Orthographic {
				v.InverseZ = 1
			}
		}
		out.Vertices = append(out.Vertices, v)
	}
	for i := 0; i < len(mesh.Indices); i += 3 {
		a, b, c := offset+int32(mesh.Indices[i]), offset+int32(mesh.Indices[i+1]), offset+int32(mesh.Indices[i+2])
		l, m, r := out.Vertices[a], out.Vertices[b], out.Vertices[c]
		if l.InverseZ == 0 || m.InverseZ == 0 || r.InverseZ == 0 || max(l.X, m.X, r.X) < 0 || max(l.Y, m.Y, r.Y) < 0 || min(l.X, m.X, r.X) > float32(f.Width) || min(l.Y, m.Y, r.Y) > float32(f.Height) {
			continue
		}
		area := (m.X-l.X)*(r.Y-l.Y) - (m.Y-l.Y)*(r.X-l.X)
		if area >= 0 {
			continue
		}
		out.Indices = append(out.Indices, a, b, c)
	}
}

func (g *GlobeProjection) UVAt(x, y float32) (u, v float32, ok bool) {
	var best float32
	mesh := &g.Land
	for i := 0; i < len(mesh.Indices); i += 3 {
		a, b, c := mesh.Vertices[mesh.Indices[i]], mesh.Vertices[mesh.Indices[i+1]], mesh.Vertices[mesh.Indices[i+2]]
		if x < min(a.X, b.X, c.X) || y < min(a.Y, b.Y, c.Y) || x > max(a.X, b.X, c.X) || y > max(a.Y, b.Y, c.Y) {
			continue
		}
		bx, by, cx, cy := b.X-a.X, b.Y-a.Y, c.X-a.X, c.Y-a.Y
		det := bx*cy - cx*by
		if det == 0 {
			continue
		}
		wb := ((x-a.X)*cy - (y-a.Y)*cx) / det
		wc := (bx*(y-a.Y) - by*(x-a.X)) / det
		wa := 1 - wb - wc
		if min(wa, wb, wc) < -1e-5 {
			continue
		}
		wa *= a.InverseZ
		wb *= b.InverseZ
		wc *= c.InverseZ
		sum := wa + wb + wc
		nearer := sum
		if g.Frame.Orthographic {
			nearer = 1 / (wa*a.Depth + wb*b.Depth + wc*c.Depth)
		}
		if !(nearer > best) {
			continue
		}
		best = nearer
		u = (a.U*wa + b.U*wb + c.U*wc) / sum
		v = (a.V*wa + b.V*wb + c.V*wc) / sum
		ok = true
	}
	return
}

func (g *GlobeProjection) MapPoint(x, y float32) (point [3]float32, visible bool) {
	f := g.Frame
	s := g.Pose.Surface
	u, v := .5+x/s.Width, .5-y/s.Height
	if s.WrapX {
		u -= float32(math.Floor(float64(u)))
	}
	if s.WrapY {
		v -= float32(math.Floor(float64(v)))
	}
	var best float32
	mesh := &g.Land
	for i := 0; i < len(mesh.Indices); i += 3 {
		a, b, c := mesh.Vertices[mesh.Indices[i]], mesh.Vertices[mesh.Indices[i+1]], mesh.Vertices[mesh.Indices[i+2]]
		if u < min(a.U, b.U, c.U) || v < min(a.V, b.V, c.V) || u > max(a.U, b.U, c.U) || v > max(a.V, b.V, c.V) {
			continue
		}
		bu, bv, cu, cv := b.U-a.U, b.V-a.V, c.U-a.U, c.V-a.V
		det := bu*cv - cu*bv
		if det == 0 {
			continue
		}
		wb := ((u-a.U)*cv - (v-a.V)*cu) / det
		wc := (bu*(v-a.V) - bv*(u-a.U)) / det
		wa := 1 - wb - wc
		if min(wa, wb, wc) < -1e-5 {
			continue
		}
		wa /= a.InverseZ
		wb /= b.InverseZ
		wc /= c.InverseZ
		sum := wa + wb + wc
		z := sum
		if f.Orthographic {
			z = wa*a.Depth + wb*b.Depth + wc*c.Depth
		}
		if !(z > 0) || visible && z >= best {
			continue
		}
		px := (a.X*wa + b.X*wb + c.X*wc) / sum
		py := (a.Y*wa + b.Y*wb + c.Y*wc) / sum
		best = z
		if f.Orthographic {
			origin, dir := f.PickRay(float64(px), float64(py))
			for j := range point {
				point[j] = origin[j] + dir[j]*z
			}
			visible = true
			continue
		}
		ray := f.Ray(float64(px), float64(py))
		for j := range point {
			point[j] = float32(f.Eye[j] + float64(z)*ray[j])
		}
		visible = true
	}
	return
}
